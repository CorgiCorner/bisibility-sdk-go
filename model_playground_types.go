package bisibility

type ModelPlaygroundProviderID string

const (
	ModelPlaygroundProviderOpenAI          ModelPlaygroundProviderID = "openai"
	ModelPlaygroundProviderAnthropic       ModelPlaygroundProviderID = "anthropic"
	ModelPlaygroundProviderOpenRouter      ModelPlaygroundProviderID = "openrouter"
	ModelPlaygroundProviderVercelAIGateway ModelPlaygroundProviderID = "vercel_ai_gateway"
)

type ModelPlaygroundSearchMode string

const (
	ModelPlaygroundSearchOff        ModelPlaygroundSearchMode = "off"
	ModelPlaygroundSearchOpenAI     ModelPlaygroundSearchMode = "openai_web_search"
	ModelPlaygroundSearchAnthropic  ModelPlaygroundSearchMode = "anthropic_web_search_20250305"
	ModelPlaygroundSearchOpenRouter ModelPlaygroundSearchMode = "openrouter_web_exa"
	ModelPlaygroundSearchVercel     ModelPlaygroundSearchMode = "gateway_perplexity_search"
)

type ModelPlaygroundCatalogQuery struct {
	ProviderID   ModelPlaygroundProviderID
	ConnectionID string
	WorkspaceID  string
}

type ModelPlaygroundSearchSettings struct {
	Mode        ModelPlaygroundSearchMode `json:"mode"`
	CountryCode string                    `json:"country_code,omitempty"`
	MaxCalls    *int                      `json:"max_calls,omitempty"`
}

type ModelPlaygroundAllowedProvider string

type ModelPlaygroundColumnSettings struct {
	AllowedProviders []ModelPlaygroundAllowedProvider `json:"allowed_providers,omitempty"`
	MaxOutputTokens  int                              `json:"max_output_tokens"`
	Search           ModelPlaygroundSearchSettings    `json:"search"`
	Temperature      *float64                         `json:"temperature,omitempty"`
	WorkspaceID      string                           `json:"workspace_id,omitempty"`
}

type ModelPlaygroundPayment struct {
	FundingSource string `json:"funding_source"`
	OptionID      string `json:"option_id"`
}

// ModelPlaygroundColumn is a model configuration. Drafts use raw_model, a
// project-owned connection ID and byok funding. Retained reads may include
// platform funding and platform connection references.
type ModelPlaygroundColumn struct {
	ColumnID     string                        `json:"column_id"`
	ConnectionID string                        `json:"connection_id"`
	ModelID      string                        `json:"model_id"`
	Payment      ModelPlaygroundPayment        `json:"payment"`
	ProviderID   ModelPlaygroundProviderID     `json:"provider_id"`
	Settings     ModelPlaygroundColumnSettings `json:"settings"`
	SourceKind   string                        `json:"source_kind"`
}

type ModelPlaygroundColumnInput = ModelPlaygroundColumn

// ModelPlaygroundPreviewInput is the version 1 draft for estimate and preview.
type ModelPlaygroundPreviewInput struct {
	Version          int                          `json:"version"`
	Prompt           string                       `json:"prompt"`
	ResponseLanguage string                       `json:"response_language"`
	Columns          []ModelPlaygroundColumnInput `json:"columns"`
}

type ModelPlaygroundConfirmation struct {
	Nonce       string   `json:"nonce"`
	ContentHash string   `json:"content_hash"`
	AttemptIDs  []string `json:"attempt_ids"`
}

const ModelPlaygroundEstimateConsent = "non_guaranteed_estimate_v1"

// ModelPlaygroundCreateInput accepts the binding quote and explicit cost consent.
type ModelPlaygroundCreateInput struct {
	Version        int                          `json:"version"`
	QuoteID        string                       `json:"quote_id"`
	Consent        string                       `json:"consent"`
	ConfirmUnknown *ModelPlaygroundConfirmation `json:"confirm_unknown,omitempty"`
}

type ModelPlaygroundCapabilityEvidence struct {
	DocumentationURL string  `json:"documentation_url"`
	FixtureRevision  *string `json:"fixture_revision"`
	ReviewedAt       string  `json:"reviewed_at"`
}

