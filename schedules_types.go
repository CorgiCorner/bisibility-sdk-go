package bisibility

import "encoding/json"

// ScheduleKind identifies the work performed by a project schedule.
type ScheduleKind string

const (
	ScheduleKindRank                ScheduleKind = "rank"
	ScheduleKindLocalMonitor        ScheduleKind = "local_monitor"
	ScheduleKindAI                  ScheduleKind = "ai"
	ScheduleKindDomainRating        ScheduleKind = "domain_rating"
	ScheduleKindSearchConsoleImport ScheduleKind = "search_console_import"
	ScheduleKindPageIndexing        ScheduleKind = "page_indexing"
	ScheduleKindSitemapFetch        ScheduleKind = "sitemap_fetch"
)

// ScheduleState identifies the lifecycle state of a project schedule.
type ScheduleState string

const (
	ScheduleStateActive   ScheduleState = "active"
	ScheduleStatePaused   ScheduleState = "paused"
	ScheduleStateArchived ScheduleState = "archived"
)

// ListSchedulesOptions filters and paginates project schedules.
// An empty State lists current (active and paused) schedules.
type ListSchedulesOptions struct {
	Kind   ScheduleKind
	State  ScheduleState
	Cursor string
	Limit  int
}

type ScheduleCadence struct {
	Frequency      RankCheckFrequency `json:"frequency"`
	CronExpression *string            `json:"cron_expression"`
	TimeOfDay      *string            `json:"time_of_day"`
	Timezone       string             `json:"timezone"`
	JitterMinutes  *int               `json:"jitter_minutes"`
}

type ScheduleTarget struct {
	Type   string   `json:"type"`
	IDs    []string `json:"ids,omitempty"`
	Domain *string  `json:"domain,omitempty"`
}

type ScheduleTargetSummary struct {
	Keywords *int `json:"keywords,omitempty"`
	Prompts  *int `json:"prompts,omitempty"`
	Monitors *int `json:"monitors,omitempty"`
	Targets  *int `json:"targets,omitempty"`
}

// Schedule is a unified project schedule. Kind, State and other server values
// may grow over time.
type Schedule struct {
	ID                       string                `json:"id"`
	Kind                     ScheduleKind          `json:"kind"`
	Group                    string                `json:"group"`
	Actions                  []string              `json:"actions"`
	Name                     string                `json:"name"`
	State                    ScheduleState         `json:"state"`
	StateReason              *string               `json:"state_reason"`
	LastRunAt                *string               `json:"last_run_at"`
	LastRunStatus            *string               `json:"last_run_status"`
	Cadence                  ScheduleCadence       `json:"cadence"`
	Target                   ScheduleTarget        `json:"target"`
	Settings                 JSONValue             `json:"settings"`
	Limits                   JSONValue             `json:"limits"`
	NextRunAt                *string               `json:"next_run_at"`
	MonthlyCostEstimateCents *float64              `json:"monthly_cost_estimate_cents"`
	TargetSummary            ScheduleTargetSummary `json:"target_summary"`
}

type SchedulePage = ListResponse[Schedule]

// ScheduleReviewSubmission binds a write to the revision and window returned
// by PreviewSchedule.
type ScheduleReviewSubmission struct {
	PreviewToken     string `json:"preview_token"`
	ExpectedRevision string `json:"expected_revision"`
	WindowStart      string `json:"window_start"`
}

type SchedulePreviewCapacity struct {
	Exceeded   bool      `json:"exceeded"`
	Dimensions JSONValue `json:"dimensions"`
}

type ScheduleChangePreview struct {
	CostBeforeCents  *float64                 `json:"cost_before_cents"`
	CostAfterCents   *float64                 `json:"cost_after_cents"`
	RequiresReview   bool                     `json:"requires_review"`
	ReviewReasons    []string                 `json:"review_reasons"`
	Capacity         *SchedulePreviewCapacity `json:"capacity"`
	ExpectedRevision string                   `json:"expected_revision"`
	PreviewToken     *string                  `json:"preview_token"`
	WindowStart      string                   `json:"window_start"`
}

// RankScheduleCadenceInput requires Frequency when creating a rank schedule.
type RankScheduleCadenceInput struct {
	Frequency      RankCheckFrequency `json:"frequency"`
	CronExpression *NullableString    `json:"cron_expression,omitempty"`
	TimeOfDay      *NullableString    `json:"time_of_day,omitempty"`
	Timezone       *NullableString    `json:"timezone,omitempty"`
	JitterMinutes  *int               `json:"jitter_minutes,omitempty"`
}

