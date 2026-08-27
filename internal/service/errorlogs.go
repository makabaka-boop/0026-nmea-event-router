package service

import (
	"time"

	"nmea-event-router/internal/model"
)

// ErrorLogResult is a single error log in an API response.
type ErrorLogResult struct {
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Context   string `json:"context"`
	CreatedAt string `json:"created_at"`
}

// ErrorLogsResponse is the response for error log queries.
type ErrorLogsResponse struct {
	Logs []ErrorLogResult `json:"logs"`
}

// ListErrorLogs returns error logs filtered by request_id (optional).
func (q *QueryService) ListErrorLogs(requestID string, limit int) (*ErrorLogsResponse, error) {
	var logs []model.ErrorLog
	var err error
	if requestID != "" {
		logs, err = q.repo.ListErrorLogsByRequest(requestID, limit)
	} else {
		logs, err = q.repo.ListRecentErrorLogs(limit)
	}
	if err != nil {
		return nil, err
	}
	resp := &ErrorLogsResponse{Logs: []ErrorLogResult{}}
	for _, l := range logs {
		resp.Logs = append(resp.Logs, ErrorLogResult{
			RequestID: l.RequestID,
			Stage:     l.Stage,
			Code:      l.Code,
			Message:   l.Message,
			Context:   l.Context,
			CreatedAt: l.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return resp, nil
}
