package bisibility

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
)

// AssistantFundingMode tells who pays for an answer. Response values remain open.
type AssistantFundingMode string

const (
	AssistantFundingModeCredits AssistantFundingMode = "credits"
	// AssistantFundingModeBYOK uses the project's own provider key.
	AssistantFundingModeBYOK AssistantFundingMode = "byok"
	// AssistantFundingModeFree appears only in answers, for an account on the Free plan.
	AssistantFundingModeFree AssistantFundingMode = "free"
)

// AssistantProvider names a model provider. Response values remain open.
type AssistantProvider string

const (
	AssistantProviderOpenAI     AssistantProvider = "openai"
	AssistantProviderAnthropic  AssistantProvider = "anthropic"
	AssistantProviderOpenRouter AssistantProvider = "openrouter"
)

// AssistantEffort sets how long a model thinks. Response values remain open.
type AssistantEffort string

const (
	AssistantEffortNone   AssistantEffort = "none"
	AssistantEffortLow    AssistantEffort = "low"
	AssistantEffortMedium AssistantEffort = "medium"
	AssistantEffortHigh   AssistantEffort = "high"
	AssistantEffortXHigh  AssistantEffort = "xhigh"
	AssistantEffortMax    AssistantEffort = "max"
)

// AssistantErrorCode names why the assistant refused or failed. A refused request carries it
// in details.assistant_code of the problem. Values remain open.
type AssistantErrorCode string

const (
	AssistantErrorNotConfigured          AssistantErrorCode = "not_configured"
	AssistantErrorModelUnavailable       AssistantErrorCode = "model_unavailable"
	AssistantErrorPricingUnavailable     AssistantErrorCode = "pricing_unavailable"
	AssistantErrorCreditsUnavailable     AssistantErrorCode = "credits_unavailable"
	AssistantErrorCreditsInsufficient    AssistantErrorCode = "credits_insufficient"
	AssistantErrorCreditsPaused          AssistantErrorCode = "credits_paused"
	AssistantErrorCreditsNotPermitted    AssistantErrorCode = "credits_not_permitted"
	AssistantErrorAssistantPaused        AssistantErrorCode = "assistant_paused"
	AssistantErrorTeamDailyLimit         AssistantErrorCode = "team_daily_limit"
	AssistantErrorTeamConcurrencyLimit   AssistantErrorCode = "team_concurrency_limit"
	AssistantErrorPoolExhausted          AssistantErrorCode = "pool_exhausted"
	AssistantErrorLimitExceeded          AssistantErrorCode = "limit_exceeded"
	AssistantErrorBYOKMissing            AssistantErrorCode = "byok_missing"
	AssistantErrorBYOKInvalid            AssistantErrorCode = "byok_invalid"
	AssistantErrorSEOCreditsInsufficient AssistantErrorCode = "seo_credits_insufficient"
	AssistantErrorProviderRateLimited    AssistantErrorCode = "provider_rate_limited"
	AssistantErrorProviderUnavailable    AssistantErrorCode = "provider_unavailable"
	AssistantErrorProjectReadOnly        AssistantErrorCode = "project_read_only"
	AssistantErrorPermissionDenied       AssistantErrorCode = "permission_denied"
	AssistantErrorTimeout                AssistantErrorCode = "timeout"
	AssistantErrorUsageUnknown           AssistantErrorCode = "usage_unknown"
	AssistantErrorConversationBusy       AssistantErrorCode = "conversation_busy"
	AssistantErrorDuplicateRequest       AssistantErrorCode = "duplicate_request"
	AssistantErrorApprovalExpired        AssistantErrorCode = "approval_expired"
	AssistantErrorApprovalConflict       AssistantErrorCode = "approval_conflict"
	AssistantErrorAccountingUnavailable  AssistantErrorCode = "accounting_unavailable"
	AssistantErrorInvalidRequest         AssistantErrorCode = "invalid_request"
	AssistantErrorCancelled              AssistantErrorCode = "cancelled"
	AssistantErrorInternal               AssistantErrorCode = "internal"
	AssistantErrorActivationRequired     AssistantErrorCode = "activation_required"
	AssistantErrorConsentRequired        AssistantErrorCode = "consent_required"
	AssistantErrorFreeQuestionsUsed      AssistantErrorCode = "free_questions_used"
	AssistantErrorFreeBudgetExhausted    AssistantErrorCode = "free_budget_exhausted"
	AssistantErrorFreePaused             AssistantErrorCode = "free_paused"
)