// RankScheduleCadencePatch sends only supplied changes. Assign a pointer to
// NullString() to explicitly clear a nullable field.
type RankScheduleCadencePatch struct {
	Frequency      RankCheckFrequency `json:"frequency,omitempty"`
	CronExpression *NullableString    `json:"cron_expression,omitempty"`
	TimeOfDay      *NullableString    `json:"time_of_day,omitempty"`
	Timezone       *NullableString    `json:"timezone,omitempty"`
	JitterMinutes  *int               `json:"jitter_minutes,omitempty"`
}

// NullableInt wraps an integer or explicit JSON null. Use a nil *NullableInt
// field to omit it and &NullableInt{} to send null.
type NullableInt struct {
	Value *int
}

func (n NullableInt) MarshalJSON() ([]byte, error) { return json.Marshal(n.Value) }

type RankScheduleSettingsPatch struct {
	ProviderPolicy *NullableString `json:"provider_policy,omitempty"`
	SerpDepth      *NullableInt    `json:"serp_depth,omitempty"`
}

// CreateScheduleInput accepts CreateRankSchedule or CreateAISchedule.
type CreateScheduleInput interface{ createScheduleInput() }

type CreateRankSchedule struct {
	Name     string                     `json:"name"`
	Cadence  RankScheduleCadenceInput   `json:"cadence"`
	Settings *RankScheduleSettingsPatch `json:"settings,omitempty"`
	Review   *ScheduleReviewSubmission  `json:"review,omitempty"`
}

func (CreateRankSchedule) createScheduleInput() {}

func (in CreateRankSchedule) MarshalJSON() ([]byte, error) {
	type wire CreateRankSchedule
	return json.Marshal(struct {
		Kind ScheduleKind `json:"kind"`
		wire
	}{ScheduleKindRank, wire(in)})
}

type CreateAISchedule struct {
	Name          string                    `json:"name"`
	Cron          string                    `json:"cron"`
	Timezone      string                    `json:"timezone"`
	Enabled       *bool                     `json:"enabled,omitempty"`
	Configuration JSONValue                 `json:"configuration"`
	Consent       *bool                     `json:"consent,omitempty"`
	NextRunAt     *NullableString           `json:"next_run_at,omitempty"`
	Review        *ScheduleReviewSubmission `json:"review,omitempty"`
}

func (CreateAISchedule) createScheduleInput() {}

func (in CreateAISchedule) MarshalJSON() ([]byte, error) {
	type wire CreateAISchedule
	return json.Marshal(struct {
		Kind ScheduleKind `json:"kind"`
		wire
	}{ScheduleKindAI, wire(in)})
}

// UpdateScheduleInput accepts a state change, rank patch, rank membership
// change, or AI patch.
type UpdateScheduleInput interface{ updateScheduleInput() }

type ChangeScheduleState struct {
	State  ScheduleState             `json:"state"`
	Review *ScheduleReviewSubmission `json:"review,omitempty"`
}

func (ChangeScheduleState) updateScheduleInput() {}

type UpdateRankSchedule struct {
	Name     *string                    `json:"name,omitempty"`
	Cadence  *RankScheduleCadencePatch  `json:"cadence,omitempty"`
	Settings *RankScheduleSettingsPatch `json:"settings,omitempty"`
	State    ScheduleState              `json:"state,omitempty"`
	Review   *ScheduleReviewSubmission  `json:"review,omitempty"`
}

func (UpdateRankSchedule) updateScheduleInput() {}

func (in UpdateRankSchedule) MarshalJSON() ([]byte, error) {
	type wire UpdateRankSchedule
	return json.Marshal(struct {
		Kind ScheduleKind `json:"kind"`
		wire
	}{ScheduleKindRank, wire(in)})
}

type RankScheduleTargetInput struct {
	KeywordIDs []string `json:"keyword_ids"`
}

// UpdateRankScheduleTarget changes membership separately from other schedule properties.
type UpdateRankScheduleTarget struct {
	Target RankScheduleTargetInput   `json:"target"`
	Review *ScheduleReviewSubmission `json:"review,omitempty"`
}

func (UpdateRankScheduleTarget) updateScheduleInput() {}

