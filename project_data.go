package bisibility

import (
	"context"
	"net/http"
	"time"
)

// DataSourceID names one stored source of a project. Response values remain open.
type DataSourceID string

const (
	DataSourceRankings      DataSourceID = "rankings"
	DataSourceSearchConsole DataSourceID = "search_console"
	DataSourceAnalytics     DataSourceID = "analytics"
	DataSourcePageIndexing  DataSourceID = "page_indexing"
	DataSourceSiteAudit     DataSourceID = "site_audit"
	DataSourceAIVisibility  DataSourceID = "ai_visibility"
)

// DataSourceRefresh tells what a new value costs. Values remain open.
type DataSourceRefresh string

const (
	// DataSourceRefreshFree means that RefreshProjectData updates the source at no cost.
	DataSourceRefreshFree DataSourceRefresh = "free"
	// DataSourceRefreshPaid means that a new value needs a charged request, such as a rank check.
	DataSourceRefreshPaid DataSourceRefresh = "paid"
	// DataSourceRefreshNone means that the source updates on its own schedule or from its own
	// operation.
	DataSourceRefreshNone DataSourceRefresh = "none"
)

// DataSourceState describes the stored data of a source. Values remain open.
type DataSourceState string

const (
	DataSourceStateOK            DataSourceState = "ok"
	DataSourceStateStale         DataSourceState = "stale"
	DataSourceStateNever         DataSourceState = "never"
	DataSourceStateNotConnected  DataSourceState = "not_connected"
	DataSourceStateNeedsReauth   DataSourceState = "needs_reauth"
	DataSourceStateBlockedByPlan DataSourceState = "blocked_by_plan"
	DataSourceStateFailed        DataSourceState = "failed"
)

// DataSource reports how fresh one stored source is.
type DataSource struct {
	ID            DataSourceID `json:"id"`
	LastSuccessAt *time.Time   `json:"last_success_at"`
	// NextAt is nil when nothing is scheduled or the source cannot run.
	NextAt *time.Time `json:"next_at"`
	// Reason is the machine-readable cause of a failed or paused source.
	Reason  *string           `json:"reason"`
	Refresh DataSourceRefresh `json:"refresh"`
	// Refreshing means that an update is queued or running now.
	Refreshing bool            `json:"refreshing"`
	State      DataSourceState `json:"state"`
}

// ProjectDataSources lists the stored sources of one project.
type ProjectDataSources struct {
	ProjectID string       `json:"project_id"`
	Sources   []DataSource `json:"sources"`
}

// RefreshProjectDataInput selects what to update.
type RefreshProjectDataInput struct {
	// Sources accepts DataSourceSearchConsole and DataSourceAnalytics. Empty updates every
	// free source.
	Sources []DataSourceID `json:"sources,omitempty"`
}

// RefreshStatus is the outcome of a refresh request for one source. Values remain open.
type RefreshStatus string

const (
	// RefreshStatusQueued includes an update that another request started.
	RefreshStatusQueued RefreshStatus = "queued"
	// RefreshStatusFresh means that the newest available data is already stored.
	RefreshStatusFresh   RefreshStatus = "fresh"
	RefreshStatusSkipped RefreshStatus = "skipped"
)

// RefreshedSource reports what a refresh request did with one source.
type RefreshedSource struct {
	ID            DataSourceID `json:"id"`
	NextAllowedAt *time.Time   `json:"next_allowed_at"`
	// Reason tells why the source was skipped, such as cooldown or not_connected.
	Reason *string       `json:"reason"`
	Status RefreshStatus `json:"status"`
}

// ProjectRefresh reports the outcome for every requested source.
type ProjectRefresh struct {
	ProjectID string            `json:"project_id"`
	Sources   []RefreshedSource `json:"sources"`
}

// ProjectSummaryRankings counts keywords by their latest completed check.
type ProjectSummaryRankings struct {
	AveragePosition *float64 `json:"average_position"`
	DeclinedCount   int      `json:"declined_count"`
	// ImprovedCount is the number of keywords whose latest completed check is better than
	// the one before it.
	ImprovedCount int        `json:"improved_count"`
	KeywordCount  int        `json:"keyword_count"`
	LastCheckAt   *time.Time `json:"last_check_at"`
	RankedCount   int        `json:"ranked_count"`
	Top3Count     int        `json:"top_3_count"`
	Top10Count    int        `json:"top_10_count"`
}