// AssistantError explains a failed run or action.
type AssistantError struct {
	Code    AssistantErrorCode `json:"code"`
	Message string             `json:"message"`
}

// AssistantFundingChoice pairs a payer with a provider.
type AssistantFundingChoice struct {
	Mode     AssistantFundingMode `json:"mode"`
	Provider AssistantProvider    `json:"provider"`
}

// AssistantConsentState tells whether this person must still accept the assistant.
type AssistantConsentState struct {
	Granted  bool `json:"granted"`
	Required bool `json:"required"`
}

// AssistantDefaults is used for a question that names no model.
type AssistantDefaults struct {
	Funding *AssistantFundingChoice `json:"funding"`
	ModelID *string                 `json:"model_id"`
}

// AssistantFreeQuestions counts the free questions of one person.
type AssistantFreeQuestions struct {
	Remaining int `json:"remaining"`
	// ResetsAt is set when the shared monthly budget is used up.
	ResetsAt *time.Time `json:"resets_at"`
	Total    int        `json:"total"`
	Used     int        `json:"used"`
}

// AssistantOwnKey identifies the project's own provider key without its secret.
type AssistantOwnKey struct {
	ID    string `json:"id"`
	Last4 string `json:"last4"`
	// Status is active or invalid. Values remain open.
	Status string `json:"status"`
}

// AssistantCreditUsage reports spending in US cents. LimitCents is nil without a limit.
type AssistantCreditUsage struct {
	HeldCents  *float64 `json:"held_cents,omitempty"`
	LimitCents *float64 `json:"limit_cents"`
	UsedCents  float64  `json:"used_cents"`
}

// AssistantFundingOption is one way to pay for answers. Reason tells why it is not available.
type AssistantFundingOption struct {
	Available  bool                  `json:"available"`
	Credential *AssistantOwnKey      `json:"credential"`
	Mode       AssistantFundingMode  `json:"mode"`
	Provider   AssistantProvider     `json:"provider"`
	Reason     *AssistantErrorCode   `json:"reason"`
	Usage      *AssistantCreditUsage `json:"usage"`
}

// AssistantLimits caps one question.
type AssistantLimits struct {
	MaxSteps         int `json:"max_steps"`
	MaxUserTextChars int `json:"max_user_text_chars"`
}

// AssistantModel is one selectable model.
type AssistantModel struct {
	DefaultEffort   *AssistantEffort  `json:"default_effort"`
	Efforts         []AssistantEffort `json:"efforts"`
	ID              string            `json:"id"`
	Label           string            `json:"label"`
	MaxOutputTokens int               `json:"max_output_tokens"`
	Provider        AssistantProvider `json:"provider"`
	ToolUse         bool              `json:"tool_use"`
}

// AssistantProject is the project the configuration belongs to.
type AssistantProject struct {
	Name     string `json:"name"`
	PublicID string `json:"public_id"`
	ReadOnly bool   `json:"read_only"`
	Role     string `json:"role"`
}

// AssistantStarter is a suggested first question.
type AssistantStarter struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
}

// AssistantConfig describes what this person can ask in this project.
type AssistantConfig struct {
	Consent        AssistantConsentState `json:"consent"`
	CreditsEnabled bool                  `json:"credits_enabled"`
	Defaults       AssistantDefaults     `json:"defaults"`
	// Enabled is false when the assistant must be hidden. Reason tells why.
	Enabled           bool                     `json:"enabled"`
	Free              *AssistantFreeQuestions  `json:"free"`
	Funding           []AssistantFundingOption `json:"funding"`
	FundingPreference []AssistantFundingChoice `json:"funding_preference"`
	Limits            AssistantLimits          `json:"limits"`
	Models            []AssistantModel         `json:"models"`
	Project           AssistantProject         `json:"project"`
	Reason            *AssistantErrorCode      `json:"reason"`
	Starters          []AssistantStarter       `json:"starters"`
}

// AssistantRunStatus is the state of one answer. Values remain open.
type AssistantRunStatus string

const (
	AssistantRunStatusPending   AssistantRunStatus = "pending"
	AssistantRunStatusStreaming AssistantRunStatus = "streaming"
	// AssistantRunStatusAwaitingApproval means that DecideAssistantToolCall must be called
	// before the run continues.
	AssistantRunStatusAwaitingApproval AssistantRunStatus = "awaiting_approval"
	AssistantRunStatusRunningTool      AssistantRunStatus = "running_tool"
	AssistantRunStatusCompleted        AssistantRunStatus = "completed"
	AssistantRunStatusCancelled        AssistantRunStatus = "cancelled"
	AssistantRunStatusFailed           AssistantRunStatus = "failed"
	AssistantRunStatusUnknown          AssistantRunStatus = "unknown"
)

