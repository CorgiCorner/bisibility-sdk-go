package bisibility

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	assistantToken     = "opaque-access-token"
	assistantRequestID = "0b6f7a52-6c1e-4f0a-9d53-2f6f1f0c8a11"
)

func TestAssistantRequests(t *testing.T) {
	ctx := context.Background()
	assistant := "/projects/" + additionsProject + "/assistant"
	conversationID, tokens, cost := "conversation-1", 500, 25
	hash := strings.Repeat("a", 64)
	runOperationCases(t, WithAccessToken(assistantToken), "Bearer "+assistantToken, []operationCase{
		{"config", "getAssistantConfig", "GET", assistant + "/config", "", "", func(c *Client) (any, error) {
			return c.GetAssistantConfig(ctx, additionsProject)
		}},
		{"funding", "setAssistantFunding", "PUT", assistant + "/funding", "", `{"mode":"byok","provider":"openai"}`, func(c *Client) (any, error) {
			return c.SetAssistantFunding(ctx, additionsProject, SetAssistantFundingInput{Mode: AssistantFundingModeBYOK, Provider: AssistantProviderOpenAI})
		}},
		{"conversations", "listAssistantConversations", "GET", assistant + "/conversations", "", "", func(c *Client) (any, error) {
			return c.ListAssistantConversations(ctx, additionsProject)
		}},
		{"conversation", "getAssistantConversation", "GET", assistant + "/conversations/conversation-1", "", "", func(c *Client) (any, error) {
			return c.GetAssistantConversation(ctx, additionsProject, conversationID)
		}},
		{"conversation ID as one path segment", "getAssistantConversation", "GET", assistant + "/conversations/a%2F..%2F%3Fb%20%C5%BC", "", "", func(c *Client) (any, error) {
			return c.GetAssistantConversation(ctx, additionsProject, "a/../?b ż")
		}},
		{"new conversation", "createAssistantTurn", "POST", assistant + "/turns", "", `{"request_id":"` + assistantRequestID + `","conversation_id":null,"text":"Which keywords dropped?"}`, func(c *Client) (any, error) {
			return c.CreateAssistantTurn(ctx, additionsProject, CreateAssistantTurnInput{RequestID: assistantRequestID, Text: StringValue("Which keywords dropped?")})
		}},
		{"turn with every field", "createAssistantTurn", "POST", assistant + "/turns", "", `{"request_id":"` + assistantRequestID + `","conversation_id":"conversation-1","retry_of_run_id":"run-1","context":{"id":"` + additionsProject + `","type":"domain"},"model_id":"model","effort":"low","max_output_tokens":500}`, func(c *Client) (any, error) {
			return c.CreateAssistantTurn(ctx, additionsProject, CreateAssistantTurnInput{
				RequestID: assistantRequestID, ConversationID: &conversationID, RetryOfRunID: StringValue("run-1"),
				Context: &NullableAssistantScreenContext{Value: &AssistantScreenContext{ID: additionsProject, Type: AssistantScreenDomain}},
				ModelID: StringValue("model"), Effort: StringValue(string(AssistantEffortLow)), MaxOutputTokens: &NullableInt{Value: &tokens},
			})
		}},
		{"turn with explicit nulls", "createAssistantTurn", "POST", assistant + "/turns", "", `{"request_id":"` + assistantRequestID + `","conversation_id":null,"text":null,"retry_of_run_id":null,"context":null,"model_id":null,"effort":null,"max_output_tokens":null}`, func(c *Client) (any, error) {
			return c.CreateAssistantTurn(ctx, additionsProject, CreateAssistantTurnInput{
				RequestID: assistantRequestID, Text: NullString(), RetryOfRunID: NullString(), Context: &NullableAssistantScreenContext{},
				ModelID: NullString(), Effort: NullString(), MaxOutputTokens: &NullableInt{},
			})
		}},
		{"stop", "stopAssistantRun", "POST", assistant + "/runs/run-1/stop", "", "", func(c *Client) (any, error) {
			return c.StopAssistantRun(ctx, additionsProject, "run-1")
		}},
		{"approval", "decideAssistantToolCall", "POST", assistant + "/tool-calls/call-1/decision", "", `{"request_id":"` + assistantRequestID + `","decision":"approve","args_hash":"` + hash + `","max_cost_cents":25}`, func(c *Client) (any, error) {
			return c.DecideAssistantToolCall(ctx, additionsProject, "call-1", DecideAssistantToolCallInput{RequestID: assistantRequestID, Decision: AssistantDecisionApprove, ArgsHash: hash, MaxCostCents: &cost})
		}},
		// The ID equals a resource name whose IDs are checked elsewhere.
		{"denial without a cost", "decideAssistantToolCall", "POST", assistant + "/tool-calls/webhooks/decision", "", `{"request_id":"` + assistantRequestID + `","decision":"deny","args_hash":"` + hash + `","max_cost_cents":null}`, func(c *Client) (any, error) {
			return c.DecideAssistantToolCall(ctx, additionsProject, "webhooks", DecideAssistantToolCallInput{RequestID: assistantRequestID, Decision: AssistantDecisionDeny, ArgsHash: hash})
		}},
	})
}

