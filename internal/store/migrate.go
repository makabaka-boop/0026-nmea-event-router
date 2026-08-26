package store

import "database/sql"

const schema = `
CREATE TABLE IF NOT EXISTS devices (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	device_id TEXT NOT NULL UNIQUE,
	token_hash TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS raw_messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_id TEXT NOT NULL,
	device_id TEXT NOT NULL,
	protocol TEXT NOT NULL,
	raw_payload TEXT NOT NULL,
	processing_status TEXT NOT NULL,
	error_code TEXT NOT NULL DEFAULT '',
	received_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS positions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	device_id TEXT NOT NULL,
	raw_message_id INTEGER NOT NULL,
	nmea_sentence TEXT NOT NULL,
	latitude REAL NOT NULL,
	longitude REAL NOT NULL,
	fix_time TEXT NOT NULL,
	speed_kn REAL NOT NULL,
	course REAL NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (raw_message_id) REFERENCES raw_messages(id)
);

CREATE TABLE IF NOT EXISTS events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	event_id TEXT NOT NULL UNIQUE,
	device_id TEXT NOT NULL,
	raw_message_id INTEGER NOT NULL,
	event_type TEXT NOT NULL,
	occurred_at TEXT NOT NULL,
	payload_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (raw_message_id) REFERENCES raw_messages(id)
);

CREATE TABLE IF NOT EXISTS route_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	device_id_pattern TEXT NOT NULL,
	event_type_pattern TEXT NOT NULL,
	content_key TEXT NOT NULL,
	content_value_pattern TEXT NOT NULL,
	action TEXT NOT NULL,
	priority INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS route_results (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	raw_message_id INTEGER NOT NULL,
	event_id TEXT NOT NULL DEFAULT '',
	rule_id INTEGER NOT NULL,
	matched INTEGER NOT NULL DEFAULT 0,
	action TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	delivered TEXT NOT NULL,
	detail TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS error_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_id TEXT NOT NULL,
	stage TEXT NOT NULL,
	code TEXT NOT NULL,
	message TEXT NOT NULL,
	context TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_raw_device ON raw_messages(device_id);
CREATE INDEX IF NOT EXISTS idx_positions_device_time ON positions(device_id, fix_time);
CREATE INDEX IF NOT EXISTS idx_events_event_id ON events(event_id);
CREATE INDEX IF NOT EXISTS idx_route_results_raw ON route_results(raw_message_id);
CREATE INDEX IF NOT EXISTS idx_route_results_event ON route_results(event_id);
CREATE INDEX IF NOT EXISTS idx_error_logs_request ON error_logs(request_id);
`

func migrate(db *sql.DB) error {
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	return nil
}