// AssistantRunUsage reports tokens and cost in US cents.
type AssistantRunUsage struct {
	// Certainty is measured, estimated or unknown. Values remain open.
	Certainty    string   `json:"certainty"`
	ChargedCents *float64 `json:"charged_cents"`
	CostCents    *float64 `json:"cost_cents"`
	InputTokens  int      `json:"input_tokens"`
	OutputTokens int      `json:"output_tokens"`
}

// AssistantRunState is a run inside an event, where the number of the event replaces LastSeq.
type AssistantRunState struct {
	Error          *AssistantError      `json:"error"`
	FinishedAt     *time.Time           `json:"finished_at"`
	Funding        AssistantFundingMode `json:"funding"`
	ID             string               `json:"id"`
	ModelID        string               `json:"model_id"`
	Provider       AssistantProvider    `json:"provider"`
	StartedAt      time.Time            `json:"started_at"`
	Status         AssistantRunStatus   `json:"status"`
	Usage          *AssistantRunUsage   `json:"usage"`
	UsageUncertain bool                 `json:"usage_uncertain"`
}

// AssistantRun is one answer of the assistant.
type AssistantRun struct {
	AssistantRunState
	// LastSeq is the number of the last stored event. It is nil for a run answered in the
	// browser, which has no event stream.
	LastSeq *int `json:"last_seq"`
}

// AssistantToolCallStatus is the state of one action. Values remain open.
type AssistantToolCallStatus string

const (
	// AssistantToolCallStatusProposed means that the action waits for a decision.
	AssistantToolCallStatusProposed  AssistantToolCallStatus = "proposed"
	AssistantToolCallStatusApproved  AssistantToolCallStatus = "approved"
	AssistantToolCallStatusRunning   AssistantToolCallStatus = "running"
	AssistantToolCallStatusCompleted AssistantToolCallStatus = "completed"
	AssistantToolCallStatusFailed    AssistantToolCallStatus = "failed"
	AssistantToolCallStatusDenied    AssistantToolCallStatus = "denied"
	AssistantToolCallStatusExpired   AssistantToolCallStatus = "expired"
	AssistantToolCallStatusBlocked   AssistantToolCallStatus = "blocked"
	AssistantToolCallStatusUnknown   AssistantToolCallStatus = "unknown"
)

// AssistantArgumentPreview is one readable argument of an action.
type AssistantArgumentPreview struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// AssistantToolJob is background work started by an action.
type AssistantToolJob struct {
	Href   *string `json:"href"`
	ID     string  `json:"id"`
	Status string  `json:"status"`
}

// AssistantToolLink points to the result of an action.
type AssistantToolLink struct {
	Href  string `json:"href"`
	Label string `json:"label"`
}

// AssistantToolResult is the outcome of a finished action.
type AssistantToolResult struct {
	Job     *AssistantToolJob  `json:"job"`
	Link    *AssistantToolLink `json:"link"`
	Summary string             `json:"summary"`
}

// AssistantToolCall is one action the assistant proposed or ran.
type AssistantToolCall struct {
	ArgsPreview []AssistantArgumentPreview `json:"args_preview"`
	// ArgsHash is present while the call waits for a decision.
	ArgsHash *string `json:"args_hash"`
	// Category is read, paid, mutation, destructive or excluded. Values remain open.
	Category           string                  `json:"category"`
	Error              *AssistantError         `json:"error"`
	EstimatedCostCents *int                    `json:"estimated_cost_cents"`
	ExpiresAt          *time.Time              `json:"expires_at"`
	ID                 string                  `json:"id"`
	MaxCostCents       *int                    `json:"max_cost_cents"`
	Result             *AssistantToolResult    `json:"result"`
	Status             AssistantToolCallStatus `json:"status"`
	Summary            string                  `json:"summary"`
	Target             *string                 `json:"target"`
	Title              string                  `json:"title"`
	ToolFunding        *string                 `json:"tool_funding"`
	ToolName           string                  `json:"tool_name"`
}

// AssistantMessagePartType names the content of a message part. Values remain open.
type AssistantMessagePartType string