func TestAssistantWritesAreNeverRepeated(t *testing.T) {
	ctx := context.Background()
	for name, call := range map[string]func(*Client) error{
		"turn": func(c *Client) error {
			_, err := c.CreateAssistantTurn(ctx, additionsProject, CreateAssistantTurnInput{RequestID: assistantRequestID, Text: StringValue("a")}, WithIdempotencyKey("k1"))
			return err
		},
		"decision": func(c *Client) error {
			_, err := c.DecideAssistantToolCall(ctx, additionsProject, "call-1", DecideAssistantToolCallInput{RequestID: assistantRequestID, Decision: AssistantDecisionDeny}, WithIdempotencyKey("k1"))
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			client := additionsClient(t, http.StatusServiceUnavailable, `{"title":"Unavailable","status":503}`, func(r *http.Request) {
				calls++
				assertEqual(t, r.Header.Get("Idempotency-Key"), "")
			})
			if call(client) == nil {
				t.Fatal("expected an error")
			}
			assertEqual(t, calls, 1)
		})
	}
}

func TestAssistantRejectsInvalidInputBeforeSending(t *testing.T) {
	ctx := context.Background()
	client := additionsClient(t, http.StatusOK, `{}`, func(*http.Request) { t.Error("request was sent") })
	turn := CreateAssistantTurnInput{RequestID: assistantRequestID, Text: StringValue("a")}
	calls := map[string]func() error{
		"turn without a request ID": func() error {
			_, err := client.CreateAssistantTurn(ctx, additionsProject, CreateAssistantTurnInput{Text: StringValue("a")})
			return err
		},
		"decision without a request ID": func() error {
			_, err := client.DecideAssistantToolCall(ctx, additionsProject, "call-1", DecideAssistantToolCallInput{Decision: AssistantDecisionDeny})
			return err
		},
		"project of another type": func() error {
			_, err := client.GetAssistantConfig(ctx, additionsConnection)
			return err
		},
		"stream of another project type": func() error {
			return client.StreamAssistantRunEvents(ctx, additionsConnection, "run-1", 0).Err()
		},
		"negative after": func() error { return client.StreamAssistantRunEvents(ctx, additionsProject, "run-1", -1).Err() },
		"large after": func() error {
			return client.StreamAssistantRunEvents(ctx, additionsProject, "run-1", 2147483648).Err()
		},
	}
	for name, id := range map[string]string{"empty": "", "dot": ".", "dots": "..", "long": strings.Repeat("ż", 65)} {
		calls[name+" conversation ID"] = func() error {
			_, err := client.GetAssistantConversation(ctx, additionsProject, id)
			return err
		}
		calls[name+" conversation ID in a turn"] = func() error {
			input := turn
			input.ConversationID = &id
			_, err := client.CreateAssistantTurn(ctx, additionsProject, input)
			return err
		}
		calls[name+" run ID in a turn"] = func() error {
			input := turn
			input.RetryOfRunID = StringValue(id)
			_, err := client.CreateAssistantTurn(ctx, additionsProject, input)
			return err
		}
		calls[name+" run ID"] = func() error {
			_, err := client.StopAssistantRun(ctx, additionsProject, id)
			return err
		}
		calls[name+" run ID of a stream"] = func() error {
			stream := client.StreamAssistantRunEvents(ctx, additionsProject, id, 0)
			if stream.Next() {
				t.Error("an invalid stream returned an event")
			}
			return stream.Err()
		}
		calls[name+" tool call ID"] = func() error {
			_, err := client.DecideAssistantToolCall(ctx, additionsProject, id, DecideAssistantToolCallInput{RequestID: assistantRequestID})
			return err
		}
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			var configuration *ConfigurationError
			if err := call(); !errors.As(err, &configuration) {
				t.Fatalf("expected a configuration error, got %v", err)
			}
		})
	}
}

