package model

import "time"

// Processing status of a raw message.
const (
	StatusReceived   = "received"
	StatusValidating = "validating"
	StatusParsed     = "parsed"
	StatusRouted     = "routed"
	StatusSucceeded  = "succeeded"
	StatusFailed     = "failed"
)

// Processing stage identifiers used for error logging.
const (
	StageCredential = "credential"
	StageValidate   = "validate"
	StageParse      = "parse"
	StageRoute      = "route"
	StageStore      = "store"
)

// Error codes surfaced through the API.
const (
	CodeValidationError      = "VALIDATION_ERROR"
	CodeInvalidCredentials   = "INVALID_CREDENTIALS"
	CodeChecksumError        = "CHECKSUM_ERROR"
	CodeCoordinateOutOfRange = "COORDINATE_OUT_OF_RANGE"
	CodeParseError           = "PARSE_ERROR"
	CodeDuplicateEventID     = "DUPLICATE_EVENT_ID"
	CodeUnsupportedEventType = "UNSUPPORTED_EVENT_TYPE"
	CodeDeviceNotFound       = "DEVICE_NOT_FOUND"
	CodeEventNotFound        = "EVENT_NOT_FOUND"
	CodeInternalError        = "INTERNAL_ERROR"
)

// Supported protocols.
const (
	ProtocolNMEA  = "nmea"
	ProtocolEvent = "event"
)

// Supported route actions.
const (
	ActionStoreOnly   = "store_only"
	ActionLogAlert    = "log_alert"
	ActionForwardMock = "forward_mock"
)

// Route delivery states.
const (
	DeliveredPending = "pending"
	DeliveredOK      = "action_ok"
	DeliveredFailed  = "action_failed"
)

// Device represents an authorized device.
type Device struct {
	ID        int64     `json:"id"`
	DeviceID  string    `json:"device_id"`
	TokenHash string    `json:"-"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RawMessage records an inbound message before and during processing.
type RawMessage struct {
	ID               int64     `json:"id"`
	RequestID        string    `json:"request_id"`
	DeviceID         string    `json:"device_id"`
	Protocol         string    `json:"protocol"`
	RawPayload       string    `json:"raw_payload"`
	ProcessingStatus string    `json:"processing_status"`
	ErrorCode        string    `json:"error_code"`
	ReceivedAt       time.Time `json:"received_at"`
}

// FillEvent replaces the raw message contents with an inbound event.
func (m *RawMessage) FillEvent(requestID, deviceID, rawPayload string) {
	m.ID = 0
	m.RequestID = requestID
	m.DeviceID = deviceID
	m.Protocol = ProtocolEvent
	m.RawPayload = rawPayload
	m.ProcessingStatus = StatusValidating
	m.ErrorCode = ""
	m.ReceivedAt = time.Now().UTC()
}

// Position is a parsed NMEA fix.
type Position struct {
	ID           int64     `json:"id"`
	DeviceID     string    `json:"device_id"`
	RawMessageID int64     `json:"raw_message_id"`
	NMEASentence string    `json:"nmea_sentence"`
	Latitude     float64   `json:"latitude"`
	Longitude    float64   `json:"longitude"`
	FixTime      time.Time `json:"fix_time"`
	SpeedKn      float64   `json:"speed_kn"`
	Course       float64   `json:"course"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

// Event is a status event received from a device.
type Event struct {
	ID           int64     `json:"id"`
	EventID      string    `json:"event_id"`
	DeviceID     string    `json:"device_id"`
	RawMessageID int64     `json:"raw_message_id"`
	EventType    string    `json:"event_type"`
	OccurredAt   time.Time `json:"occurred_at"`
	PayloadJSON  string    `json:"payload_json"`
	CreatedAt    time.Time `json:"created_at"`
}

// RouteRule is a routing rule used to match inbound messages.
type RouteRule struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	DeviceIDPattern     string `json:"device_id_pattern"`
	EventTypePattern    string `json:"event_type_pattern"`
	ContentKey          string `json:"content_key"`
	ContentValuePattern string `json:"content_value_pattern"`
	Action              string `json:"action"`
	Priority            int    `json:"priority"`
	Enabled             bool   `json:"enabled"`
}

// RouteResult records the outcome of a routing rule evaluation.
type RouteResult struct {
	ID           int64     `json:"id"`
	RawMessageID int64     `json:"raw_message_id"`
	EventID      string    `json:"event_id"`
	RuleID       int64     `json:"rule_id"`
	Matched      bool      `json:"matched"`
	Action       string    `json:"action"`
	Target       string    `json:"target"`
	Delivered    string    `json:"delivered"`
	Detail       string    `json:"detail"`
	CreatedAt    time.Time `json:"created_at"`
}

// ErrorLog records a processing failure at a specific stage.
type ErrorLog struct {
	ID        int64     `json:"id"`
	RequestID string    `json:"request_id"`
	Stage     string    `json:"stage"`
	Code      string    `json:"code"`
	Message   string    `json:"message"`
	Context   string    `json:"context"`
	CreatedAt time.Time `json:"created_at"`
}
