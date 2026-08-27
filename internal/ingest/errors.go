package ingest

import "errors"

// Sentinel errors surfaced by the ingest pipeline.
var (
	ErrDeviceDisabled = errors.New("device disabled")
	ErrInvalidToken   = errors.New("invalid token")
	ErrChecksum       = errors.New("nmea checksum mismatch")
	ErrParse          = errors.New("nmea parse error")
	ErrCoordinate     = errors.New("coordinate out of range")
	ErrValidation     = errors.New("validation error")
	ErrDuplicate      = errors.New("duplicate event id")
	ErrUnsupported    = errors.New("unsupported event type")
)
