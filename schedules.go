package bisibility

import (
	"context"
	"fmt"
	"net/http"
)

const schedulesResource = "schedules"

// ListSchedules returns one cursor page of project schedules.
func (c *Client) ListSchedules(ctx context.Context, projectID string, filters *ListSchedulesOptions, options ...RequestOption) (*SchedulePage, error) {
	config := newRequestConfig(options...)
	if filters != nil {
		addPagination(config.query, &PaginationOptions{Cursor: filters.Cursor, Limit: filters.Limit})
		addQuery(config.query, "kind", string(filters.Kind))
		addQuery(config.query, "state", string(filters.State))
	}
	config.responseContract = "SchedulePage"
	return requestJSON[SchedulePage](c, ctx, http.MethodGet, projectResourcePath(projectID, schedulesResource), config)
}

// GetSchedule reads a rank, AI, Local monitor or data-sync schedule.
func (c *Client) GetSchedule(ctx context.Context, projectID, scheduleID string, options ...RequestOption) (*Schedule, error) {
	return c.requestSchedule(ctx, http.MethodGet, projectID, scheduleID, nil, options...)
}

// PreviewSchedule estimates the impact of a draft and returns any required review binding.
func (c *Client) PreviewSchedule(ctx context.Context, projectID string, input PreviewScheduleInput, options ...RequestOption) (*ScheduleChangePreview, error) {
	config := newRequestConfig(options...)
	config.body = input
	config.omitIdempotencyKey = true
	config.responseContract = "ScheduleChangePreview"
	return requestJSON[ScheduleChangePreview](c, ctx, http.MethodPost, projectResourcePath(projectID, schedulesResource)+"/preview", config)
}

// CreateSchedule creates a rank or AI schedule.
func (c *Client) CreateSchedule(ctx context.Context, projectID string, input CreateScheduleInput, options ...RequestOption) (*Schedule, error) {
	config := newRequestConfig(options...)
	config.body = input
	config.responseContract = "Schedule"
	return requestJSON[Schedule](c, ctx, http.MethodPost, projectResourcePath(projectID, schedulesResource), config)
}

// UpdateSchedule applies a project schedule patch or state change.
func (c *Client) UpdateSchedule(ctx context.Context, projectID, scheduleID string, input UpdateScheduleInput, options ...RequestOption) (*Schedule, error) {
	return c.requestSchedule(ctx, http.MethodPatch, projectID, scheduleID, input, options...)
}

func (c *Client) requestSchedule(ctx context.Context, method, projectID, scheduleID string, body any, options ...RequestOption) (*Schedule, error) {
	if err := validateScheduleID(scheduleID, "scheduleID"); err != nil {
		return nil, err
	}
	config := newRequestConfig(options...)
	config.body = body
	config.responseContract = "Schedule"
	path := projectMemberResourcePath(projectID, schedulesResource, scheduleID)
	return requestJSONWithValidation[Schedule](c, ctx, method, path, config, func(schedule *Schedule) error {
		if schedule.ID != scheduleID {
			return fmt.Errorf("returned schedule ID does not match the request")
		}
		return nil
	})
}

func validateScheduleID(value, name string) error {
	for _, prefix := range []PublicIDPrefix{PublicIDPrefixRankSchedule, "ais", PublicIDPrefixLocalMonitor, PublicIDPrefixDataSyncSchedule} {
		if ValidatePublicIDPrefix(value, prefix) == nil {
			return nil
		}
	}
	return &ConfigurationError{Message: fmt.Sprintf("%s must be a strict sch_, ais_, lmn_ or dsy_ schedule ID.", name)}
}

// SetKeywordSchedule assigns keywords to a rank schedule or to Manual. The
// project is selected using WithProjectID or a per-request project header.
func (c *Client) SetKeywordSchedule(ctx context.Context, input SetKeywordScheduleInput, options ...RequestOption) (*KeywordBulkResponse, error) {
	scheduleID := NullString()
	if input.ScheduleID != nil {
		scheduleID = StringValue(*input.ScheduleID)
	}
	return c.BulkUpdateKeywords(ctx, KeywordBulkInput{
		KeywordIDs: input.KeywordIDs,
		Operation:  KeywordBulkOperationSetSchedule,
		ScheduleID: scheduleID,
		Review:     input.Review,
	}, options...)
}