type ModelPlaygroundCatalogSearch struct {
	CountryHint bool                              `json:"country_hint"`
	Evidence    ModelPlaygroundCapabilityEvidence `json:"evidence"`
	MaxCalls    *int                              `json:"max_calls"`
	Mode        ModelPlaygroundSearchMode         `json:"mode"`
}

type ModelPlaygroundCatalogModel struct {
	Availability      string                            `json:"availability"`
	CapabilityVersion string                            `json:"capability_version"`
	MaxOutputTokens   int                               `json:"max_output_tokens"`
	ModelID           string                            `json:"model_id"`
	Protocol          string                            `json:"protocol"`
	ProviderID        ModelPlaygroundProviderID         `json:"provider_id"`
	Search            []ModelPlaygroundCatalogSearch    `json:"search"`
	SourceKind        string                            `json:"source_kind"`
	Temperature       bool                              `json:"temperature"`
	Text              ModelPlaygroundCapabilityEvidence `json:"text"`
}

type ModelPlaygroundCatalogRecognition struct {
	Recognition    string `json:"recognition"`
	SkippedEntries int    `json:"skipped_entries"`
	Traversal      string `json:"traversal"`
}

type ModelPlaygroundCatalog struct {
	Version           int                                `json:"version"`
	CapabilityVersion string                             `json:"capability_version"`
	ExpiresAt         string                             `json:"expires_at"`
	FetchedAt         string                             `json:"fetched_at"`
	Models            []ModelPlaygroundCatalogModel      `json:"models"`
	ProviderID        ModelPlaygroundProviderID          `json:"provider_id"`
	Recognition       *ModelPlaygroundCatalogRecognition `json:"recognition,omitempty"`
	WorkspaceID       *string                            `json:"workspace_id,omitempty"`
}

// ModelPlaygroundMoney preserves decimal amounts and unknown values.
type ModelPlaygroundMoney struct {
	Amount          *string `json:"amount"`
	Basis           string  `json:"basis"`
	Certainty       string  `json:"certainty"`
	Currency        string  `json:"currency"`
	RateCardVersion *string `json:"rate_card_version"`
}

type ModelPlaygroundForecast struct {
	ColumnID string               `json:"column_id"`
	Complete bool                 `json:"complete"`
	Money    ModelPlaygroundMoney `json:"money"`
}

type ModelPlaygroundEstimate struct {
	Version         int                       `json:"version"`
	EstimatedAt     string                    `json:"estimated_at"`
	BudgetAvailable bool                      `json:"budget_available"`
	Forecasts       []ModelPlaygroundForecast `json:"forecasts"`
}

type ModelPlaygroundPreview struct {
	Version   int                       `json:"version"`
	QuoteID   string                    `json:"quote_id"`
	ExpiresAt string                    `json:"expires_at"`
	Forecasts []ModelPlaygroundForecast `json:"forecasts"`
}

type ModelPlaygroundAdmissionKind string

const (
	ModelPlaygroundAdmitted             ModelPlaygroundAdmissionKind = "admitted"
	ModelPlaygroundConfirmationRequired ModelPlaygroundAdmissionKind = "confirmation_required"
	ModelPlaygroundNotDispatched        ModelPlaygroundAdmissionKind = "not_dispatched"
)

type ModelPlaygroundAdmissionReason string

type ModelPlaygroundAttempt struct {
	ID       string `json:"id"`
	ColumnID string `json:"column_id"`
	State    string `json:"state"`
}

type ModelPlaygroundAdmissionRefusal struct {
	Reason           ModelPlaygroundAdmissionReason `json:"reason"`
	QuoteInvalidated bool                           `json:"quote_invalidated"`
}