func TestOpaqueIDLengthCountsCharacters(t *testing.T) {
	if err := requireOpaqueID(strings.Repeat("ż", 64), "runID"); err != nil {
		t.Fatal(err)
	}
}

func TestAssistantMessageParts(t *testing.T) {
	call := assistantCallJSON("completed")
	for _, tt := range []struct {
		body  string
		valid bool
	}{
		{`{"type":"text","text":""}`, true},
		{`{"type":"tool","call":` + call + `}`, true},
		{`{"type":"notice","code":"future_code","message":"m"}`, true},
		{`{"type":"future","text":5}`, true},
		{`{"type":"future","call":{"id":"call-1"}}`, true},
		{`{"type":"future","call":"call-1"}`, true},
		{`{"type":"text"}`, false},
		{`{"type":"tool","call":null}`, false},
		{`{"type":"tool","call":{}}`, false},
		{`{"type":"tool","call":` + strings.Replace(call, `"title":"Check"`, `"title":null`, 1) + `}`, false},
		{`{"type":"notice","message":"m"}`, false},
		{`{"text":"a"}`, false},
	} {
		var part AssistantMessagePart
		if err := json.Unmarshal([]byte(tt.body), &part); (err == nil) != tt.valid {
			t.Errorf("%s: %v", tt.body, err)
		}
	}
}

func TestAccessToken(t *testing.T) {
	apiKey, accessToken := WithAPIKey(testPATKey), WithAccessToken(assistantToken)
	for name, options := range map[string][]Option{
		"key first":   {apiKey, accessToken},
		"token first": {accessToken, apiKey},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewClient(options...)
			var configuration *ConfigurationError
			if !errors.As(err, &configuration) {
				t.Fatalf("expected a configuration error, got %v", err)
			}
			if strings.Contains(err.Error(), testPATKey) || strings.Contains(err.Error(), assistantToken) {
				t.Fatal("the error shows a credential")
			}
		})
	}
	t.Run("neither", func(t *testing.T) {
		client, err := NewClient(WithAPIKey(""), WithAccessToken(""))
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.ListProjects(context.Background())
		if err == nil || !strings.Contains(err.Error(), "apiKey") || !strings.Contains(err.Error(), "accessToken") {
			t.Fatalf("the error does not name both credentials: %v", err)
		}
	})
	t.Run("white space around it", func(t *testing.T) {
		for _, option := range []Option{WithAPIKey(" " + testPATKey + "\r\n"), WithAccessToken("\n" + testPATKey + "\n")} {
			client, err := NewClient(option)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, client.bearerToken(), testPATKey)
		}
	})
	t.Run("not sendable", func(t *testing.T) {
		for _, option := range []Option{
			WithAPIKey(testPATKey + "\nsecret"), WithAPIKey(testPATKey + "ł"),
			WithAccessToken(assistantToken + "\nsecret"), WithAccessToken(assistantToken + "\x7f"),
		} {
			_, err := NewClient(option)
			var configuration *ConfigurationError
			if !errors.As(err, &configuration) {
				t.Fatalf("expected a configuration error, got %v", err)
			}
			if strings.Contains(err.Error(), testPATKey) || strings.Contains(err.Error(), assistantToken) {
				t.Fatal("the error shows a credential")
			}
		}
	})
	t.Run("printed client", func(t *testing.T) {
		for _, option := range []Option{apiKey, accessToken} {
			client, err := NewClient(option)
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{fmt.Sprintf("%v %+v %#v", client, client, client), fmt.Sprintf("%v %+v %#v", *client, *client, *client)} {
				if strings.Contains(text, testPATKey) || strings.Contains(text, assistantToken) {
					t.Fatal("the text shows a credential")
				}
			}
		}
	})
	t.Run("client without NewClient", func(t *testing.T) {
		var configuration *ConfigurationError
		if _, err := (&Client{}).ListProjects(context.Background()); !errors.As(err, &configuration) {
			t.Fatalf("expected a configuration error, got %v", err)
		}
	})
	t.Run("a migration token keeps its place", func(t *testing.T) {
		config := newRequestConfig()
		applyMigrationToken(&config, "mig_example")
		client, err := NewClient(accessToken)
		if err != nil {
			t.Fatal(err)
		}
		request, _, err := client.newRequest(context.Background(), http.MethodPost, "/cloud/import", config)
		if err != nil {
			t.Fatal(err)
		}
		assertEqual(t, request.Header.Get("Authorization"), "Bearer mig_example")
	})
}
