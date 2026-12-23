package bisibility

import (
	"context"
	"net/http"
)

// MeasurementPolicyState describes whether a policy is in force. Values remain open.
type MeasurementPolicyState string

const (
	MeasurementPolicyReady                MeasurementPolicyState = "ready"
	MeasurementPolicyUnconfigured         MeasurementPolicyState = "unconfigured"
	MeasurementPolicyUnsupported          MeasurementPolicyState = "unsupported"
	MeasurementPolicyAuthorityUnavailable MeasurementPolicyState = "authority_unavailable"
)

// MeasurementPolicy defines how long stored measurements stay fresh in a project.
type MeasurementPolicy struct {
	ProjectID string                 `json:"project_id"`
	State     MeasurementPolicyState `json:"state"`
	// PolicyEpoch is a decimal string to send back as ExpectedPolicyEpoch.
	PolicyEpoch *string `json:"policy_epoch"`
	// ManualTTLMS is the freshness window for manual checks, in milliseconds.
	ManualTTLMS *int64 `json:"manual_ttl_ms"`
	// CadenceGraceMS is the grace window beyond the scheduled cadence, in milliseconds.
	CadenceGraceMS  *int64 `json:"cadence_grace_ms"`
	ProjectWritable bool   `json:"project_writable"`
}

// ConfigureMeasurementPolicyInput replaces both windows. Nil windows are sent as null and
// leave that window unset.
type ConfigureMeasurementPolicyInput struct {
	// ExpectedPolicyEpoch is PolicyEpoch from the last read. A newer stored policy is not
	// overwritten.
	ExpectedPolicyEpoch string `json:"expected_policy_epoch"`
	ManualTTLMS         *int64 `json:"manual_ttl_ms"`
	CadenceGraceMS      *int64 `json:"cadence_grace_ms"`
	// Confirmed must be true to save the policy.
	Confirmed bool `json:"confirmed"`
}

// MeasurementPolicyConfigureResult reports the saved epoch. Previews made under the
// previous policy are no longer valid.
type MeasurementPolicyConfigureResult struct {
	ProjectID         string                 `json:"project_id"`
	State             MeasurementPolicyState `json:"state"`
	PolicyEpoch       string                 `json:"policy_epoch"`
	Changed           bool                   `json:"changed"`
	RepreviewRequired bool                   `json:"repreview_required"`
}

// GetMeasurementPolicy reads the project's current measurement policy.
func (c *Client) GetMeasurementPolicy(ctx context.Context, projectID string, options ...RequestOption) (*MeasurementPolicy, error) {
	return requestJSON[MeasurementPolicy](c, ctx, http.MethodGet, projectResourcePath(projectID, "measurement-policy"), newRequestConfig(options...))
}

// ConfigureMeasurementPolicy saves the policy. After a conflict, read the policy again: an
// earlier attempt may have saved it.
func (c *Client) ConfigureMeasurementPolicy(ctx context.Context, projectID string, input ConfigureMeasurementPolicyInput, options ...RequestOption) (*MeasurementPolicyConfigureResult, error) {
	if input.ExpectedPolicyEpoch == "" || !input.Confirmed {
		return nil, &ConfigurationError{Message: "ExpectedPolicyEpoch and Confirmed are required."}
	}
	config := newRequestConfig(options...)
	config.body = input
	return requestJSON[MeasurementPolicyConfigureResult](c, ctx, http.MethodPut, projectResourcePath(projectID, "measurement-policy"), config)
}