// ModelPlaygroundAdmission is a tagged result. Kind identifies the populated
// fields. A confirmation or refusal is returned as a successful HTTP response.
type ModelPlaygroundAdmission struct {
	Kind                      ModelPlaygroundAdmissionKind     `json:"kind"`
	QuoteID                   string                           `json:"quote_id,omitempty"`
	RunID                     string                           `json:"run_id,omitempty"`
	ColumnAttempts            map[string]string                `json:"column_attempts,omitempty"`
	Attempts                  []ModelPlaygroundAttempt         `json:"attempts,omitempty"`
	Replayed                  *bool                            `json:"replayed,omitempty"`
	EarlierAttemptUnconfirmed *bool                            `json:"earlier_attempt_unconfirmed,omitempty"`
	ReplacementRefusal        *ModelPlaygroundAdmissionRefusal `json:"replacement_refusal,omitempty"`
	Nonce                     string                           `json:"nonce,omitempty"`
	ContentHash               string                           `json:"content_hash,omitempty"`
	AttemptIDs                []string                         `json:"attempt_ids,omitempty"`
	Reason                    ModelPlaygroundAdmissionReason   `json:"reason,omitempty"`
	QuoteInvalidated          *bool                            `json:"quote_invalidated,omitempty"`
}

type ModelPlaygroundSource struct {
	SourceID string  `json:"source_id"`
	Title    *string `json:"title"`
	URL      string  `json:"url"`
}

type ModelPlaygroundCitation struct {
	ModelPlaygroundSource
	OccurrenceID string `json:"occurrence_id"`
	Start        *int   `json:"start"`
	End          *int   `json:"end"`
}

type ModelPlaygroundSourceTotals struct {
	Omitted *int `json:"omitted"`
	Total   *int `json:"total"`
}

type ModelPlaygroundConsultedSources struct {
	ModelPlaygroundSourceTotals
	Sources   []ModelPlaygroundSource `json:"sources"`
	Truncated bool                    `json:"truncated"`
}

type ModelPlaygroundCostScope struct {
	Kind     string   `json:"kind"`
	Includes []string `json:"includes"`
	Excludes []string `json:"excludes"`
	Unknown  []string `json:"unknown"`
}

type ModelPlaygroundReportedCost struct {
	Money ModelPlaygroundMoney     `json:"money"`
	Scope ModelPlaygroundCostScope `json:"scope"`
}

type ModelPlaygroundUpstreamInference struct {
	Input  *ModelPlaygroundMoney `json:"input"`
	Output *ModelPlaygroundMoney `json:"output"`
	Total  *ModelPlaygroundMoney `json:"total"`
}

type ModelPlaygroundCostEvidence struct {
	LocalEstimate                  *ModelPlaygroundMoney             `json:"local_estimate"`
	ProviderReported               *ModelPlaygroundReportedCost      `json:"provider_reported"`
	UpstreamInference              *ModelPlaygroundUpstreamInference `json:"upstream_inference"`
	UpstreamInferenceDiscardReason *string                           `json:"upstream_inference_discard_reason,omitempty"`
}

type ModelPlaygroundCurrency struct {
	Code string `json:"code"`
	Kind string `json:"kind"`
}

type ModelPlaygroundReceiptAmount struct {
	Certainty string                  `json:"certainty"`
	Unit      ModelPlaygroundCurrency `json:"unit"`
	Value     *string                 `json:"value"`
}

type ModelPlaygroundReceiptOption struct {
	ConnectionID  string                    `json:"connection_id"`
	FundingSource string                    `json:"funding_source"`
	ID            string                    `json:"id"`
	PayableUnit   ModelPlaygroundCurrency   `json:"payable_unit"`
	ProviderID    ModelPlaygroundProviderID `json:"provider_id"`
	ProviderLabel string                    `json:"provider_label"`
}

type ModelPlaygroundReceipt struct {
	ActionID     string                       `json:"action_id"`
	Charge       ModelPlaygroundReceiptAmount `json:"charge"`
	CostEvidence *string                      `json:"cost_evidence,omitempty"`
	Option       ModelPlaygroundReceiptOption `json:"option"`
	ProviderCost ModelPlaygroundReceiptAmount `json:"provider_cost"`
	QuoteID      *string                      `json:"quote_id"`
	State        string                       `json:"state"`
}

type ModelPlaygroundCacheWrite struct {
	Tokens     *int `json:"tokens"`
	TTLSeconds int  `json:"ttl_seconds"`
}

