package bisibility

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	additionsProject    = "prj_a00000000000000000000000"
	additionsConnection = "conn_a00000000000000000000000"
	checkedWeakSpots    = `{"rows":[{"keyword":"rank tracker","serp_strength":{"checked_at":"2026-12-21T12:00:00Z","results":[{"position":1,"domain":"example.com","url":"https://example.com/","title":"Example","domain_rank":0,"own":false},{"position":2,"domain":null,"url":null,"title":null,"domain_rank":null,"own":false}]},"weak_spots":{"threshold":100,"count":1,"first_position":1,"unknown_count":1}},{"keyword":"site:example.com","serp_strength":null,"weak_spots":null}],"cached_count":0,"checked_count":1,"failed_count":1,"cost_cents":0.42,"provider":"dataforseo","ranks_unavailable":false}`
	estimatedWeakSpots  = `{"rows":[],"cached_count":0,"checked_count":0,"checked_count_estimate":2,"failed_count":0,"cost_cents":0,"estimate":true,"estimated_cost_cents":0.84,"provider":"dataforseo","ranks_unavailable":false}`
	aiSearchFixture     = `{"property":"sc-domain:example.com","search_type":"web","dimension":"page","start_date":"2026-11-01","end_date":"2026-11-28","source":"future_source","rows":[{"key":"https://example.com/","clicks":0,"impressions":0,"ctr":null}],"totals":{"clicks":3,"impressions":30,"ctr":0.1},"coverage":{"data_through":null,"history_floor":"2026-05-18","fully_covered":false},"result":{"next_offset":1,"row_cap":1,"rows_returned":1}}`
	policyFixture       = `{"project_id":"` + additionsProject + `","state":"ready","policy_epoch":"9007199254740993","manual_ttl_ms":null,"cadence_grace_ms":60000,"project_writable":true}`
	savedPolicyFixture  = `{"project_id":"` + additionsProject + `","state":"ready","policy_epoch":"9007199254740994","changed":true,"repreview_required":true}`
)

func additionsClient(t *testing.T, status int, body string, inspect func(*http.Request)) *Client {
	t.Helper()
	client, err := NewClient(WithAPIKey(testPATKey), WithBaseURL("https://api.example.com/api/v1"), WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		inspect(r)
		return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": {"0"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestWeakSpotsAISearchAndPolicyRequests(t *testing.T) {
	ctx := context.Background()
	zero, ttl := 0, int64(3600000)
	for _, tt := range []struct {
		name, method, path, query, body, response string
		call                                      func(*Client) (any, error)
	}{
		{"weak spots", "POST", "keyword-weak-spots", "", `{"keywords":["rank tracker","site:example.com"],"connection_id":"` + additionsConnection + `","location_key":"ES@en","fresh":true,"max_cost_cents":0}`, checkedWeakSpots, func(c *Client) (any, error) {
			return c.FindKeywordWeakSpots(ctx, additionsProject, FindKeywordWeakSpotsInput{Keywords: []string{"rank tracker", "site:example.com"}, ConnectionID: additionsConnection, LocationKey: "ES@en", Fresh: true, MaxCostCents: &zero})
		}},
		{"weak spots estimate", "POST", "keyword-weak-spots", "", `{"keywords":["a","b"],"estimate_only":true}`, estimatedWeakSpots, func(c *Client) (any, error) {
			return c.FindKeywordWeakSpots(ctx, additionsProject, FindKeywordWeakSpotsInput{Keywords: []string{"a", "b"}, EstimateOnly: true})
		}},
		{"AI Search defaults", "GET", "analytics/ai-search", "", "", aiSearchFixture, func(c *Client) (any, error) {
			return c.GetAISearchPerformance(ctx, additionsProject, nil)
		}},
		{"AI Search options", "GET", "analytics/ai-search", "dimension=device&end_date=2026-11-28&limit=200&offset=50&period=90&property=sc-domain%3Aexample.com&search_type=webMultimodal&start_date=2026-11-01", "", aiSearchFixture, func(c *Client) (any, error) {
			return c.GetAISearchPerformance(ctx, additionsProject, &AISearchPerformanceOptions{Dimension: AISearchDimensionDevice, StartDate: "2026-11-01", EndDate: "2026-11-28", PeriodDays: 90, Limit: 200, Offset: 50, Property: "sc-domain:example.com", SearchType: AISearchTypeWebMultimodal})
		}},
		{"policy", "GET", "measurement-policy", "", "", policyFixture, func(c *Client) (any, error) {
			return c.GetMeasurementPolicy(ctx, additionsProject)
		}},
		{"policy save", "PUT", "measurement-policy", "", `{"expected_policy_epoch":"9007199254740993","manual_ttl_ms":3600000,"cadence_grace_ms":null,"confirmed":true}`, savedPolicyFixture, func(c *Client) (any, error) {
			return c.ConfigureMeasurementPolicy(ctx, additionsProject, ConfigureMeasurementPolicyInput{ExpectedPolicyEpoch: "9007199254740993", ManualTTLMS: &ttl, Confirmed: true})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := additionsClient(t, http.StatusOK, tt.response, func(r *http.Request) {
				calls++
				assertEqual(t, r.Method, tt.method)
				assertEqual(t, r.URL.Path, "/api/v1/projects/"+additionsProject+"/"+tt.path)
				assertEqual(t, r.URL.RawQuery, tt.query)
				var body []byte
				if r.Body != nil {
					body, _ = io.ReadAll(r.Body)
				}
				if tt.body == "" {
					assertEqual(t, string(body), "")
				} else {
					assertJSONEqual(t, string(body), tt.body)
				}
			})
			value, err := tt.call(client)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, calls, 1)
			assertJSONEqual(t, string(encoded), tt.response)
		})
	}
}

