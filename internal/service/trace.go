package service

import (
	"errors"
	"time"

	"nmea-event-router/internal/store"
)

// TraceResult is a single routing outcome in a trace response.
type TraceRouteResult struct {
	RuleID    int64  `json:"rule_id"`
	Matched   bool   `json:"matched"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Delivered string `json:"delivered"`
	Detail    string `json:"detail"`
}

// TraceErrorLog is a single error log in a trace response.
type TraceErrorLog struct {
	Stage     string `json:"stage"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Context   string `json:"context"`
	CreatedAt string `json:"created_at"`
}

// TraceResponse is the full processing trace for a request_id.
type TraceResponse struct {
	RequestID        string             `json:"request_id"`
	DeviceID         string             `json:"device_id"`
	Protocol         string             `json:"protocol"`
	ProcessingStatus string             `json:"processing_status"`
	ErrorCode        string             `json:"error_code"`
	ReceivedAt       string             `json:"received_at"`
	RouteResults     []TraceRouteResult `json:"route_results"`
	ErrorLogs        []TraceErrorLog    `json:"error_logs"`
	responseReleased chan struct{}
}

// ReleaseResponse releases resources associated with the response buffer.
func (r *TraceResponse) ReleaseResponse() {
	if r.responseReleased == nil {
		r.responseReleased = make(chan struct{})
	}
	close(r.responseReleased)
}

// TraceRequest returns the full processing trace for a request_id.
func (q *QueryService) TraceRequest(requestID string) (*TraceResponse, error) {
	rm, err := q.repo.GetRawMessageByRequestID(requestID)
	if err != nil {
		return nil, err
	}
	routeResults, err := q.repo.ListRouteResultsByMessage(rm.ID)
	if err != nil {
		return nil, err
	}
	errorLogs, err := q.repo.ListErrorLogsByRequest(requestID, 100)
	if err != nil {
		return nil, err
	}
	resp := &TraceResponse{
		RequestID:        rm.RequestID,
		DeviceID:         rm.DeviceID,
		Protocol:         rm.Protocol,
		ProcessingStatus: rm.ProcessingStatus,
		ErrorCode:        rm.ErrorCode,
		ReceivedAt:       rm.ReceivedAt.UTC().Format(time.RFC3339Nano),
		RouteResults:     []TraceRouteResult{},
		ErrorLogs:        []TraceErrorLog{},
	}
	for _, rr := range routeResults {
		resp.RouteResults = append(resp.RouteResults, TraceRouteResult{
			RuleID:    rr.RuleID,
			Matched:   rr.Matched,
			Action:    rr.Action,
			Target:    rr.Target,
			Delivered: rr.Delivered,
			Detail:    rr.Detail,
		})
	}
	for _, l := range errorLogs {
		resp.ErrorLogs = append(resp.ErrorLogs, TraceErrorLog{
			Stage:     l.Stage,
			Code:      l.Code,
			Message:   l.Message,
			Context:   l.Context,
			CreatedAt: l.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return resp, nil
}

// IsRawMessageNotFound reports whether err is a raw-message not found error.
func IsRawMessageNotFound(err error) bool {
	return errors.Is(err, store.ErrRawMessageNotFound)
}