type ModelPlaygroundUsage struct {
	CacheReadInputTokens  *int                        `json:"cache_read_input_tokens"`
	CacheWriteInputTokens *int                        `json:"cache_write_input_tokens"`
	CacheWrites           []ModelPlaygroundCacheWrite `json:"cache_writes"`
	Completeness          string                      `json:"completeness"`
	InputCacheAccounting  string                      `json:"input_cache_accounting"`
	InputTokens           *int                        `json:"input_tokens"`
	OutputTokens          *int                        `json:"output_tokens"`
	ReasoningTokens       *int                        `json:"reasoning_tokens"`
	SearchCalls           *int                        `json:"search_calls"`
	SearchContentTokens   *int                        `json:"search_content_tokens"`
}

type ModelPlaygroundRoutingAttempt struct {
	CredentialSource string `json:"credential_source"`
	Outcome          string `json:"outcome"`
}

type ModelPlaygroundRoutingAttemptCredentials struct {
	Version      int                             `json:"version"`
	Completeness string                          `json:"completeness"`
	Attempts     []ModelPlaygroundRoutingAttempt `json:"attempts"`
}

type ModelPlaygroundTruncation struct {
	Application bool  `json:"application"`
	Citations   bool  `json:"citations"`
	Metadata    *bool `json:"metadata,omitempty"`
	Provider    bool  `json:"provider"`
}

type ModelPlaygroundRunResult struct {
	Version                   int                                       `json:"version"`
	ActualModelID             *string                                   `json:"actual_model_id"`
	ActualProviderID          *string                                   `json:"actual_provider_id"`
	Answer                    *string                                   `json:"answer"`
	CitationTotals            *ModelPlaygroundSourceTotals              `json:"citation_totals,omitempty"`
	Citations                 []ModelPlaygroundCitation                 `json:"citations"`
	Column                    ModelPlaygroundColumn                     `json:"column"`
	ConsultedSources          *ModelPlaygroundConsultedSources          `json:"consulted_sources,omitempty"`
	CostEvidence              *ModelPlaygroundCostEvidence              `json:"cost_evidence,omitempty"`
	DurationMS                int                                       `json:"duration_ms"`
	Failure                   *string                                   `json:"failure"`
	FinishedAt                string                                    `json:"finished_at"`
	PaymentReceipt            *ModelPlaygroundReceipt                   `json:"payment_receipt"`
	ProviderCost              ModelPlaygroundMoney                      `json:"provider_cost"`
	ProviderRequestID         *string                                   `json:"provider_request_id"`
	RawEvidenceID             *string                                   `json:"raw_evidence_id"`
	ResolvedWorkspaceID       *string                                   `json:"resolved_workspace_id,omitempty"`
	RoutingAttemptCredentials *ModelPlaygroundRoutingAttemptCredentials `json:"routing_attempt_credentials,omitempty"`
	RoutingViolation          *string                                   `json:"routing_violation,omitempty"`
	StartedAt                 string                                    `json:"started_at"`
	State                     string                                    `json:"state"`
	Truncation                ModelPlaygroundTruncation                 `json:"truncation"`
	Usage                     ModelPlaygroundUsage                      `json:"usage"`
}

type ModelPlaygroundRunColumn struct {
	AttemptID    *string                   `json:"attempt_id"`
	AttemptState *string                   `json:"attempt_state"`
	Column       ModelPlaygroundColumn     `json:"column"`
	Result       *ModelPlaygroundRunResult `json:"result"`
	ResultIssue  *string                   `json:"result_issue"`
	State        string                    `json:"state"`
}

// ModelPlaygroundRun contains the project's retained run results and evidence.
type ModelPlaygroundRun struct {
	Version          int                        `json:"version"`
	RunID            string                     `json:"run_id"`
	ProjectID        string                     `json:"project_id"`
	ReportID         *string                    `json:"report_id"`
	Prompt           string                     `json:"prompt"`
	ResponseLanguage string                     `json:"response_language"`
	Columns          []ModelPlaygroundRunColumn `json:"columns"`
}