func TestWeakSpotsAndPolicyRetries(t *testing.T) {
	ctx := context.Background()
	spots := FindKeywordWeakSpotsInput{Keywords: []string{"a"}}
	for _, tt := range []struct {
		name    string
		retried bool
		call    func(*Client) error
	}{
		{"paid check without a key", false, func(c *Client) error {
			_, err := c.FindKeywordWeakSpots(ctx, additionsProject, spots)
			return err
		}},
		{"paid check with a key", true, func(c *Client) error {
			_, err := c.FindKeywordWeakSpots(ctx, additionsProject, spots, WithIdempotencyKey("k1"))
			return err
		}},
		{"policy save", true, func(c *Client) error {
			_, err := c.ConfigureMeasurementPolicy(ctx, additionsProject, ConfigureMeasurementPolicyInput{ExpectedPolicyEpoch: "1", Confirmed: true})
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := additionsClient(t, http.StatusServiceUnavailable, `{"title":"Unavailable","status":503}`, func(*http.Request) { calls++ })
			if tt.call(client) == nil {
				t.Fatal("expected an error")
			}
			assertEqual(t, calls > 1, tt.retried)
		})
	}
}

func TestWeakSpotsAndPolicyRejectInvalidInput(t *testing.T) {
	ctx := context.Background()
	client := additionsClient(t, http.StatusOK, `{}`, func(*http.Request) { t.Error("request was sent") })
	for name, call := range map[string]func() error{
		"connection of another type": func() error {
			_, err := client.FindKeywordWeakSpots(ctx, additionsProject, FindKeywordWeakSpotsInput{Keywords: []string{"a"}, ConnectionID: additionsProject})
			return err
		},
		"unconfirmed policy": func() error {
			_, err := client.ConfigureMeasurementPolicy(ctx, additionsProject, ConfigureMeasurementPolicyInput{ExpectedPolicyEpoch: "1"})
			return err
		},
		"missing epoch": func() error {
			_, err := client.ConfigureMeasurementPolicy(ctx, additionsProject, ConfigureMeasurementPolicyInput{Confirmed: true})
			return err
		},
		"project of another type": func() error {
			_, err := client.GetAISearchPerformance(ctx, additionsConnection, nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			var configuration *ConfigurationError
			if err := call(); !errors.As(err, &configuration) {
				t.Fatalf("expected a configuration error, got %v", err)
			}
		})
	}
}

func TestResearchRowWeakSpots(t *testing.T) {
	var row KeywordResearchRow
	if err := json.Unmarshal([]byte(`{"keyword":"a","source":"idea","already_tracked":false}`), &row); err != nil {
		t.Fatal(err)
	}
	if row.SERPStrength != nil {
		t.Fatal("a server without weak spots produced a check")
	}
	if err := json.Unmarshal([]byte(`{"keyword":"a","serp_strength":{"checked_at":"2026-12-21T12:00:00Z","results":[{"position":1,"domain_rank":0},{"position":2,"domain_rank":null}]}}`), &row); err != nil {
		t.Fatal(err)
	}
	results := row.SERPStrength.Results
	if results[0].DomainRank == nil || *results[0].DomainRank != 0 || results[1].DomainRank != nil {
		t.Fatal("a zero rank and an unknown rank must stay different")
	}
}

func TestWeakSpotsWaitMinutesWithTheDefaultClient(t *testing.T) {
	remaining := func(t *testing.T, timeout time.Duration) time.Duration {
		t.Helper()
		var left time.Duration
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if deadline, ok := r.Context().Deadline(); ok {
				left = time.Until(deadline)
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(checkedWeakSpots)), Request: r}, nil
		})
		options := []Option{WithAPIKey(testPATKey), WithBaseURL("https://api.example.com/api/v1")}
		if timeout > 0 {
			options = append(options, WithHTTPClient(&http.Client{Transport: transport, Timeout: timeout}))
		}
		client, err := NewClient(options...)
		if err != nil {
			t.Fatal(err)
		}
		if timeout == 0 {
			client.httpClient.Transport = transport
		}
		if _, err := client.FindKeywordWeakSpots(context.Background(), additionsProject, FindKeywordWeakSpotsInput{Keywords: []string{"a"}}); err != nil {
			t.Fatal(err)
		}
		if timeout == 0 {
			assertEqual(t, client.httpClient.Timeout, defaultHTTPTimeout)
		}
		return left
	}
	if left := remaining(t, 0); left < 4*time.Minute || left > weakSpotsTimeout {
		t.Fatalf("default client gives the check %s, want about %s", left, weakSpotsTimeout)
	}
	if left := remaining(t, 10*time.Second); left <= 0 || left > 10*time.Second {
		t.Fatalf("custom client gives the check %s, want at most 10s", left)
	}
}
