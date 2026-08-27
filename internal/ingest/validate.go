package ingest

import (
	"fmt"
	"math"
)

// ValidateLatitude checks that a latitude (in degrees) is within [-90, 90].
func ValidateLatitude(lat float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) {
		return ErrCoordinate
	}
	if lat < -90 || lat > 90 {
		return ErrCoordinate
	}
	return nil
}

// ValidateLongitude checks that a longitude (in degrees) is within [-180, 180].
func ValidateLongitude(lon float64) error {
	if math.IsNaN(lon) || math.IsInf(lon, 0) {
		return ErrCoordinate
	}
	if lon < -180 || lon > 180 {
		return ErrCoordinate
	}
	return nil
}

// ValidateCoordinateRange validates both latitude and longitude.
func ValidateCoordinateRange(lat, lon float64) error {
	if err := ValidateLatitude(lat); err != nil {
		return err
	}
	return ValidateLongitude(lon)
}

// ValidateToken validates a device token's length constraints (16-128).
func ValidateToken(token string) error {
	if token == "" || len(token) < 16 || len(token) > 128 {
		return fmt.Errorf("%w: device_token length must be 16-128", ErrValidation)
	}
	return nil
}

// ValidateDeviceID checks that a device_id is non-empty and within length bounds.
func ValidateDeviceID(id string) error {
	if id == "" {
		return fmt.Errorf("%w: device_id required", ErrValidation)
	}
	if len(id) > 128 {
		return fmt.Errorf("%w: device_id too long", ErrValidation)
	}
	return nil
}

// ValidateEventID checks that an event_id is 1-128 characters.
func ValidateEventID(id string) error {
	if id == "" || len(id) > 128 {
		return fmt.Errorf("%w: event_id length must be 1-128", ErrValidation)
	}
	return nil
}

// supportedEventTypes is the set of event_type values accepted by the service.
var supportedEventTypes = map[string]struct{}{
	"ignition_on":    {},
	"ignition_off":   {},
	"geofence_enter": {},
	"geofence_exit":  {},
	"speed_alert":    {},
	"power_on":       {},
	"power_off":      {},
	"tamper_alert":   {},
	"battery_low":    {},
}

// IsSupportedEventType reports whether an event_type is accepted.
func IsSupportedEventType(t string) bool {
	_, ok := supportedEventTypes[t]
	return ok
}

// ValidateEventType checks that an event_type is supported.
func ValidateEventType(t string) error {
	if !IsSupportedEventType(t) {
		return fmt.Errorf("%w: unsupported event_type %q", ErrUnsupported, t)
	}
	return nil
}