// ProjectSummarySearch holds Google Search totals of the last 28 days. Deltas compare them
// with the 28 days before.
type ProjectSummarySearch struct {
	AveragePosition  *float64 `json:"average_position"`
	Clicks           *int     `json:"clicks"`
	ClicksDelta      *int     `json:"clicks_delta"`
	ClicksSeries     []int    `json:"clicks_series"`
	Impressions      *int     `json:"impressions"`
	ImpressionsDelta *int     `json:"impressions_delta"`
}

// ProjectSummarySiteAudit holds the totals of the latest site audit.
type ProjectSummarySiteAudit struct {
	Errors      int  `json:"errors"`
	HealthScore int  `json:"health_score"`
	Pages       int  `json:"pages"`
	Partial     bool `json:"partial"`
	Warnings    int  `json:"warnings"`
}

// ProjectSummaryMetrics groups the stored metrics of one project. SiteAudit is nil without
// an audit.
type ProjectSummaryMetrics struct {
	DomainRating *int                     `json:"domain_rating"`
	Rankings     ProjectSummaryRankings   `json:"rankings"`
	Search       ProjectSummarySearch     `json:"search"`
	SiteAudit    *ProjectSummarySiteAudit `json:"site_audit"`
}

// ProjectSummary is one project with its stored metrics, unread alerts and data freshness.
type ProjectSummary struct {
	CreatedAt      time.Time             `json:"created_at"`
	DataSources    []DataSource          `json:"data_sources"`
	Domain         *string               `json:"domain"`
	DomainVerified bool                  `json:"domain_verified"`
	ID             string                `json:"id"`
	IsDefault      bool                  `json:"is_default"`
	IsSample       bool                  `json:"is_sample"`
	Metrics        ProjectSummaryMetrics `json:"metrics"`
	Name           string                `json:"name"`
	// Role is the caller's role in the project, such as owner or viewer.
	Role             string `json:"role"`
	UnreadAlertCount int    `json:"unread_alert_count"`
}

// GetProjectDataSources reports when each stored source last updated, when it updates next
// and what blocks it.
func (c *Client) GetProjectDataSources(ctx context.Context, projectID string, options ...RequestOption) (*ProjectDataSources, error) {
	return requestJSON[ProjectDataSources](c, ctx, http.MethodGet, projectResourcePath(projectID, "data-sources"), newRequestConfig(options...))
}

// RefreshProjectData queues an update of the project's free sources and returns at once. It
// never runs a rank check or another charged request. Pass nil to update every free source.
func (c *Client) RefreshProjectData(ctx context.Context, projectID string, input *RefreshProjectDataInput, options ...RequestOption) (*ProjectRefresh, error) {
	config := newRequestConfig(options...)
	if input != nil && len(input.Sources) > 0 {
		config.body = input
	}
	return requestJSON[ProjectRefresh](c, ctx, http.MethodPost, projectResourcePath(projectID, "refresh"), config)
}

// ListProjectSummaries lists stored metrics, unread alerts and data freshness of every
// project the account belongs to, at most 50 per page. It needs a personal access token or
// an app access token: a project API key gets a 404.
func (c *Client) ListProjectSummaries(ctx context.Context, pagination *PaginationOptions, options ...RequestOption) (*ListResponse[ProjectSummary], error) {
	config := newRequestConfig(options...)
	addPagination(config.query, pagination)
	return requestJSON[ListResponse[ProjectSummary]](c, ctx, http.MethodGet, "/me/project-summaries", config)
}

// IterateProjectSummaries returns a pager over the summaries of every project.
func (c *Client) IterateProjectSummaries(ctx context.Context, pagination *PaginationOptions, options ...RequestOption) *Pager[ProjectSummary] {
	return simpleProjectPager(ctx, pagination, func(ctx context.Context, page *PaginationOptions) (*ListResponse[ProjectSummary], error) {
		return c.ListProjectSummaries(ctx, page, options...)
	})
}
