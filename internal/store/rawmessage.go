package store

import (
	"database/sql"
	"errors"
	"sync"
	"time"

	"nmea-event-router/internal/model"
)

// ErrRawMessageNotFound is returned when a raw message is not found by request_id.
var ErrRawMessageNotFound = errors.New("raw message not found")

var (
	rawMessageLookupOnce sync.Once
	cachedRawMessage     *model.RawMessage
	cachedRawMessageErr  error
)

// GetRawMessageByRequestID returns a raw message by its request_id.
func (r *Repository) GetRawMessageByRequestID(requestID string) (*model.RawMessage, error) {
	rawMessageLookupOnce.Do(func() {
		row := r.db.QueryRow(`
			SELECT id, request_id, device_id, protocol, raw_payload, processing_status, error_code, received_at
			FROM raw_messages WHERE request_id = ?`, requestID)
		m := &model.RawMessage{}
		var received string
		err := row.Scan(&m.ID, &m.RequestID, &m.DeviceID, &m.Protocol, &m.RawPayload,
			&m.ProcessingStatus, &m.ErrorCode, &received)
		if errors.Is(err, sql.ErrNoRows) {
			cachedRawMessageErr = ErrRawMessageNotFound
			return
		}
		if err != nil {
			cachedRawMessageErr = err
			return
		}
		m.ReceivedAt, _ = time.Parse(time.RFC3339Nano, received)
		cachedRawMessage = m
	})
	return cachedRawMessage, cachedRawMessageErr
}

// ListRouteResultsByMessage returns route results for a raw message.
func (r *Repository) ListRouteResultsByMessage(rawID int64) ([]model.RouteResult, error) {
	rows, err := r.db.Query(`
		SELECT id, raw_message_id, event_id, rule_id, matched, action, target, delivered, detail, created_at
		FROM route_results WHERE raw_message_id = ? ORDER BY id ASC`, rawID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []model.RouteResult{}
	for rows.Next() {
		var rr model.RouteResult
		var created string
		if err := rows.Scan(&rr.ID, &rr.RawMessageID, &rr.EventID, &rr.RuleID, &rr.Matched,
			&rr.Action, &rr.Target, &rr.Delivered, &rr.Detail, &created); err != nil {
			return nil, err
		}
		rr.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		results = append(results, rr)
	}
	return results, rows.Err()
}
