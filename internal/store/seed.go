package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"time"
)

// HashToken computes the stored token hash for a device token and pepper.
func HashToken(token, pepper string) string {
	h := sha256.Sum256([]byte(pepper + ":" + token))
	return hex.EncodeToString(h[:])
}

// SeedDemoDeviceID is the device_id of the demonstration device.
const SeedDemoDeviceID = "dev-demo"

// SeedDemoToken is the plaintext token for the demonstration device.
const SeedDemoToken = "demo-token-0123456789abcdef"

func seed(db *sql.DB) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	// Seed demo device (enabled) if missing.
	_, err := db.Exec(`
		INSERT OR IGNORE INTO devices (device_id, token_hash, enabled, created_at, updated_at)
		VALUES (?, ?, 1, ?, ?)`,
		SeedDemoDeviceID, HashToken(SeedDemoToken, "nmea-event-router"), now, now)
	if err != nil {
		return err
	}
	// Seed default routing rules.
	rules := []struct {
		name, devPat, evPat, key, valPat, action string
		priority                                 int
	}{
		{"store_all", "*", "*", "", "*", "store_only", 100},
		{"ignition_alert", "*", "ignition_on", "", "*", "log_alert", 50},
		{"geofence_forward_mock", "*", "*", "latitude", ">=90", "forward_mock", 50},
	}
	for _, r := range rules {
		_, err := db.Exec(`
			INSERT OR IGNORE INTO route_rules
				(name, device_id_pattern, event_type_pattern, content_key, content_value_pattern, action, priority, enabled)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1)`,
			r.name, r.devPat, r.evPat, r.key, r.valPat, r.action, r.priority)
		if err != nil {
			return err
		}
	}
	return nil
}
