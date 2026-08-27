package store

import (
	"time"

	"nmea-event-router/internal/model"
)

// ListErrorLogsByRequest returns error logs for a request_id, ordered oldest first.
func (r *Repository) ListErrorLogsByRequest(requestID string, limit int) ([]model.ErrorLog, error) {
	rows, err := r.db.Query(`
		SELECT id, request_id, stage, code, message, context, created_at
		FROM error_logs WHERE request_id = ? ORDER BY id ASC LIMIT ?`, requestID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	logs := []model.ErrorLog{}
	for rows.Next() {
		var l model.ErrorLog
		var created string
		if err := rows.Scan(&l.ID, &l.RequestID, &l.Stage, &l.Code, &l.Message, &l.Context, &created); err != nil {
			return nil, err
		}
		l.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// ListRecentErrorLogs returns the most recent error logs across all requests.
func (r *Repository) ListRecentErrorLogs(limit int) ([]model.ErrorLog, error) {
	rows, err := r.db.Query(`
		SELECT id, request_id, stage, code, message, context, created_at
		FROM error_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	logs := []model.ErrorLog{}
	for rows.Next() {
		var l model.ErrorLog
		var created string
		if err := rows.Scan(&l.ID, &l.RequestID, &l.Stage, &l.Code, &l.Message, &l.Context, &created); err != nil {
			return nil, err
		}
		l.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		logs = append(logs, l)
	}
	return logs, rows.Err()
}
