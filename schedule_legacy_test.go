package bisibility_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	bisibility "bisibility.com/sdk-go"
)

type legacyScheduleTransport func(*http.Request) (*http.Response, error)

func (f legacyScheduleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// This external consumer test also runs against the previous released module.
func TestLegacyScheduleCompatibility(t *testing.T) {
	const suffix = "a00000000000000000000000"
	const project = "prj_" + suffix
	const keyword = "kw_" + suffix
	const schedule = "ais_" + suffix
	const projectPath = "/api/v1/projects/" + project
	const promptPath = projectPath + "/prompt-tracker/schedules"
	const keywordJSON = `{"id":"` + keyword + `","project_id":"` + project + `","schedule":{"frequency":"weekly"}}`
	const promptJSON = `{"id":"` + schedule + `","name":"Weekly"}`

	requests := []struct {
		method, path, response string
		assert                 func(map[string]any)
	}{
		{"POST", projectPath + "/keywords", `{"created":1,"results":[{"keyword":` + keywordJSON + `,"status":"created"}]}`, func(m map[string]any) {
			item := m["keywords"].([]any)[0].(map[string]any)
			if item["schedule"].(map[string]any)["frequency"] != "weekly" {
				t.Fatalf("legacy create = %#v", m)
			}
		}},
		{"PATCH", "/api/v1/keywords/" + keyword, keywordJSON, func(m map[string]any) {
			if m["frequency"] != "weekly" {
				t.Fatalf("legacy patch = %#v", m)
			}
		}},
		{"POST", "/api/v1/keywords/bulk", `{"operation":"set_frequency","results":[{"keyword_id":"` + keyword + `","status":"updated"}]}`, func(m map[string]any) {
			if m["operation"] != "set_frequency" || m["frequency"] != "weekly" || m["schedule"].(map[string]any)["frequency"] != "weekly" {
				t.Fatalf("legacy bulk = %#v", m)
			}
		}},
		{"GET", promptPath, `{"data":[` + promptJSON + `],"meta":{"next_cursor":null}}`, nil},
		{"POST", promptPath, `{"data":` + promptJSON + `}`, func(m map[string]any) {
			if m["cron"] != "0 6 * * 1" || m["consent"] != true {
				t.Fatalf("legacy prompt create = %#v", m)
			}
		}},
		{"PATCH", promptPath + "/" + schedule, `{"data":` + promptJSON + `}`, func(m map[string]any) {
			if m["enabled"] != false || m["consent"] != false {
				t.Fatalf("legacy prompt patch = %#v", m)
			}
		}},
		{"DELETE", promptPath + "/" + schedule, `{"data":` + promptJSON + `}`, nil},
	}

	calls := 0
	transport := legacyScheduleTransport(func(r *http.Request) (*http.Response, error) {
		if calls == len(requests) {
			t.Fatalf("unexpected extra request %s %s", r.Method, r.URL)
		}
		want := requests[calls]
		calls++
		if r.Method != want.method || r.URL.Path != want.path {
			t.Fatalf("request %d = %s %s, want %s %s", calls, r.Method, r.URL, want.method, want.path)
		}
		if want.assert != nil {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			want.assert(body)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(want.response))}, nil
	})
	client, err := bisibility.NewClient(bisibility.WithBaseURL("https://api.example.com/api/v1"), bisibility.WithAPIKey("bsb_key_test_legacy"), bisibility.WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	frequency := bisibility.RankCheckFrequencyWeekly
	legacy := &bisibility.KeywordScheduleInput{Frequency: frequency}
	created, err := client.CreateKeywords(ctx, project, bisibility.CreateKeywordsInput{Keywords: []bisibility.CreateKeywordInput{{Keyword: "rank history", Schedule: legacy}}})
	if err != nil || created.Results[0].Keyword.Schedule.Frequency != frequency {
		t.Fatalf("legacy keyword creation = %#v, %v", created, err)
	}
	updated, err := client.UpdateKeyword(ctx, keyword, bisibility.UpdateKeywordInput{Frequency: &frequency})
	if err != nil || updated.Schedule.Frequency != frequency {
		t.Fatalf("legacy keyword patch = %#v, %v", updated, err)
	}
	bulk, err := client.BulkUpdateKeywords(ctx, bisibility.KeywordBulkInput{KeywordIDs: []string{keyword}, Operation: bisibility.KeywordBulkOperationSetFrequency, Frequency: &frequency, Schedule: legacy})
	if err != nil || bulk.Operation != bisibility.KeywordBulkOperationSetFrequency {
		t.Fatalf("legacy keyword bulk = %#v, %v", bulk, err)
	}
	list, err := client.ListPromptTrackerSchedules(ctx, project, nil)
	if err != nil || list.Data[0].ID != schedule {
		t.Fatalf("legacy prompt list = %#v, %v", list, err)
	}
	result, err := client.CreatePromptTrackerSchedule(ctx, project, bisibility.PromptTrackerScheduleInput{
		Name: "Weekly", Cron: "0 6 * * 1", Timezone: "UTC", Consent: true, Configuration: bisibility.PromptTrackerRunInput{Consent: true},
	})
	if err != nil || result.Data.ID != schedule {
		t.Fatalf("legacy prompt create = %#v, %v", result, err)
	}
	enabled := false
	result, err = client.UpdatePromptTrackerSchedule(ctx, project, schedule, bisibility.PromptTrackerSchedulePatch{Enabled: &enabled})
	if err != nil || result.Data.ID != schedule {
		t.Fatalf("legacy prompt patch = %#v, %v", result, err)
	}
	result, err = client.ArchivePromptTrackerSchedule(ctx, project, schedule)
	if err != nil || result.Data.ID != schedule {
		t.Fatalf("legacy prompt archive = %#v, %v", result, err)
	}
	if calls != len(requests) {
		t.Fatalf("requests = %d, want %d", calls, len(requests))
	}
}