const (
	AssistantMessagePartText   AssistantMessagePartType = "text"
	AssistantMessagePartTool   AssistantMessagePartType = "tool"
	AssistantMessagePartNotice AssistantMessagePartType = "notice"
)

// AssistantMessagePart is one piece of a message. Type tells which fields are set. A type
// added to the API after this SDK version keeps only Type.
type AssistantMessagePart struct {
	Type AssistantMessagePartType `json:"type"`
	// Text is set for text.
	Text *string `json:"text,omitempty"`
	// Call is set for tool.
	Call *AssistantToolCall `json:"call,omitempty"`
	// Code and Message are set for notice.
	Code    *AssistantErrorCode `json:"code,omitempty"`
	Message *string             `json:"message,omitempty"`
}

// UnmarshalJSON rejects a known part without its content.
func (p *AssistantMessagePart) UnmarshalJSON(data []byte) error {
	var header struct {
		Type AssistantMessagePartType `json:"type"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return err
	}
	type fields AssistantMessagePart
	part := fields{Type: header.Type}
	isComplete := header.Type != ""
	var err error
	switch header.Type {
	case AssistantMessagePartText:
		err = json.Unmarshal(data, &part)
		isComplete = part.Text != nil
	case AssistantMessagePartTool:
		if err = json.Unmarshal(data, &part); err == nil {
			err = checkRequiredFields(data, reflect.TypeOf(part))
		}
		isComplete = part.Call != nil
	case AssistantMessagePartNotice:
		err = json.Unmarshal(data, &part)
		isComplete = part.Code != nil && part.Message != nil
	}
	if err != nil {
		return err
	}
	if !isComplete {
		return errors.New("assistant message part is incomplete")
	}
	*p = AssistantMessagePart(part)
	return nil
}

// AssistantMessageRole names the author of a message. Values remain open.
type AssistantMessageRole string

const (
	AssistantMessageRoleUser      AssistantMessageRole = "user"
	AssistantMessageRoleAssistant AssistantMessageRole = "assistant"
)

// AssistantMessage is one message of a conversation. Partial marks an unfinished answer.
type AssistantMessage struct {
	CreatedAt time.Time              `json:"created_at"`
	ID        string                 `json:"id"`
	Partial   bool                   `json:"partial"`
	Parts     []AssistantMessagePart `json:"parts"`
	Role      AssistantMessageRole   `json:"role"`
	RunID     *string                `json:"run_id"`
	Seq       int                    `json:"seq"`
}

// AssistantConversationSummary is one entry of the conversation list. Status is the state of
// the latest run, or nil without one.
type AssistantConversationSummary struct {
	ID               string              `json:"id"`
	PendingApprovals int                 `json:"pending_approvals"`
	Status           *AssistantRunStatus `json:"status"`
	Title            string              `json:"title"`
	UpdatedAt        time.Time           `json:"updated_at"`
}

// AssistantConversation holds the messages and runs of one conversation.
type AssistantConversation struct {
	// ActiveRunID is set while an answer is being written. Read that run's events from the
	// start to follow it.
	ActiveRunID     *string            `json:"active_run_id"`
	ID              string             `json:"id"`
	Messages        []AssistantMessage `json:"messages"`
	ProjectPublicID string             `json:"project_public_id"`
	Runs            []AssistantRun     `json:"runs"`
	Title           string             `json:"title"`
}

// SetAssistantFundingInput chooses who pays for answers. Mode accepts credits and byok.
type SetAssistantFundingInput struct {
	Mode     AssistantFundingMode `json:"mode"`
	Provider AssistantProvider    `json:"provider"`
}

// AssistantScreenType names what the person is looking at.
type AssistantScreenType string

const (
	AssistantScreenKeyword   AssistantScreenType = "keyword"
	AssistantScreenSiteAudit AssistantScreenType = "site_audit"
	AssistantScreenAlert     AssistantScreenType = "alert"
	AssistantScreenDomain    AssistantScreenType = "domain"
)

// AssistantScreenContext points the assistant at one object. ID is the public ID of the
// keyword, site audit or triggered alert, or the project ID for a domain.
type AssistantScreenContext struct {
	ID   string              `json:"id"`
	Type AssistantScreenType `json:"type"`
}

// NullableAssistantScreenContext wraps a context or explicit JSON null. Use a nil
// *NullableAssistantScreenContext field to omit it and &NullableAssistantScreenContext{} to
// send null.
type NullableAssistantScreenContext struct {
	Value *AssistantScreenContext
}

func (n NullableAssistantScreenContext) MarshalJSON() ([]byte, error) { return json.Marshal(n.Value) }

// CreateAssistantTurnInput asks one question. Set exactly one of Text and RetryOfRunID. Use
// StringValue or NullString for the nullable text fields. Unset fields are omitted.
type CreateAssistantTurnInput struct {
	// RequestID is a new UUID for each question. Repeating it returns the same run without a
	// new charge.
	RequestID string
	// ConversationID continues a conversation. Nil is sent as null and starts a new one.
	ConversationID *string
	// Text is the question, up to 8000 characters.
	Text NullableString
	// RetryOfRunID answers the question of an earlier run again.
	RetryOfRunID NullableString
	Context      *NullableAssistantScreenContext
	ModelID      NullableString
	// Effort takes an AssistantEffort value, such as StringValue(string(AssistantEffortLow)).
	Effort          NullableString
	MaxOutputTokens *NullableInt
}

// MarshalJSON includes the required fields and only explicitly set optional ones.
func (in CreateAssistantTurnInput) MarshalJSON() ([]byte, error) {
	body := map[string]any{
		"conversation_id": in.ConversationID,
		"request_id":      in.RequestID,
	}
	if in.Text.IsSet() {
		body["text"] = in.Text
	}
	if in.RetryOfRunID.IsSet() {
		body["retry_of_run_id"] = in.RetryOfRunID
	}
	if in.Context != nil {
		body["context"] = in.Context
	}
	if in.ModelID.IsSet() {
		body["model_id"] = in.ModelID
	}
	if in.Effort.IsSet() {
		body["effort"] = in.Effort
	}
	if in.MaxOutputTokens != nil {
		body["max_output_tokens"] = in.MaxOutputTokens
	}
	return json.Marshal(body)
}

// AssistantTurn is the run that answers a question.
type AssistantTurn struct {
	ConversationID string `json:"conversation_id"`
	// Replayed means that the same RequestID already created the run.
	Replayed bool         `json:"replayed"`
	Run      AssistantRun `json:"run"`
}

// AssistantRunStopped holds the run after a stop request.
type AssistantRunStopped struct {
	Run AssistantRun `json:"run"`
}

// AssistantDecision answers a proposed action.
type AssistantDecision string

const (
	AssistantDecisionApprove AssistantDecision = "approve"
	AssistantDecisionDeny    AssistantDecision = "deny"
)

// DecideAssistantToolCallInput approves or denies one proposed action. Copy ArgsHash and
// MaxCostCents from the tool call shown to the person: other values are refused.
type DecideAssistantToolCallInput struct {
	ArgsHash string            `json:"args_hash"`
	Decision AssistantDecision `json:"decision"`
	// MaxCostCents is always sent, also as null.
	MaxCostCents *int `json:"max_cost_cents"`
	// RequestID is a new UUID for each decision. Reuse it to repeat the same one safely.
	RequestID string `json:"request_id"`
}

// AssistantToolDecision holds the decided action and its run, which continues with higher
// event numbers.
type AssistantToolDecision struct {
	Run      AssistantRun      `json:"run"`
	ToolCall AssistantToolCall `json:"tool_call"`
}

var jsonUnmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()

// checkRequiredFields finds a field that is missing or null where the contract requires it,
// because encoding/json would leave a silent zero value. A pointer field may be null and an
// omitempty field may be missing.
func checkRequiredFields(data []byte, target reflect.Type) error {
	isNull := string(data) == "null"
	if target.Kind() == reflect.Pointer {
		if isNull {
			return nil
		}
		target = target.Elem()
	}
	if isNull {
		return errors.New("is null")
	}
	if reflect.PointerTo(target).Implements(jsonUnmarshalerType) {
		return nil
	}
	switch target.Kind() {
	case reflect.Slice:
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		for index, item := range items {
			if err := checkRequiredFields(item, target.Elem()); err != nil {
				return fmt.Errorf("%d: %w", index, err)
			}
		}
	case reflect.Struct:
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return err
		}
		for index := 0; index < target.NumField(); index++ {
			field := target.Field(index)
			name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			value, isPresent := fields[name]
			if !isPresent && options == "omitempty" {
				continue
			}
			if !isPresent {
				return fmt.Errorf("%s is missing", name)
			}
			if err := checkRequiredFields(value, field.Type); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}
