package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"nmea-event-router/internal/model"
)

// Executor abstracts *sql.DB and *sql.Tx for queries and writes.
type Executor interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
	QueryRow(query string, args ...interface{}) *sql.Row
	Query(query string, args ...interface{}) (*sql.Rows, error)
}

// Repository bundles all persistence operations for the service.
type Repository struct {
	db *sql.DB
}

// NewRepository returns a Repository wrapping db.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// ErrDeviceNotFound is returned when a device does not exist.
var ErrDeviceNotFound = errors.New("device not found")

// ErrEventNotFound is returned when an event does not exist.
var ErrEventNotFound = errors.New("event not found")

// GetDeviceByID returns a device by its device_id, or ErrDeviceNotFound.
func (r *Repository) GetDeviceByID(deviceID string) (*model.Device, error) {
	row := r.db.QueryRow(`
		SELECT id, device_id, token_hash, enabled, created_at, updated_at
		FROM devices WHERE device_id = ?`, deviceID)
	d := &model.Device{}
	var created, updated string
	err := row.Scan(&d.ID, &d.DeviceID, &d.TokenHash, &d.Enabled, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	d.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return d, nil
}

// EventExistsByID reports whether an event_id already exists.
func (r *Repository) EventExistsByID(eventID string) (bool, error) {
	var one int
	err := r.db.QueryRow(`SELECT 1 FROM events WHERE event_id = ?`, eventID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListEnabledRules returns all enabled rules ordered by priority ascending.
func (r *Repository) ListEnabledRules() ([]model.RouteRule, error) {
	rows, err := r.db.Query(`
		SELECT id, name, device_id_pattern, event_type_pattern, content_key, content_value_pattern, action, priority, enabled
		FROM route_rules WHERE enabled = 1 ORDER BY priority ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rules []model.RouteRule
	for rows.Next() {
		var rule model.RouteRule
		if err := rows.Scan(&rule.ID, &rule.Name, &rule.DeviceIDPattern, &rule.EventTypePattern,
			&rule.ContentKey, &rule.ContentValuePattern, &rule.Action, &rule.Priority, &rule.Enabled); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

// InsertErrorLog records an error at a processing stage.
func (r *Repository) InsertErrorLog(l *model.ErrorLog) error {
	_, err := r.db.Exec(`
		INSERT INTO error_logs (request_id, stage, code, message, context, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		l.RequestID, l.Stage, l.Code, l.Message, l.Context, l.CreatedAt.UTC().Format(time.RFC3339Nano))
	return err
}

// ListPositions returns positions for a device within an optional time window.
func (r *Repository) ListPositions(deviceID string, start, end time.Time, limit int) ([]model.Position, error) {
	query := `SELECT id, device_id, raw_message_id, nmea_sentence, latitude, longitude, fix_time, speed_kn, course, status, created_at
		FROM positions WHERE device_id = ?`
	args := []interface{}{deviceID}
	if !start.IsZero() {
		query += " AND fix_time >= ?"
		args = append(args, start.UTC().Format(time.RFC3339Nano))
	}
	if !end.IsZero() {
		query += " AND fix_time <= ?"
		args = append(args, end.UTC().Format(time.RFC3339Nano))
	}
	query += " ORDER BY fix_time ASC LIMIT ?"
	args = append(args, limit)
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var positions []model.Position
	for rows.Next() {
		var p model.Position
		var fixTime, createdAt string
		if err := rows.Scan(&p.ID, &p.DeviceID, &p.RawMessageID, &p.NMEASentence, &p.Latitude, &p.Longitude,
			&fixTime, &p.SpeedKn, &p.Course, &p.Status, &createdAt); err != nil {
			return nil, err
		}
		p.FixTime, _ = time.Parse(time.RFC3339Nano, fixTime)
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
		positions = append(positions, p)
	}
	return positions, rows.Err()
}

// GetEvent returns an event by event_id or ErrEventNotFound.
func (r *Repository) GetEvent(eventID string) (*model.Event, error) {
	row := r.db.QueryRow(`
		SELECT id, event_id, device_id, raw_message_id, event_type, occurred_at, payload_json, created_at
		FROM events WHERE event_id = ?`, eventID)
	e := &model.Event{}
	var occurred, created string
	err := row.Scan(&e.ID, &e.EventID, &e.DeviceID, &e.RawMessageID, &e.EventType,
		&occurred, &e.PayloadJSON, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	e.OccurredAt, _ = time.Parse(time.RFC3339Nano, occurred)
	e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return e, nil
}

// ListRouteResultsByEvent returns route results associated with an event (via event_id).
func (r *Repository) ListRouteResultsByEvent(eventID string) ([]model.RouteResult, error) {
	rows, err := r.db.Query(`
		SELECT id, raw_message_id, event_id, rule_id, matched, action, target, delivered, detail, created_at
		FROM route_results WHERE event_id = ? ORDER BY id ASC`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []model.RouteResult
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

// InsertRawMessageTx inserts a raw message inside a transaction.
func InsertRawMessageTx(tx Executor, m *model.RawMessage) (int64, error) {
	res, err := tx.Exec(`
		INSERT INTO raw_messages (request_id, device_id, protocol, raw_payload, processing_status, error_code, received_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.RequestID, m.DeviceID, m.Protocol, m.RawPayload, m.ProcessingStatus, m.ErrorCode,
		m.ReceivedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertPositionTx inserts a parsed position inside a transaction.
func InsertPositionTx(tx Executor, p *model.Position) (int64, error) {
	res, err := tx.Exec(`
		INSERT INTO positions (device_id, raw_message_id, nmea_sentence, latitude, longitude, fix_time, speed_kn, course, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.DeviceID, p.RawMessageID, p.NMEASentence, p.Latitude, p.Longitude,
		p.FixTime.UTC().Format(time.RFC3339Nano), p.SpeedKn, p.Course, p.Status,
		p.CreatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertEventTx inserts a parsed status event inside a transaction.
func InsertEventTx(tx Executor, e *model.Event) (int64, error) {
	res, err := tx.Exec(`
		INSERT INTO events (event_id, device_id, raw_message_id, event_type, occurred_at, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.EventID, e.DeviceID, e.RawMessageID, e.EventType,
		e.OccurredAt.UTC().Format(time.RFC3339Nano), e.PayloadJSON,
		e.CreatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertRouteResultTx inserts a route result inside a transaction.
func InsertRouteResultTx(tx Executor, rr *model.RouteResult) (int64, error) {
	res, err := tx.Exec(`
		INSERT INTO route_results (raw_message_id, event_id, rule_id, matched, action, target, delivered, detail, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rr.RawMessageID, rr.EventID, rr.RuleID, rr.Matched, rr.Action, rr.Target, rr.Delivered, rr.Detail,
		rr.CreatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateRawMessageStatusTx updates a raw message status inside a transaction.
func UpdateRawMessageStatusTx(tx Executor, id int64, status, errorCode string) error {
	_, err := tx.Exec(`UPDATE raw_messages SET processing_status = ?, error_code = ? WHERE id = ?`,
		status, errorCode, id)
	return err
}

// WithTx runs fn inside a transaction that is committed or rolled back.
func (r *Repository) WithTx(fn func(tx *sql.Tx) error) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
