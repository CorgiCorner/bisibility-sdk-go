package bisibility

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

const playgroundUUID = "00000000-0000-4000-8000-000000000000"

func playgroundDraft() ModelPlaygroundPreviewInput {
	return ModelPlaygroundPreviewInput{
		Version: 1, Prompt: "Compare search providers", ResponseLanguage: "en",
		Columns: []ModelPlaygroundColumnInput{{
			ColumnID: playgroundUUID, ConnectionID: parityConn, ModelID: "vendor/model",
			Payment:    ModelPlaygroundPayment{FundingSource: "byok", OptionID: "own:example"},
			ProviderID: ModelPlaygroundProviderOpenRouter, SourceKind: "raw_model",
			Settings: ModelPlaygroundColumnSettings{MaxOutputTokens: 200, Search: ModelPlaygroundSearchSettings{Mode: ModelPlaygroundSearchOff}},
		}},
	}
}

func TestModelPlaygroundWire(t *testing.T) {
	ctx := context.Background()
	fixtures := parityFixtures(t)
	runPath := parityRoot + "/model-playground/runs"
	body := fmt.Sprintf(`{"version":1,"prompt":"Compare search providers","response_language":"en","columns":[{"column_id":%q,"connection_id":%q,"model_id":"vendor/model","payment":{"funding_source":"byok","option_id":"own:example"},"provider_id":"openrouter","source_kind":"raw_model","settings":{"max_output_tokens":200,"search":{"mode":"off"}}}]}`, playgroundUUID, parityConn)
	runFixture := "run"
	client := parityClient(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case parityRoot + "/model-playground/catalog":
			assertParityRequest(t, r, "GET", r.URL.Path, "default", "")
			query := r.URL.Query()
			if query.Get("connection_id") != parityConn || query.Get("provider_id") != "openrouter" || query.Get("workspace_id") != "workspace + /" {
				t.Fatalf("catalog query = %s", r.URL.RawQuery)
			}
			return parityResponse(200, string(fixtures["catalog"])), nil
		case runPath + "/estimate":
			assertParityRequest(t, r, "POST", r.URL.Path, "", body)
			return parityResponse(200, string(fixtures["estimate"])), nil
		case runPath + "/preview":
			assertParityRequest(t, r, "POST", r.URL.Path, "", body)
			return parityResponse(200, string(fixtures["quote"])), nil
		case runPath + "/" + playgroundUUID:
			assertParityRequest(t, r, "GET", r.URL.Path, "default", "")
			return parityResponse(200, string(fixtures[runFixture])), nil
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
			return nil, nil
		}
	}, WithDefaultHeader("Idempotency-Key", "default"))
	catalog, err := client.GetModelPlaygroundCatalog(ctx, parityProject, ModelPlaygroundCatalogQuery{ProviderID: ModelPlaygroundProviderOpenRouter, ConnectionID: parityConn, WorkspaceID: "workspace + /"})
	if err != nil || len(catalog.Data.Models) != 1 || catalog.Data.Models[0].Text.DocumentationURL != "https://example.com/model-contract" {
		t.Fatalf("catalog = %#v, %v", catalog, err)
	}
	estimate, err := client.EstimateModelPlaygroundRun(ctx, parityProject, playgroundDraft(), WithIdempotencyKey("ignored"))
	if err != nil || !estimate.Data.BudgetAvailable || len(estimate.Data.Forecasts) != 1 || estimate.Data.Forecasts[0].Money.Amount != nil {
		t.Fatalf("estimate = %#v, %v", estimate, err)
	}
	quote, err := client.PreviewModelPlaygroundRun(ctx, parityProject, playgroundDraft(), WithRequestHeader("Idempotency-Key", "ignored"))
	if err != nil || quote.Data.QuoteID != playgroundUUID || quote.Data.ExpiresAt == "" {
		t.Fatalf("quote = %#v, %v", quote, err)
	}
	run, err := client.GetModelPlaygroundRun(ctx, parityProject, playgroundUUID)
	if err != nil || run.Data.ProjectID != parityProject || run.Data.RunID != playgroundUUID || len(run.Data.Columns) == 0 {
		t.Fatalf("run = %#v, %v", run, err)
	}
	result := run.Data.Columns[0].Result
	if result == nil || result.Answer == nil || len(result.Citations) == 0 || result.Citations[0].URL != "https://example.org/source" ||
		result.CostEvidence == nil || result.RoutingAttemptCredentials == nil || result.PaymentReceipt != nil {
		t.Fatalf("retained result = %#v", result)
	}
	runFixture = "runEvidence"
	run, err = client.GetModelPlaygroundRun(ctx, parityProject, playgroundUUID)
	if err != nil || run.Data.Columns[0].Result.PaymentReceipt == nil {
		t.Fatalf("run with payment receipt = %#v, %v", run, err)
	}
}

