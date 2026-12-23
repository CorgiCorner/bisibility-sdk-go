package bisibility

import (
	"context"
	"net/http"
)

// AISearchDimension groups AI Search rows. Response values remain open.
type AISearchDimension string

const (
	AISearchDimensionDate    AISearchDimension = "date"
	AISearchDimensionPage    AISearchDimension = "page"
	AISearchDimensionCountry AISearchDimension = "country"
	AISearchDimensionDevice  AISearchDimension = "device"
)

// AISearchType selects the Search Console search type. Response values remain open.
type AISearchType string

const (
	AISearchTypeWeb           AISearchType = "web"
	AISearchTypeWebMultimodal AISearchType = "webMultimodal"
	AISearchTypeDiscover      AISearchType = "discover"
)

// AISearchSource reports where the data was read. Values remain open.
type AISearchSource string

const (
	AISearchSourceStored AISearchSource = "stored"
	AISearchSourceLive   AISearchSource = "live"
)

// AISearchPerformanceOptions filters AI Search data. Zero values use the API defaults.
type AISearchPerformanceOptions struct {
	// Dimension defaults to date. Date and page use stored data; country and device make a
	// cached live read.
	Dimension AISearchDimension
	// StartDate and EndDate are inclusive Pacific dates, not before 2026-05-18.
	StartDate string
	EndDate   string
	// PeriodDays is 7, 28 or 90 days ending on the latest finalized day. It defaults to 28
	// when no dates are set.
	PeriodDays int
	// Limit is 1-200 and defaults to 50.
	Limit int
	// Offset continues from Result.NextOffset of the previous page.
	Offset int
	// Property defaults to the project's current Search Console property.
	Property   string
	SearchType AISearchType
}

// AISearchMetrics holds clicks and impressions. CTR is nil without impressions.
type AISearchMetrics struct {
	Clicks      int      `json:"clicks"`
	Impressions int      `json:"impressions"`
	CTR         *float64 `json:"ctr"`
}

// AISearchRow is one date, page URL, country code or device value.
type AISearchRow struct {
	Key string `json:"key"`
	AISearchMetrics
}

// AISearchCoverage describes how much of the window is finalized.
type AISearchCoverage struct {
	DataThrough  *string `json:"data_through"`
	FullyCovered bool    `json:"fully_covered"`
	HistoryFloor string  `json:"history_floor"`
}

// AISearchPagination describes one page of rows. A nil NextOffset ends pagination.
type AISearchPagination struct {
	NextOffset   *int `json:"next_offset"`
	RowCap       int  `json:"row_cap"`
	RowsReturned int  `json:"rows_returned"`
}

// AISearchPerformanceResponse contains finalized AI Search data. Totals cover the whole
// window regardless of paging. They are a subset of the same search type, so do not add
// them to its totals.
type AISearchPerformanceResponse struct {
	Coverage   AISearchCoverage   `json:"coverage"`
	Dimension  AISearchDimension  `json:"dimension"`
	EndDate    string             `json:"end_date"`
	Property   string             `json:"property"`
	Result     AISearchPagination `json:"result"`
	Rows       []AISearchRow      `json:"rows"`
	SearchType AISearchType       `json:"search_type"`
	Source     AISearchSource     `json:"source"`
	StartDate  string             `json:"start_date"`
	Totals     AISearchMetrics    `json:"totals"`
}

// GetAISearchPerformance reads finalized AI Search clicks and impressions from Search Console.
// Pass nil input for the last 28 finalized days grouped by date.
func (c *Client) GetAISearchPerformance(ctx context.Context, projectID string, input *AISearchPerformanceOptions, options ...RequestOption) (*AISearchPerformanceResponse, error) {
	config := newRequestConfig(options...)
	if input != nil {
		addQuery(config.query, "dimension", string(input.Dimension))
		addQuery(config.query, "end_date", input.EndDate)
		addIntQuery(config.query, "limit", input.Limit)
		addIntQuery(config.query, "offset", input.Offset)
		addIntQuery(config.query, "period", input.PeriodDays)
		addQuery(config.query, "property", input.Property)
		addQuery(config.query, "search_type", string(input.SearchType))
		addQuery(config.query, "start_date", input.StartDate)
	}
	return requestJSON[AISearchPerformanceResponse](c, ctx, http.MethodGet, projectResourcePath(projectID, "analytics/ai-search"), config)
}
