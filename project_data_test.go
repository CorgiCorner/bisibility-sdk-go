package bisibility

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

const dataFixtureCursor = "cursor_2"

// operationFixture returns the recorded answer of one operation.
func operationFixture(t *testing.T, operationID string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/project-data-assistant.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	if fixtures[operationID] == nil {
		t.Fatalf("no fixture for %s", operationID)
	}
	// time.Time writes no zero milliseconds.
	return strings.ReplaceAll(string(fixtures[operationID]), ".000Z", "Z")
}

type operationCase struct {
	name, operationID, method, path, query, body string
	call                                         func(*Client) (any, error)
}

// runOperationCases checks the request and that no part of the recorded answer is lost.
func runOperationCases(t *testing.T, credential Option, authorization string, cases []operationCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			response := operationFixture(t, tt.operationID)
			calls := 0
			client, err := NewClient(credential, WithBaseURL("https://api.example.com/api/v1"), WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				assertEqual(t, r.Method, tt.method)
				assertEqual(t, r.URL.EscapedPath(), "/api/v1"+tt.path)
				assertEqual(t, r.URL.RawQuery, tt.query)
				assertEqual(t, r.Header.Get("Authorization"), authorization)
				var body []byte
				if r.Body != nil {
					body, _ = io.ReadAll(r.Body)
				}
				if tt.body == "" {
					assertEqual(t, string(body), "")
				} else {
					assertJSONEqual(t, string(body), tt.body)
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(response)), Request: r}, nil
			})}))
			if err != nil {
				t.Fatal(err)
			}
			value, err := tt.call(client)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, calls, 1)
			assertJSONEqual(t, string(encoded), response)
		})
	}
}

func TestProjectDataRequests(t *testing.T) {
	ctx := context.Background()
	project := "/projects/" + additionsProject
	runOperationCases(t, WithAPIKey(testPATKey), "Bearer "+testPATKey, []operationCase{
		{"summaries", "listProjectSummaries", "GET", "/me/project-summaries", "", "", func(c *Client) (any, error) {
			return c.ListProjectSummaries(ctx, nil)
		}},
		{"summaries page", "listProjectSummaries", "GET", "/me/project-summaries", "cursor=cursor_2&limit=5", "", func(c *Client) (any, error) {
			return c.ListProjectSummaries(ctx, &PaginationOptions{Cursor: dataFixtureCursor, Limit: 5})
		}},
		{"data sources", "getProjectDataSources", "GET", project + "/data-sources", "", "", func(c *Client) (any, error) {
			return c.GetProjectDataSources(ctx, additionsProject)
		}},
		{"refresh of every free source", "refreshProjectData", "POST", project + "/refresh", "", "", func(c *Client) (any, error) {
			return c.RefreshProjectData(ctx, additionsProject, nil)
		}},
		{"refresh without sources", "refreshProjectData", "POST", project + "/refresh", "", "", func(c *Client) (any, error) {
			return c.RefreshProjectData(ctx, additionsProject, &RefreshProjectDataInput{})
		}},
		{"refresh of one source", "refreshProjectData", "POST", project + "/refresh", "", `{"sources":["search_console"]}`, func(c *Client) (any, error) {
			return c.RefreshProjectData(ctx, additionsProject, &RefreshProjectDataInput{Sources: []DataSourceID{DataSourceSearchConsole}})
		}},
		{"rank movers", "listRankMovers", "GET", project + "/rank-movers", "", "", func(c *Client) (any, error) {
			return c.ListRankMovers(ctx, additionsProject, nil)
		}},
		{"filtered rank movers", "listRankMovers", "GET", project + "/rank-movers", "device=mobile&limit=50&location_key=US%2FTexas%2FAustin&period=28", "", func(c *Client) (any, error) {
			return c.ListRankMovers(ctx, additionsProject, &ListRankMoversOptions{PeriodDays: 28, Device: DeviceMobile, LocationKey: "US/Texas/Austin", Limit: 50})
		}},
	})
}

func TestProjectSummariesPagerReadsEveryPage(t *testing.T) {
	page := operationFixture(t, "listProjectSummaries")
	var queries []string
	client, err := NewClient(WithAPIKey(testPATKey), WithBaseURL("https://api.example.com/api/v1"), WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		queries = append(queries, r.URL.RawQuery)
		body := page
		if len(queries) == 1 {
			body = strings.Replace(page, `"next_cursor": null`, `"next_cursor": "`+dataFixtureCursor+`"`, 1)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	items := collectPager(t, client.IterateProjectSummaries(context.Background(), &PaginationOptions{Limit: 1}))
	assertEqual(t, len(items), 2)
	assertEqual(t, strings.Join(queries, " "), "limit=1 cursor=cursor_2&limit=1")
}

func TestRefreshProjectDataRepeatsOnlyWithAKey(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options []RequestOption
		calls   int
	}{
		{"without a key", nil, 1},
		{"with a key", []RequestOption{WithIdempotencyKey("k1")}, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := additionsClient(t, http.StatusServiceUnavailable, `{"title":"Unavailable","status":503}`, func(r *http.Request) {
				calls++
				assertEqual(t, r.Header.Get("Idempotency-Key") != "", len(tt.options) > 0)
			})
			if _, err := client.RefreshProjectData(context.Background(), additionsProject, nil, tt.options...); err == nil {
				t.Fatal("expected an error")
			}
			assertEqual(t, calls, tt.calls)
		})
	}
}

func TestProjectDataRejectsForeignIDs(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		operationID, id string
		call            func(*Client) error
	}{
		{"listProjectSummaries", additionsProject, func(c *Client) error { _, err := c.ListProjectSummaries(ctx, nil); return err }},
		{"getProjectDataSources", additionsProject, func(c *Client) error { _, err := c.GetProjectDataSources(ctx, additionsProject); return err }},
		{"refreshProjectData", additionsProject, func(c *Client) error { _, err := c.RefreshProjectData(ctx, additionsProject, nil); return err }},
		{"listRankMovers", additionsProject, func(c *Client) error { _, err := c.ListRankMovers(ctx, additionsProject, nil); return err }},
		{"listRankMovers", strictID(PublicIDPrefixKeyword), func(c *Client) error { _, err := c.ListRankMovers(ctx, additionsProject, nil); return err }},
	} {
		t.Run(tt.operationID+" "+tt.id, func(t *testing.T) {
			body := strings.ReplaceAll(operationFixture(t, tt.operationID), tt.id, "42")
			var response *ResponseError
			if err := tt.call(additionsClient(t, http.StatusOK, body, func(*http.Request) {})); !errors.As(err, &response) {
				t.Fatalf("expected a response error, got %v", err)
			}
		})
	}
}