func (in UpdateRankScheduleTarget) MarshalJSON() ([]byte, error) {
	type wire UpdateRankScheduleTarget
	return json.Marshal(struct {
		Kind ScheduleKind `json:"kind"`
		wire
	}{ScheduleKindRank, wire(in)})
}

type UpdateAISchedule struct {
	Name          *string                   `json:"name,omitempty"`
	Cron          *string                   `json:"cron,omitempty"`
	Timezone      *string                   `json:"timezone,omitempty"`
	Enabled       *bool                     `json:"enabled,omitempty"`
	Configuration *JSONValue                `json:"configuration,omitempty"`
	Consent       *bool                     `json:"consent,omitempty"`
	NextRunAt     *NullableString           `json:"next_run_at,omitempty"`
	State         ScheduleState             `json:"state,omitempty"`
	Review        *ScheduleReviewSubmission `json:"review,omitempty"`
}

func (UpdateAISchedule) updateScheduleInput() {}

func (in UpdateAISchedule) MarshalJSON() ([]byte, error) {
	type wire UpdateAISchedule
	return json.Marshal(struct {
		Kind ScheduleKind `json:"kind"`
		wire
	}{ScheduleKindAI, wire(in)})
}

// PreviewScheduleInput accepts a create, update, keyword assignment or keyword creation draft.
type PreviewScheduleInput interface{ previewScheduleInput() }

type PreviewCreateSchedule struct {
	Schedule CreateScheduleInput `json:"schedule"`
}

func (PreviewCreateSchedule) previewScheduleInput() {}

func (in PreviewCreateSchedule) MarshalJSON() ([]byte, error) {
	type wire PreviewCreateSchedule
	return json.Marshal(struct {
		Operation string `json:"operation"`
		wire
	}{"create", wire(in)})
}

type PreviewUpdateSchedule struct {
	ScheduleID string              `json:"schedule_id"`
	Schedule   UpdateScheduleInput `json:"schedule"`
}

func (PreviewUpdateSchedule) previewScheduleInput() {}

func (in PreviewUpdateSchedule) MarshalJSON() ([]byte, error) {
	type wire PreviewUpdateSchedule
	return json.Marshal(struct {
		Operation string `json:"operation"`
		wire
	}{"update", wire(in)})
}

// PreviewSetKeywordSchedule previews membership. A nil ScheduleID selects Manual.
type PreviewSetKeywordSchedule struct {
	KeywordIDs []string `json:"keyword_ids"`
	ScheduleID *string  `json:"schedule_id"`
}

func (PreviewSetKeywordSchedule) previewScheduleInput() {}

func (in PreviewSetKeywordSchedule) MarshalJSON() ([]byte, error) {
	type wire PreviewSetKeywordSchedule
	return json.Marshal(struct {
		Operation KeywordBulkOperation `json:"operation"`
		wire
	}{KeywordBulkOperationSetSchedule, wire(in)})
}

// PreviewSetKeywordFrequency previews the legacy cadence operation.
//
// Deprecated: Use PreviewSetKeywordSchedule to preview membership.
type PreviewSetKeywordFrequency struct {
	KeywordIDs []string           `json:"keyword_ids"`
	Frequency  RankCheckFrequency `json:"frequency,omitempty"`
	Schedule   *JSONValue         `json:"schedule,omitempty"`
}

func (PreviewSetKeywordFrequency) previewScheduleInput() {}

func (in PreviewSetKeywordFrequency) MarshalJSON() ([]byte, error) {
	type wire PreviewSetKeywordFrequency
	return json.Marshal(struct {
		Operation KeywordBulkOperation `json:"operation"`
		wire
	}{KeywordBulkOperationSetFrequency, wire(in)})
}

type PreviewCreateKeywords struct {
	Keywords CreateKeywordsInput `json:"keywords"`
}

func (PreviewCreateKeywords) previewScheduleInput() {}

func (in PreviewCreateKeywords) MarshalJSON() ([]byte, error) {
	type wire PreviewCreateKeywords
	return json.Marshal(struct {
		Operation string `json:"operation"`
		wire
	}{"create_keywords", wire(in)})
}

// SetKeywordScheduleInput moves keywords to a rank schedule. A nil ScheduleID selects Manual.
type SetKeywordScheduleInput struct {
	KeywordIDs []string
	ScheduleID *string
	Review     *ScheduleReviewSubmission
}