func TestModelPlaygroundAdmissionWire(t *testing.T) {
	ctx := context.Background()
	fixtures := parityFixtures(t)
	input := ModelPlaygroundCreateInput{
		Version: 1, QuoteID: playgroundUUID, Consent: ModelPlaygroundEstimateConsent,
		ConfirmUnknown: &ModelPlaygroundConfirmation{Nonce: playgroundUUID, ContentHash: "content-hash", AttemptIDs: []string{"attempt-1"}},
	}
	body := fmt.Sprintf(`{"version":1,"quote_id":%q,"consent":"non_guaranteed_estimate_v1","confirm_unknown":{"nonce":%q,"content_hash":"content-hash","attempt_ids":["attempt-1"]}}`, playgroundUUID, playgroundUUID)
	for _, tt := range []struct {
		fixture string
		kind    ModelPlaygroundAdmissionKind
	}{
		{"admitted", ModelPlaygroundAdmitted},
		{"confirmation", ModelPlaygroundConfirmationRequired},
		{"refusal", ModelPlaygroundNotDispatched},
	} {
		t.Run(tt.fixture, func(t *testing.T) {
			calls := 0
			client := parityClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				assertParityRequest(t, r, "POST", parityRoot+"/model-playground/runs", "explicit-key", body)
				if r.GetBody != nil {
					t.Fatal("paid request body can be rewound by the transport")
				}
				return parityResponse(200, string(fixtures[tt.fixture])), nil
			}, WithDefaultHeader("Idempotency-Key", "default"))
			got, err := client.CreateModelPlaygroundRun(ctx, parityProject, input, WithIdempotencyKey("explicit-key"), WithRequestHeader("Idempotency-Key", "raw"))
			if err != nil || got.Data.Kind != tt.kind || calls != 1 {
				t.Fatalf("CreateModelPlaygroundRun = %#v, %v, calls=%d", got, err, calls)
			}
			switch tt.kind {
			case ModelPlaygroundAdmitted:
				if got.Data.RunID != playgroundUUID || len(got.Data.ColumnAttempts) != 1 || len(got.Data.Attempts) != 1 || got.Data.Replayed == nil || *got.Data.Replayed {
					t.Fatalf("admission = %#v", got.Data)
				}
			case ModelPlaygroundConfirmationRequired:
				if got.Data.Nonce != playgroundUUID || len(got.Data.AttemptIDs) != 1 || got.Data.ContentHash == "" {
					t.Fatalf("confirmation = %#v", got.Data)
				}
			case ModelPlaygroundNotDispatched:
				if got.Data.Reason != "quote_expired" || got.Data.QuoteInvalidated == nil || !*got.Data.QuoteInvalidated {
					t.Fatalf("refusal = %#v", got.Data)
				}
			}
		})
	}
}

func TestModelPlaygroundInputGuards(t *testing.T) {
	ctx := context.Background()
	client := parityClient(t, func(*http.Request) (*http.Response, error) {
		return parityResponse(400, "{}"), nil
	}, WithDefaultHeader("Idempotency-Key", "inherited"))
	for _, tt := range []struct {
		name    string
		options []RequestOption
	}{
		{"inherited key", nil},
		{"raw key", []RequestOption{WithRequestHeader("Idempotency-Key", "raw")}},
		{"blank key", []RequestOption{WithIdempotencyKey(" \t ")}},
		{"oversize key", []RequestOption{WithIdempotencyKey(strings.Repeat("x", 201))}},
		{"oversize non-BMP key", []RequestOption{WithIdempotencyKey(strings.Repeat("🙂", 101))}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.CreateModelPlaygroundRun(ctx, parityProject, ModelPlaygroundCreateInput{}, tt.options...)
			assertConfigurationError(t, err)
		})
	}
	for _, tt := range []struct {
		name string
		call func() error
	}{
		{"run ID", func() error { _, err := client.GetModelPlaygroundRun(ctx, parityProject, "estimate"); return err }},
		{"missing catalog connection ID", func() error {
			_, err := client.GetModelPlaygroundCatalog(ctx, parityProject, ModelPlaygroundCatalogQuery{})
			return err
		}},
		{"invalid catalog connection ID", func() error {
			_, err := client.GetModelPlaygroundCatalog(ctx, parityProject, ModelPlaygroundCatalogQuery{ConnectionID: parityProject})
			return err
		}},
		{"missing draft connection ID", func() error {
			draft := playgroundDraft()
			draft.Columns[0].ConnectionID = ""
			_, err := client.PreviewModelPlaygroundRun(ctx, parityProject, draft)
			return err
		}},
		{"invalid draft connection ID", func() error {
			draft := playgroundDraft()
			draft.Columns[0].ConnectionID = "platform:openai"
			_, err := client.EstimateModelPlaygroundRun(ctx, parityProject, draft)
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) { assertConfigurationError(t, tt.call()) })
	}
}

