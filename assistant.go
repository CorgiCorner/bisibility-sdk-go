package bisibility

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
)

var assistantRequestIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func requireAssistantRequestID(requestID string) error {
	if !assistantRequestIDPattern.MatchString(requestID) {
		return &ConfigurationError{Message: "RequestID must be a UUID chosen by the caller."}
	}
	return nil
}

func assistantPath(projectID, resource string) string {
	return projectResourcePath(projectID, "assistant/"+resource)
}

// GetAssistantConfig reads the models, funding, limits, starter questions, consent and free
// questions of this person in this project. It needs an app access token with the
// api:assistant scope, set with WithAccessToken.
func (c *Client) GetAssistantConfig(ctx context.Context, projectID string, options ...RequestOption) (*DataResponse[AssistantConfig], error) {
	return requestJSON[DataResponse[AssistantConfig]](c, ctx, http.MethodGet, assistantPath(projectID, "config"), newRequestConfig(options...))
}

// SetAssistantFunding stores who pays for answers in this project. Only people who manage
// provider connections may change it. It needs an app access token with the api:assistant
// scope, set with WithAccessToken.
func (c *Client) SetAssistantFunding(ctx context.Context, projectID string, input SetAssistantFundingInput, options ...RequestOption) (*DataResponse[AssistantFundingChoice], error) {
	config := newRequestConfig(options...)
	config.body = input
	return requestJSON[DataResponse[AssistantFundingChoice]](c, ctx, http.MethodPut, assistantPath(projectID, "funding"), config)
}

// ListAssistantConversations lists the 50 most recent conversations of this person in this
// project. It needs an app access token with the api:assistant scope, set with
// WithAccessToken.
func (c *Client) ListAssistantConversations(ctx context.Context, projectID string, options ...RequestOption) (*DataResponse[[]AssistantConversationSummary], error) {
	return requestJSON[DataResponse[[]AssistantConversationSummary]](c, ctx, http.MethodGet, assistantPath(projectID, "conversations"), newRequestConfig(options...))
}

// GetAssistantConversation reads one conversation with its messages and the state of each
// run. It needs an app access token with the api:assistant scope, set with WithAccessToken.
func (c *Client) GetAssistantConversation(ctx context.Context, projectID, conversationID string, options ...RequestOption) (*DataResponse[AssistantConversation], error) {
	if err := requireOpaqueID(conversationID, "conversationID"); err != nil {
		return nil, err
	}
	return requestJSON[DataResponse[AssistantConversation]](c, ctx, http.MethodGet, assistantPath(projectID, "conversations/"+url.PathEscape(conversationID)), newRequestConfig(options...))
}

// CreateAssistantTurn stores a question and returns its run at once. Follow the answer with
// StreamAssistantRunEvents. The SDK never repeats this request: after a lost response, send
// the same RequestID again to get the same run without a new charge. It needs an app access
// token with the api:assistant scope, set with WithAccessToken.
func (c *Client) CreateAssistantTurn(ctx context.Context, projectID string, input CreateAssistantTurnInput, options ...RequestOption) (*DataResponse[AssistantTurn], error) {
	if err := requireAssistantRequestID(input.RequestID); err != nil {
		return nil, err
	}
	if input.ConversationID != nil {
		if err := requireOpaqueID(*input.ConversationID, "ConversationID"); err != nil {
			return nil, err
		}
	}
	if runID := input.RetryOfRunID.Value(); runID != nil {
		if err := requireOpaqueID(*runID, "RetryOfRunID"); err != nil {
			return nil, err
		}
	}
	config := newRequestConfig(options...)
	config.body = input
	config.omitIdempotencyKey = true
	return requestJSON[DataResponse[AssistantTurn]](c, ctx, http.MethodPost, assistantPath(projectID, "turns"), config)
}

// StopAssistantRun stops a run. Repeating the call is safe. It needs an app access token with
// the api:assistant scope, set with WithAccessToken.
func (c *Client) StopAssistantRun(ctx context.Context, projectID, runID string, options ...RequestOption) (*DataResponse[AssistantRunStopped], error) {
	if err := requireOpaqueID(runID, "runID"); err != nil {
		return nil, err
	}
	return requestJSON[DataResponse[AssistantRunStopped]](c, ctx, http.MethodPost, assistantPath(projectID, "runs/"+url.PathEscape(runID)+"/stop"), newRequestConfig(options...))
}

// DecideAssistantToolCall approves or denies one proposed action. The same run then
// continues: read its events after the last number already received. The SDK never repeats
// this request, and sending the same RequestID again is safe. It needs an app access token
// with the api:assistant scope, set with WithAccessToken.
func (c *Client) DecideAssistantToolCall(ctx context.Context, projectID, toolCallID string, input DecideAssistantToolCallInput, options ...RequestOption) (*DataResponse[AssistantToolDecision], error) {
	if err := requireOpaqueID(toolCallID, "toolCallID"); err != nil {
		return nil, err
	}
	if err := requireAssistantRequestID(input.RequestID); err != nil {
		return nil, err
	}
	config := newRequestConfig(options...)
	config.body = input
	config.omitIdempotencyKey = true
	return requestJSON[DataResponse[AssistantToolDecision]](c, ctx, http.MethodPost, assistantPath(projectID, "tool-calls/"+url.PathEscape(toolCallID)+"/decision"), config)
}
