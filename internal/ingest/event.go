package ingest

import (
	"encoding/json"
	"fmt"
	"time"
)

// EventInput is the validated representation of an inbound status event.
type EventInput struct {
	EventID    string
	EventType  string
	OccurredAt time.Time
	Payload    map[string]interface{}
	PayloadRaw string
}

// EventRequest mirrors the POST /ingest/event body.
type EventRequest struct {
	DeviceID    string                 `json:"device_id"`
	DeviceToken string                 `json:"device_token"`
	EventID     string                 `json:"event_id"`
	EventType   string                 `json:"event_type"`
	OccurredAt  string                 `json:"occurred_at"`
	Payload     map[string]interface{} `json:"payload"`
}

// NMEARequest mirrors the POST /ingest/nmea body.
type NMEARequest struct {
	DeviceID     string `json:"device_id"`
	DeviceToken  string `json:"device_token"`
	NMEASentence string `json:"nmea_sentence"`
}

// ValidateEvent validates the fields of an event request.
func ValidateEvent(req *EventRequest, maxPayloadBytes int) (*EventInput, error) {
	if err := ValidateEventID(req.EventID); err != nil {
		return nil, err
	}
	if req.EventType == "" {
		return nil, fmt.Errorf("%w: event_type required", ErrValidation)
	}
	if err := ValidateEventType(req.EventType); err != nil {
		return nil, err
	}
	if err := ValidateDeviceID(req.DeviceID); err != nil {
		return nil, err
	}
	if err := ValidateToken(req.DeviceToken); err != nil {
		return nil, err
	}
	var occurred time.Time
	var err error
	if req.OccurredAt != "" {
		occurred, err = time.Parse(time.RFC3339, req.OccurredAt)
		if err != nil {
			return nil, fmt.Errorf("%w: occurred_at must be RFC3339", ErrValidation)
		}
	} else {
		occurred = time.Now().UTC()
	}
	payloadRaw, err := json.Marshal(req.Payload)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid payload", ErrValidation)
	}
	if len(payloadRaw) > maxPayloadBytes {
		return nil, fmt.Errorf("%w: payload exceeds limit", ErrValidation)
	}
	return &EventInput{
		EventID:    req.EventID,
		EventType:  req.EventType,
		OccurredAt: occurred,
		Payload:    req.Payload,
		PayloadRaw: string(payloadRaw),
	}, nil
}

// ValidateNMEARequest validates the fields of an NMEA request.
func ValidateNMEARequest(req *NMEARequest) error {
	if err := ValidateDeviceID(req.DeviceID); err != nil {
		return err
	}
	if err := ValidateToken(req.DeviceToken); err != nil {
		return err
	}
	if req.NMEASentence == "" {
		return fmt.Errorf("%w: nmea_sentence required", ErrValidation)
	}
	return nil
}
