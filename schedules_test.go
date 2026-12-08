package bisibility

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	parityProject = "prj_" + publicIDSuffix
	parityKeyword = "kw_" + publicIDSuffix
	parityRank    = "sch_" + publicIDSuffix
	parityAI      = "ais_" + publicIDSuffix
	parityData    = "dsy_" + publicIDSuffix
	parityConn    = "conn_" + publicIDSuffix
	parityRoot    = "/api/v1/projects/" + parityProject
)

func parityFixtures(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("testdata/schedules-playground.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	return fixtures
}

func parityClient(t *testing.T, handler roundTripFunc, options ...Option) *Client {
	t.Helper()
	all := []Option{WithBaseURL("https://api.example.com/api/v1"), WithAPIKey(testAPIKey), WithHTTPClient(&http.Client{Transport: handler})}
	client, err := NewClient(append(all, options...)...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func parityResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header: http.Header{
			"Content-Type": {"application/json"},
			"Retry-After":  {"0"},
		},
		Body: io.NopCloser(strings.NewReader(body)),
	}
}

func assertParityRequest(t *testing.T, r *http.Request, method, path, key, body string) {
	t.Helper()
	if r.Method != method || r.URL.Path != path || r.Header.Get("Authorization") != "Bearer "+testAPIKey {
		t.Fatalf("request = %s %s (auth=%v)", r.Method, r.URL, r.Header.Get("Authorization") != "")
	}
	if got := r.Header.Get("Idempotency-Key"); got != key {
		t.Fatalf("Idempotency-Key = %q, want %q", got, key)
	}
	if body != "" {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		assertJSONEqual(t, string(raw), body)
	}
}

func TestSchedulesWire(t *testing.T) {
	fixtures := parityFixtures(t)
	ctx := context.Background()
	review := ScheduleReviewSubmission{PreviewToken: "signed", ExpectedRevision: "23", WindowStart: "2026-11-18T12:00:00Z"}
	reviewJSON := `{"preview_token":"signed","expected_revision":"23","window_start":"2026-11-18T12:00:00Z"}`
	const nextCursor = "next opaque cursor"
	fixtures["schedulePage"] = json.RawMessage(strings.Replace(string(fixtures["schedulePage"]), `"next_cursor": null`, `"next_cursor": "`+nextCursor+`"`, 1))
	null := NullString()
	tests := []struct {
		name, method, suffix, key, body, fixture string
		status                                   int
		call                                     func(*testing.T, *Client)
	}{
		{"list", "GET", "", "", "", "schedulePage", 200, func(t *testing.T, c *Client) {
			got, err := c.ListSchedules(ctx, parityProject, &ListSchedulesOptions{Kind: ScheduleKindRank, State: ScheduleStateArchived, Cursor: "cursor + /", Limit: 11})
			if err != nil || len(got.Data) < 2 || got.Meta.NextCursor == nil || *got.Meta.NextCursor != nextCursor {
				t.Fatalf("ListSchedules = %#v, %v", got, err)
			}
		}},
		{"get", "GET", "/" + parityData, "", "", "schedule", 200, func(t *testing.T, c *Client) {
			got, err := c.GetSchedule(ctx, parityProject, parityData)
			if err != nil || got.ID != parityData || got.Kind != ScheduleKindDomainRating {
				t.Fatalf("GetSchedule = %#v, %v", got, err)
			}
		}},
		{"preview", "POST", "/preview", "", `{"operation":"update","schedule_id":"` + parityData + `","schedule":{"state":"paused"}}`, "schedulePreview", 200, func(t *testing.T, c *Client) {
			got, err := c.PreviewSchedule(ctx, parityProject, PreviewUpdateSchedule{
				ScheduleID: parityData, Schedule: ChangeScheduleState{State: ScheduleStatePaused},
			}, WithIdempotencyKey("ignored"), WithRequestHeader("Idempotency-Key", "also-ignored"))
			if err != nil || got.ExpectedRevision == "" || got.WindowStart == "" {
				t.Fatalf("PreviewSchedule = %#v, %v", got, err)
			}
		}},
		{"create", "POST", "", "rank-create", `{"kind":"rank","name":"Weekly","cadence":{"frequency":"weekly","cron_expression":null},"settings":{"serp_depth":null},"review":` + reviewJSON + `}`, "scheduleCreate", 201, func(t *testing.T, c *Client) {
			got, err := c.CreateSchedule(ctx, parityProject, CreateRankSchedule{
				Name: "Weekly", Cadence: RankScheduleCadenceInput{Frequency: RankCheckFrequencyWeekly, CronExpression: &null},
				Settings: &RankScheduleSettingsPatch{SerpDepth: &NullableInt{}}, Review: &review,
			}, WithIdempotencyKey("rank-create"))
			if err != nil || got.ID != parityRank {
				t.Fatalf("CreateSchedule = %#v, %v", got, err)
			}
		}},
		{"update", "PATCH", "/" + parityData, "state-update", `{"state":"paused","review":` + reviewJSON + `}`, "scheduleUpdate", 200, func(t *testing.T, c *Client) {
			got, err := c.UpdateSchedule(ctx, parityProject, parityData, ChangeScheduleState{State: ScheduleStatePaused, Review: &review}, WithIdempotencyKey("state-update"))
			if err != nil || got.ID != parityData {
				t.Fatalf("UpdateSchedule = %#v, %v", got, err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			options := []Option{}
			if tt.name == "preview" {
				options = append(options, WithDefaultHeader("Idempotency-Key", "ignored-default"))
			}
			client := parityClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				assertParityRequest(t, r, tt.method, parityRoot+"/schedules"+tt.suffix, tt.key, tt.body)
				if tt.name == "list" {
					q := r.URL.Query()
					if q.Get("kind") != "rank" || q.Get("state") != "archived" || q.Get("cursor") != "cursor + /" || q.Get("limit") != "11" {
						t.Fatalf("list query = %s", r.URL.RawQuery)
					}
				}
				return parityResponse(tt.status, string(fixtures[tt.fixture])), nil
			}, options...)
			tt.call(t, client)
			if calls != 1 {
				t.Fatalf("calls = %d", calls)
			}
		})
	}
}

func TestScheduleRequestVariants(t *testing.T) {
	enabled := false
	policy := NullString()
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{"AI create", CreateAISchedule{Name: "AI", Cron: "0 6 * * *", Timezone: "UTC", Enabled: &enabled, Configuration: JSONValue{"version": 1}},
			`{"kind":"ai","name":"AI","cron":"0 6 * * *","timezone":"UTC","enabled":false,"configuration":{"version":1}}`},
		{"AI patch", UpdateAISchedule{Enabled: &enabled, State: ScheduleStatePaused, NextRunAt: &policy},
			`{"kind":"ai","enabled":false,"state":"paused","next_run_at":null}`},
		{"rank patch", UpdateRankSchedule{Cadence: &RankScheduleCadencePatch{TimeOfDay: &policy}, Settings: &RankScheduleSettingsPatch{ProviderPolicy: &policy}},
			`{"kind":"rank","cadence":{"time_of_day":null},"settings":{"provider_policy":null}}`},
		{"rank membership", UpdateRankScheduleTarget{Target: RankScheduleTargetInput{KeywordIDs: []string{parityKeyword}}},
			`{"kind":"rank","target":{"keyword_ids":["` + parityKeyword + `"]}}`},
		{"preview create", PreviewCreateSchedule{Schedule: CreateRankSchedule{Name: "Ranks", Cadence: RankScheduleCadenceInput{Frequency: RankCheckFrequencyWeekly}}},
			`{"operation":"create","schedule":{"kind":"rank","name":"Ranks","cadence":{"frequency":"weekly"}}}`},
		{"preview manual", PreviewSetKeywordSchedule{KeywordIDs: []string{parityKeyword}},
			`{"operation":"set_schedule","keyword_ids":["` + parityKeyword + `"],"schedule_id":null}`},
		{"preview legacy frequency", PreviewSetKeywordFrequency{KeywordIDs: []string{parityKeyword}, Frequency: RankCheckFrequencyWeekly},
			`{"operation":"set_frequency","keyword_ids":["` + parityKeyword + `"],"frequency":"weekly"}`},
		{"preview keyword creation", PreviewCreateKeywords{Keywords: CreateKeywordsInput{Keywords: []CreateKeywordInput{{Keyword: "rank tracking"}}}},
			`{"operation":"create_keywords","keywords":{"keywords":[{"keyword":"rank tracking"}]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			assertJSONEqual(t, string(got), tt.want)
		})
	}
}

func TestSetKeywordScheduleWire(t *testing.T) {
	fixtures := parityFixtures(t)
	ctx := context.Background()
	review := ScheduleReviewSubmission{PreviewToken: "signed", ExpectedRevision: "23", WindowStart: "2026-11-18T12:00:00Z"}
	reviewJSON := `{"preview_token":"signed","expected_revision":"23","window_start":"2026-11-18T12:00:00Z"}`
	rank := parityRank
	for _, tc := range []struct {
		name  string
		id    *string
		value string
	}{
		{"assignment", &rank, strconv.Quote(rank)},
		{"manual", nil, "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := parityClient(t, func(r *http.Request) (*http.Response, error) {
				assertParityRequest(t, r, "POST", "/api/v1/keywords/bulk", "move", fmt.Sprintf(
					`{"operation":"set_schedule","keyword_ids":[%q],"schedule_id":%s,"review":%s}`, parityKeyword, tc.value, reviewJSON))
				if r.Header.Get(projectHeader) != parityProject {
					t.Fatalf("project header = %q", r.Header.Get(projectHeader))
				}
				return parityResponse(200, string(fixtures["keywordBulk"])), nil
			}, WithProjectID(parityProject))
			got, err := client.SetKeywordSchedule(ctx, SetKeywordScheduleInput{KeywordIDs: []string{parityKeyword}, ScheduleID: tc.id, Review: &review}, WithIdempotencyKey("move"))
			if err != nil || got.Operation != KeywordBulkOperationSetSchedule || len(got.Results) != 1 {
				t.Fatalf("SetKeywordSchedule = %#v, %v", got, err)
			}
		})
	}
}

func TestKeywordScheduleCreateAndPatch(t *testing.T) {
	ctx := context.Background()
	id, clear := StringValue(parityRank), NullString()
	review := ScheduleReviewSubmission{PreviewToken: "token", ExpectedRevision: "1", WindowStart: "2026-11-18T12:00:00Z"}
	keywordJSON := `{"id":"` + parityKeyword + `","project_id":"` + parityProject + `","schedule":{"schedule_id":"` + parityRank + `","schedule_state":"active","source":"keyword"}}`
	wantReview := `{"preview_token":"token","expected_revision":"1","window_start":"2026-11-18T12:00:00Z"}`
	client := parityClient(t, func(r *http.Request) (*http.Response, error) {
		switch r.Method {
		case "POST":
			assertParityRequest(t, r, "POST", parityRoot+"/keywords", "", `{"keywords":[{"keyword":"rank tracking","schedule_id":null}],"schedule_id":"`+parityRank+`","review":`+wantReview+`}`)
			return parityResponse(201, `{"created":1,"skipped":0,"results":[{"keyword":`+keywordJSON+`,"status":"created"}]}`), nil
		case "PATCH":
			assertParityRequest(t, r, "PATCH", "/api/v1/keywords/"+parityKeyword, "", `{"schedule_id":null,"review":`+wantReview+`}`)
			return parityResponse(200, keywordJSON), nil
		default:
			t.Fatalf("unexpected method %s", r.Method)
			return nil, nil
		}
	})
	created, err := client.CreateKeywords(ctx, parityProject, CreateKeywordsInput{Keywords: []CreateKeywordInput{{Keyword: "rank tracking", ScheduleID: &clear}}, ScheduleID: &id, Review: &review})
	if err != nil || len(created.Results) != 1 || *created.Results[0].Keyword.Schedule.ScheduleID != parityRank {
		t.Fatalf("CreateKeywords = %#v, %v", created, err)
	}
	updated, err := client.UpdateKeyword(ctx, parityKeyword, UpdateKeywordInput{ScheduleID: clear, Review: &review})
	if err != nil || updated.Schedule.ScheduleState == nil || *updated.Schedule.ScheduleState != ScheduleStateActive {
		t.Fatalf("UpdateKeyword = %#v, %v", updated, err)
	}
}

func TestScheduleInputGuards(t *testing.T) {
	ctx := context.Background()
	value := parityAI
	nullable := StringValue(value)
	client := parityClient(t, func(*http.Request) (*http.Response, error) {
		return parityResponse(400, "{}"), nil
	})
	target := UpdateRankScheduleTarget{Target: RankScheduleTargetInput{KeywordIDs: []string{""}}}
	tests := map[string]func() error{
		"member schedule ID": func() error { _, err := client.GetSchedule(ctx, parityProject, parityKeyword); return err },
		"preview member schedule ID": func() error {
			_, err := client.PreviewSchedule(ctx, parityProject, PreviewUpdateSchedule{ScheduleID: parityKeyword, Schedule: ChangeScheduleState{State: ScheduleStatePaused}})
			return err
		},
		"nested preview target IDs": func() error {
			_, err := client.PreviewSchedule(ctx, parityProject, PreviewUpdateSchedule{ScheduleID: parityRank, Schedule: target})
			return err
		},
		"rank membership IDs": func() error { _, err := client.UpdateSchedule(ctx, parityProject, parityRank, target); return err },
		"preview rank assignment ID": func() error {
			_, err := client.PreviewSchedule(ctx, parityProject, PreviewSetKeywordSchedule{KeywordIDs: []string{parityKeyword}, ScheduleID: &value})
			return err
		},
		"preview assignment keyword IDs": func() error {
			_, err := client.PreviewSchedule(ctx, parityProject, PreviewSetKeywordSchedule{KeywordIDs: []string{""}})
			return err
		},
		"preview legacy keyword IDs": func() error {
			_, err := client.PreviewSchedule(ctx, parityProject, PreviewSetKeywordFrequency{KeywordIDs: []string{""}})
			return err
		},
		"bulk rank assignment ID": func() error {
			_, err := client.SetKeywordSchedule(ctx, SetKeywordScheduleInput{KeywordIDs: []string{parityKeyword}, ScheduleID: &value})
			return err
		},
		"keyword row rank assignment ID": func() error {
			_, err := client.AddKeywords(ctx, parityProject, []CreateKeywordInput{{Keyword: "rank tracking", ScheduleID: &nullable}})
			return err
		},
		"keyword default rank assignment ID": func() error {
			_, err := client.CreateKeywords(ctx, parityProject, CreateKeywordsInput{ScheduleID: &nullable})
			return err
		},
		"keyword patch rank assignment ID": func() error {
			_, err := client.UpdateKeyword(ctx, parityKeyword, UpdateKeywordInput{ScheduleID: nullable})
			return err
		},
	}
	for name, call := range tests {
		t.Run(name, func(t *testing.T) { assertConfigurationError(t, call()) })
	}
}

func TestScheduleResponseGuards(t *testing.T) {
	ctx := context.Background()
	fixtures := parityFixtures(t)
	tests := []struct {
		name, body string
		call       func(*Client) error
	}{
		{"list shape", `{"data":[]}`, func(c *Client) error { _, err := c.ListSchedules(ctx, parityProject, nil); return err }},
		{"member ID shape", strings.ReplaceAll(string(fixtures["schedulePage"]), parityData, parityKeyword), func(c *Client) error { _, err := c.ListSchedules(ctx, parityProject, nil); return err }},
		{"member ID binding", strings.ReplaceAll(string(fixtures["schedule"]), parityData, parityRank), func(c *Client) error { _, err := c.GetSchedule(ctx, parityProject, parityData); return err }},
		{"preview shape", `{"requires_review":false}`, func(c *Client) error {
			_, err := c.PreviewSchedule(ctx, parityProject, PreviewSetKeywordSchedule{})
			return err
		}},
		{"empty preview", "", func(c *Client) error {
			_, err := c.PreviewSchedule(ctx, parityProject, PreviewSetKeywordSchedule{})
			return err
		}},
		{"create shape", "{}", func(c *Client) error {
			_, err := c.CreateSchedule(ctx, parityProject, CreateRankSchedule{})
			return err
		}},
		{"update shape", fmt.Sprintf(`{"id":%q}`, parityRank), func(c *Client) error {
			_, err := c.UpdateSchedule(ctx, parityProject, parityRank, ChangeScheduleState{})
			return err
		}},
		{"keyword response rank ID", fmt.Sprintf(`{"id":%q,"project_id":%q,"schedule":{"schedule_id":%q}}`, parityKeyword, parityProject, parityAI), func(c *Client) error { _, err := c.GetKeyword(ctx, parityKeyword); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := parityClient(t, func(*http.Request) (*http.Response, error) { return parityResponse(200, tt.body), nil })
			var responseError *ResponseError
			if err := tt.call(client); !errors.As(err, &responseError) {
				t.Fatalf("error = %v, want *ResponseError", err)
			}
		})
	}
}

func TestScheduleProblemTypes(t *testing.T) {
	for _, tt := range []struct {
		status           int
		code             string
		review, conflict bool
	}{
		{428, ScheduleCodeReviewRequired, true, false},
		{409, ScheduleCodeReviewStale, false, true},
		{409, ScheduleCodeDataSyncConnectionRequired, false, true},
		{409, ScheduleCodeLocalConflict, false, true},
		{409, ScheduleCodeReviewRequired, false, false},
		{428, ScheduleCodeReviewStale, false, false},
		{409, "unsupported_api_version", false, false},
	} {
		t.Run(fmt.Sprintf("%d_%s", tt.status, tt.code), func(t *testing.T) {
			client := parityClient(t, func(*http.Request) (*http.Response, error) {
				resp := parityResponse(tt.status, fmt.Sprintf(`{"type":"about:blank","code":%q,"detail":"review detail","details":{"revision":"12"}}`, tt.code))
				resp.Header.Set("Set-Cookie", "sensitive")
				return resp, nil
			})
			_, err := client.UpdateSchedule(context.Background(), parityProject, parityRank, ChangeScheduleState{State: ScheduleStateActive})
			var review *ScheduleReviewRequiredError
			var conflict *ScheduleConflictError
			var base *APIError
			var sdkError BisibilityError
			if errors.As(err, &review) != tt.review || errors.As(err, &conflict) != tt.conflict {
				t.Fatalf("unexpected type %T", err)
			}
			if !errors.As(err, &base) || !errors.As(err, &sdkError) || base.Code() != tt.code || base.StatusCode != tt.status ||
				err.Error() != "review detail" || base.Header.Get("Set-Cookie") != "" || string(base.Problem.Extensions["details"]) != `{"revision":"12"}` {
				t.Fatalf("unexpected error %#v", err)
			}
		})
	}
}
