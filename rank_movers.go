package bisibility

import (
	"context"
	"net/http"
	"time"
)

// RankMovement describes how a keyword moved. Values remain open.
type RankMovement string

const (
	RankMovementUp   RankMovement = "up"
	RankMovementDown RankMovement = "down"
	// RankMovementEntered means that the site ranks now and was absent before.
	RankMovementEntered RankMovement = "entered"
	// RankMovementLeft means that the site ranked before and is absent now.
	RankMovementLeft RankMovement = "left"
)

// ListRankMoversOptions filters rank moves. Zero values use the API defaults.
type ListRankMoversOptions struct {
	// PeriodDays is 7, 28 or 90 days back and defaults to 7.
	PeriodDays  int
	Device      Device
	LocationKey string
	// Limit caps gains and drops separately. It is 1-50 and defaults to 10.
	Limit int
}

// RankMove is one keyword with its two compared checks.
type RankMove struct {
	// Change is the number of places gained, or lost when negative. It is nil when the site
	// entered or left.
	Change        *int         `json:"change"`
	CountryCode   string       `json:"country_code"`
	Device        Device       `json:"device"`
	FromCheckedAt time.Time    `json:"from_checked_at"`
	FromPosition  *int         `json:"from_position"`
	Keyword       string       `json:"keyword"`
	KeywordID     string       `json:"keyword_id"`
	Location      string       `json:"location"`
	LocationKey   string       `json:"location_key"`
	Movement      RankMovement `json:"movement"`
	ToCheckedAt   time.Time    `json:"to_checked_at"`
	ToPosition    *int         `json:"to_position"`
}

// RankMovers holds the biggest gains and drops, largest first. The counts cover every
// compared keyword, not only the listed ones.
type RankMovers struct {
	// ComparedCount is the number of keywords with a usable check now and one from before
	// the period.
	ComparedCount int        `json:"compared_count"`
	DownCount     int        `json:"down_count"`
	Drops         []RankMove `json:"drops"`
	Gains         []RankMove `json:"gains"`
	PeriodDays    int        `json:"period_days"`
	ProjectID     string     `json:"project_id"`
	UpCount       int        `json:"up_count"`
}

// ListRankMovers compares each keyword's newest completed check with its newest one from
// before the period. It reads only stored checks.
func (c *Client) ListRankMovers(ctx context.Context, projectID string, input *ListRankMoversOptions, options ...RequestOption) (*RankMovers, error) {
	config := newRequestConfig(options...)
	if input != nil {
		addIntQuery(config.query, "period", input.PeriodDays)
		addQuery(config.query, "device", string(input.Device))
		addQuery(config.query, "location_key", input.LocationKey)
		addIntQuery(config.query, "limit", input.Limit)
	}
	return requestJSON[RankMovers](c, ctx, http.MethodGet, projectResourcePath(projectID, "rank-movers"), config)
}
