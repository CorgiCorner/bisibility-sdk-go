package bisibility

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"
)

const modelPlaygroundResource = "model-playground"

var modelPlaygroundRunIDPattern = regexp.MustCompile(`(?i)^([a-f0-9]{8}-[a-f0-9]{4}-[1-8][a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`)

// GetModelPlaygroundCatalog reads the catalog for a project-owned connection.
func (c *Client) GetModelPlaygroundCatalog(ctx context.Context, projectID string, query ModelPlaygroundCatalogQuery, options ...RequestOption) (*DataResponse[ModelPlaygroundCatalog], error) {
	if err := requirePublicID(query.ConnectionID, "connection_id", PublicIDPrefixConn); err != nil {
		return nil, err
	}
	config := newRequestConfig(options...)
	config.query.Set("provider_id", string(query.ProviderID))
	config.query.Set("connection_id", query.ConnectionID)
	addQuery(config.query, "workspace_id", query.WorkspaceID)
	config.responseContract = "ModelPlaygroundCatalogResponse"
	return requestJSON[DataResponse[ModelPlaygroundCatalog]](c, ctx, http.MethodGet, projectResourcePath(projectID, modelPlaygroundResource)+"/catalog", config)
}

// EstimateModelPlaygroundRun returns a free, advisory estimate.
func (c *Client) EstimateModelPlaygroundRun(ctx context.Context, projectID string, input ModelPlaygroundPreviewInput, options ...RequestOption) (*DataResponse[ModelPlaygroundEstimate], error) {
	return requestModelPlaygroundDraft[ModelPlaygroundEstimate](c, ctx, projectID, "/estimate", "ModelPlaygroundEstimateResponse", input, options...)
}

// PreviewModelPlaygroundRun obtains a binding, expiring quote.
func (c *Client) PreviewModelPlaygroundRun(ctx context.Context, projectID string, input ModelPlaygroundPreviewInput, options ...RequestOption) (*DataResponse[ModelPlaygroundPreview], error) {
	return requestModelPlaygroundDraft[ModelPlaygroundPreview](c, ctx, projectID, "/preview", "ModelPlaygroundPreviewResponse", input, options...)
}

func requestModelPlaygroundDraft[T any](c *Client, ctx context.Context, projectID, suffix, contract string, input ModelPlaygroundPreviewInput, options ...RequestOption) (*DataResponse[T], error) {
	config := newRequestConfig(options...)
	config.body = input
	config.omitIdempotencyKey = true
	config.responseContract = contract
	return requestJSON[DataResponse[T]](c, ctx, http.MethodPost, projectResourcePath(projectID, modelPlaygroundResource)+"/runs"+suffix, config)
}

// CreateModelPlaygroundRun submits a paid run once. Supply the caller's key for
// this exact body with WithIdempotencyKey.
func (c *Client) CreateModelPlaygroundRun(ctx context.Context, projectID string, input ModelPlaygroundCreateInput, options ...RequestOption) (*DataResponse[ModelPlaygroundAdmission], error) {
	config := newRequestConfig(options...)
	key := strings.TrimSpace(config.idempotencyKey)
	// The HTTP client trims surrounding whitespace on the wire. Count UTF-16
	// code units to match the key limit in the TypeScript SDK.
	if key == "" || len(utf16.Encode([]rune(key))) > 200 {
		return nil, &ConfigurationError{Message: "Model Playground create requires WithIdempotencyKey with a key of 1 to 200 characters."}
	}
	config.body = input
	config.singleAttempt = true
	config.responseContract = "ModelPlaygroundAdmissionResponse"
	return requestJSON[DataResponse[ModelPlaygroundAdmission]](c, ctx, http.MethodPost, projectResourcePath(projectID, modelPlaygroundResource)+"/runs", config)
}

// GetModelPlaygroundRun reads one retained run by UUID.
func (c *Client) GetModelPlaygroundRun(ctx context.Context, projectID, runID string, options ...RequestOption) (*DataResponse[ModelPlaygroundRun], error) {
	if !modelPlaygroundRunIDPattern.MatchString(runID) {
		return nil, &ConfigurationError{Message: "Model Playground run ID must be a UUID."}
	}
	config := newRequestConfig(options...)
	config.responseContract = "ModelPlaygroundRunResponse"
	return requestJSONWithValidation[DataResponse[ModelPlaygroundRun]](c, ctx, http.MethodGet, projectResourcePath(projectID, modelPlaygroundResource)+"/runs/"+url.PathEscape(runID), config,
		func(response *DataResponse[ModelPlaygroundRun]) error {
			if response.Data.ProjectID != projectID || !strings.EqualFold(response.Data.RunID, runID) {
				return fmt.Errorf("returned Playground run or project ID does not match the request")
			}
			return nil
		})
}
