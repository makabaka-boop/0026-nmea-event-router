package service

import (
	"encoding/json"
	"errors"
	"time"

	"nmea-event-router/internal/store"
)

// QueryService handles read-side queries for positions and events.
type QueryService struct {
	repo *store.Repository
}

// NewQueryService returns a QueryService.
func NewQueryService(repo *store.Repository) *QueryService {
	return &QueryService{repo: repo}
}

// PositionResult is a single position in the API response.
type PositionResult struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	FixTime   string  `json:"fix_time"`
	SpeedKn   float64 `json:"speed_kn"`
	Course    float64 `json:"course"`
	Status    string  `json:"status"`
}

// PositionsResponse is the GET /devices/{id}/positions response.
type PositionsResponse struct {
	DeviceID  string           `json:"device_id"`
	Total     int              `json:"total"`
	Positions []PositionResult `json:"positions"`
}

// RoutingResult is a single routing result in event detail.
type RoutingResult struct {
	RuleID    int64  `json:"rule_id"`
	Matched   bool   `json:"matched"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Delivered string `json:"delivered"`
	Detail    string `json:"detail"`
}

// EventResponse is the GET /events/{event_id} response.
type EventResponse struct {
	EventID        string                 `json:"event_id"`
	DeviceID       string                 `json:"device_id"`
	EventType      string                 `json:"event_type"`
	OccurredAt     string                 `json:"occurred_at"`
	Payload        map[string]interface{} `json:"payload"`
	RoutingResults []RoutingResult        `json:"routing_results"`
}

// ListPositions returns positions for a device within an optional time window.
func (q *QueryService) ListPositions(deviceID string, start, end time.Time, limit int) (*PositionsResponse, error) {
	// Verify device exists.
	_, err := q.repo.GetDeviceByID(deviceID)
	if err != nil {
		return nil, err
	}
	positions, err := q.repo.ListPositions(deviceID, start, end, limit)
	if err != nil {
		return nil, err
	}
	total, err := q.repo.CountPositions(deviceID, start, end)
	if err != nil {
		return nil, err
	}
	resp := &PositionsResponse{DeviceID: deviceID, Total: total, Positions: []PositionResult{}}
	for _, p := range positions {
		resp.Positions = append(resp.Positions, PositionResult{
			Latitude:  p.Latitude,
			Longitude: p.Longitude,
			FixTime:   p.FixTime.UTC().Format(time.RFC3339Nano),
			SpeedKn:   p.SpeedKn,
			Course:    p.Course,
			Status:    p.Status,
		})
	}
	return resp, nil
}

// GetEvent returns an event with its routing results.
func (q *QueryService) GetEvent(eventID string) (*EventResponse, error) {
	evt, err := q.repo.GetEvent(eventID)
	if err != nil {
		return nil, err
	}
	results, err := q.repo.ListRouteResultsByEvent(eventID)
	if err != nil {
		return nil, err
	}
	resp := &EventResponse{
		EventID:        evt.EventID,
		DeviceID:       evt.DeviceID,
		EventType:      evt.EventType,
		OccurredAt:     evt.OccurredAt.UTC().Format(time.RFC3339Nano),
		Payload:        map[string]interface{}{},
		RoutingResults: []RoutingResult{},
	}
	if evt.PayloadJSON != "" {
		_ = json.Unmarshal([]byte(evt.PayloadJSON), &resp.Payload)
	}
	for _, r := range results {
		resp.RoutingResults = append(resp.RoutingResults, RoutingResult{
			RuleID:    r.RuleID,
			Matched:   r.Matched,
			Action:    r.Action,
			Target:    r.Target,
			Delivered: r.Delivered,
			Detail:    r.Detail,
		})
	}
	return resp, nil
}

// IsNotFound reports whether err is a device/event not found error.
func IsNotFound(err error) bool {
	return errors.Is(err, store.ErrDeviceNotFound) || errors.Is(err, store.ErrEventNotFound)
}
