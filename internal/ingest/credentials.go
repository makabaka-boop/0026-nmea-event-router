package ingest

import (
	"crypto/subtle"
	"nmea-event-router/internal/model"
	"nmea-event-router/internal/store"
)

// Credentials holds the device authentication inputs.
type Credentials struct {
	DeviceID string
	Token    string
}

// Verifier validates device credentials against the store.
type Verifier struct {
	repo   *store.Repository
	pepper string
}

// NewVerifier returns a Verifier.
func NewVerifier(repo *store.Repository, pepper string) *Verifier {
	return &Verifier{repo: repo, pepper: pepper}
}

// Verify validates a device's credentials and enabled state.
// It returns a Device on success or a typed error on failure.
func (v *Verifier) Verify(c Credentials) (*model.Device, error) {
	dev, err := v.repo.GetDeviceByID(c.DeviceID)
	if err != nil {
		return nil, err
	}
	if !dev.Enabled {
		return nil, ErrDeviceDisabled
	}
	want := store.HashToken(c.Token, v.pepper)
	if subtle.ConstantTimeCompare([]byte(want), []byte(dev.TokenHash)) != 1 {
		return nil, ErrInvalidToken
	}
	return dev, nil
}
