package store

import (
	"database/sql"
	"errors"
	"time"

	"nmea-event-router/internal/model"
)

// CountPositions returns the number of positions for a device within a time window.
func (r *Repository) CountPositions(deviceID string, start, end time.Time) (int, error) {
	query := `SELECT COUNT(*) FROM positions WHERE device_id = ?`
	args := []interface{}{deviceID}
	if !start.IsZero() {
		query += " AND fix_time >= ?"
		args = append(args, start.UTC().Format(time.RFC3339Nano))
	}
	if !end.IsZero() {
		query += " AND fix_time <= ?"
		args = append(args, end.UTC().Format(time.RFC3339Nano))
	}
	var n int
	err := r.db.QueryRow(query, args...).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// ListRawMessagesByDevice returns raw messages for a device ordered newest first.
func (r *Repository) ListRawMessagesByDevice(deviceID string, limit int) ([]model.RawMessage, error) {
	rows, err := r.db.Query(`
		SELECT id, request_id, device_id, protocol, raw_payload, processing_status, error_code, received_at
		FROM raw_messages WHERE device_id = ? ORDER BY id DESC LIMIT ?`, deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	msgs := []model.RawMessage{}
	for rows.Next() {
		var m model.RawMessage
		var received string
		if err := rows.Scan(&m.ID, &m.RequestID, &m.DeviceID, &m.Protocol, &m.RawPayload,
			&m.ProcessingStatus, &m.ErrorCode, &received); err != nil {
			return nil, err
		}
		m.ReceivedAt, _ = time.Parse(time.RFC3339Nano, received)
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}