func TestModelPlaygroundNoReplay(t *testing.T) {
	tests := []struct {
		name           string
		status         int
		transportError bool
	}{
		{"rate limit", 429, false}, {"server error", 500, false}, {"unavailable", 503, false}, {"transport error", 0, true}, {"redirect", 303, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := parityClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 {
					return parityResponse(200, string(parityFixtures(t)["admitted"])), nil
				}
				if tt.transportError {
					return nil, io.ErrUnexpectedEOF
				}
				resp := parityResponse(tt.status, `{"type":"about:blank"}`)
				resp.Header.Set("Location", "/api/v1/follow")
				return resp, nil
			})
			_, err := client.CreateModelPlaygroundRun(context.Background(), parityProject, ModelPlaygroundCreateInput{}, WithIdempotencyKey("paid"))
			if calls != 1 || err == nil {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
			if tt.transportError {
				var got *NetworkError
				if !errors.As(err, &got) {
					t.Fatalf("error = %T, want *NetworkError", err)
				}
			} else {
				var got *APIError
				if !errors.As(err, &got) || got.StatusCode != tt.status {
					t.Fatalf("error = %#v, want status %d", err, tt.status)
				}
			}
		})
	}
}

func TestModelPlaygroundUnavailableRetryability(t *testing.T) {
	catalog := string(parityFixtures(t)["catalog"])
	for _, tt := range []struct {
		name    string
		status  int
		details string
		calls   int
	}{
		{"false", 503, `{"retryable":false}`, 1},
		{"true", 503, `{"retryable":true}`, 2},
		{"absent", 503, `{}`, 2},
		{"null", 503, `{"retryable":null}`, 2},
		{"string", 503, `{"retryable":"false"}`, 2},
		{"rate limit", 429, `{"retryable":false}`, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := parityClient(t, func(*http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return parityResponse(tt.status, `{"type":"about:blank","code":"provider_unavailable","details":`+tt.details+`}`), nil
				}
				return parityResponse(200, catalog), nil
			})
			_, err := client.GetModelPlaygroundCatalog(context.Background(), parityProject, ModelPlaygroundCatalogQuery{ProviderID: ModelPlaygroundProviderOpenRouter, ConnectionID: parityConn})
			if calls != tt.calls || (err != nil) != (tt.calls == 1) {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
			if tt.calls == 1 {
				var got *APIError
				if !errors.As(err, &got) || got.Code() != "provider_unavailable" {
					t.Fatalf("error = %#v", err)
				}
			}
		})
	}
}

func TestModelPlaygroundResponseGuards(t *testing.T) {
	ctx := context.Background()
	fixtures := parityFixtures(t)
	run := string(fixtures["run"])
	admitted := string(fixtures["admitted"])
	tests := []struct {
		name, body string
		call       func(*Client) error
	}{
		{"catalog envelope", `{}`, func(c *Client) error {
			_, err := c.GetModelPlaygroundCatalog(ctx, parityProject, ModelPlaygroundCatalogQuery{ConnectionID: parityConn})
			return err
		}},
		{"estimate envelope", `{"data":{}}`, func(c *Client) error {
			_, err := c.EstimateModelPlaygroundRun(ctx, parityProject, playgroundDraft())
			return err
		}},
		{"preview envelope", `{"data":null}`, func(c *Client) error {
			_, err := c.PreviewModelPlaygroundRun(ctx, parityProject, playgroundDraft())
			return err
		}},
		{"admission tag", strings.Replace(admitted, `"admitted"`, `"future_kind"`, 1), func(c *Client) error {
			_, err := c.CreateModelPlaygroundRun(ctx, parityProject, ModelPlaygroundCreateInput{}, WithIdempotencyKey("key"))
			return err
		}},
		{"admission map values", strings.Replace(admitted, `"model:019a70b2-0000-7000-8000-000000000002:019a70b2-0000-7000-8000-000000000001"`, `null`, 1), func(c *Client) error {
			_, err := c.CreateModelPlaygroundRun(ctx, parityProject, ModelPlaygroundCreateInput{}, WithIdempotencyKey("key"))
			return err
		}},
	}
	for _, tt := range []struct{ name, body string }{
		{"run envelope", `{"data":{"run_id":"` + playgroundUUID + `","project_id":"` + parityProject + `"}}`},
		{"run scope", strings.Replace(run, playgroundUUID, "00000000-0000-4000-8000-000000000001", 1)},
		{"project scope", strings.Replace(run, parityProject, "prj_b00000000000000000000000", 1)},
		{"report ID", strings.Replace(run, `"report_id": null`, `"report_id": "`+parityProject+`"`, 1)},
	} {
		if tt.name != "run envelope" && tt.body == run {
			t.Fatalf("fixture mutation for %s did not apply", tt.name)
		}
		tests = append(tests, struct {
			name, body string
			call       func(*Client) error
		}{tt.name, tt.body, func(c *Client) error {
			_, err := c.GetModelPlaygroundRun(ctx, parityProject, playgroundUUID)
			return err
		}})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := parityClient(t, func(*http.Request) (*http.Response, error) { return parityResponse(200, tt.body), nil })
			var got *ResponseError
			if err := tt.call(client); !errors.As(err, &got) {
				t.Fatalf("error = %v, want *ResponseError", err)
			}
		})
	}
}
