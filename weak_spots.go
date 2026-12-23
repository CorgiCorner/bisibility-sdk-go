package bisibility

import (
	"context"
	"net/http"
	"time"
)

// FindKeywordWeakSpotsInput checks or estimates one to 100 keywords.
type FindKeywordWeakSpotsInput struct {
	// ConnectionID selects a DataForSEO connection. No other provider supports this check.
	ConnectionID string `json:"connection_id,omitempty"`
	// EstimateOnly returns a free estimate without rows or a provider request.
	EstimateOnly bool `json:"estimate_only,omitempty"`
	// Fresh buys new Google results even when a check from the last 7 days is stored.
	Fresh    bool     `json:"fresh,omitempty"`
	Keywords []string `json:"keywords"`
	// LocationKey selects a country and language. Empty uses the project's research market.
	LocationKey string `json:"location_key,omitempty"`
	// MaxCostCents caps the request in whole US cents. A pointer to zero returns stored
	// results only; nil sends no cap.
	MaxCostCents *int `json:"max_cost_cents,omitempty"`
}

// KeywordSERPResult is one site in Google's top 10.
type KeywordSERPResult struct {
	Position int `json:"position"`
	// Domain is nil when Google returned a redirect that could not be resolved.
	Domain *string `json:"domain"`
	URL    *string `json:"url"`
	Title  *string `json:"title"`
	// DomainRank is the DataForSEO domain rank from 0 to 1000. Zero means no known links
	// and counts as weak. Nil means the rank is unknown, and an unknown rank is never weak.
	DomainRank *float64 `json:"domain_rank"`
	// Own marks the project's own site or a subdomain of it, which never counts as weak.
	Own bool `json:"own"`
}

// KeywordSERPStrength holds the stored Google results of one keyword.
type KeywordSERPStrength struct {
	CheckedAt time.Time           `json:"checked_at"`
	Results   []KeywordSERPResult `json:"results"`
}

// KeywordWeakSpotsSummary counts sites below the default threshold.
type KeywordWeakSpotsSummary struct {
	Threshold int `json:"threshold"`
	Count     int `json:"count"`
	// FirstPosition is the best position held by a weak site, or nil when there is none.
	FirstPosition *int `json:"first_position"`
	// UnknownCount is the number of sites without a known rank. Above zero, a Count of
	// zero is not a complete answer.
	UnknownCount int `json:"unknown_count"`
}

// KeywordWeakSpotsRow is one requested keyword. Nil SERPStrength and WeakSpots mean that
// there is no stored check, which is not the same as no weak spots.
type KeywordWeakSpotsRow struct {
	Keyword      string                   `json:"keyword"`
	SERPStrength *KeywordSERPStrength     `json:"serp_strength"`
	WeakSpots    *KeywordWeakSpotsSummary `json:"weak_spots"`
}

// KeywordWeakSpotsResponse reports stored and newly checked keywords. Estimates have no
// rows and set Estimate, CheckedCountEstimate and EstimatedCostCents.
type KeywordWeakSpotsResponse struct {
	Rows                 []KeywordWeakSpotsRow `json:"rows"`
	CachedCount          int                   `json:"cached_count"`
	CheckedCount         int                   `json:"checked_count"`
	CheckedCountEstimate *int                  `json:"checked_count_estimate,omitempty"`
	// FailedCount is the number of keywords that could not be checked and can be retried.
	FailedCount        int      `json:"failed_count"`
	CostCents          float64  `json:"cost_cents"`
	Estimate           *bool    `json:"estimate,omitempty"`
	EstimatedCostCents *float64 `json:"estimated_cost_cents,omitempty"`
	Provider           string   `json:"provider"`
	// RanksUnavailable means that positions were stored but some ranks could not be read.
	// Repeat the request to read only those.
	RanksUnavailable bool `json:"ranks_unavailable"`
}

// FindKeywordWeakSpots finds keywords with a weak site in Google's top 10.
// The endpoint requires an API key with write scope and a DataForSEO connection, because
// an unchecked keyword spends provider budget. Pass WithIdempotencyKey to enable retries.
//
// A check of many keywords can take minutes, so the default HTTP client waits up to 5 minutes
// here. A client set with WithHTTPClient keeps its own timeout. After a lost response, repeat the
// call without Fresh: results that were already bought are read from storage.
func (c *Client) FindKeywordWeakSpots(ctx context.Context, projectID string, input FindKeywordWeakSpotsInput, options ...RequestOption) (*KeywordWeakSpotsResponse, error) {
	config := newRequestConfig(options...)
	config.body = input
	config.defaultTimeout = weakSpotsTimeout
	return requestJSON[KeywordWeakSpotsResponse](c, ctx, http.MethodPost, projectResourcePath(projectID, "keyword-weak-spots"), config)
}
