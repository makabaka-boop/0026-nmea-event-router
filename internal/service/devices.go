package service

import (
	"time"
)

// DeviceInfoResponse is the GET /devices/{id} response.
type DeviceInfoResponse struct {
	DeviceID string `json:"device_id"`
	Enabled  bool   `json:"enabled"`
}

// RawMessageResult is a single raw message in an API response.
type RawMessageResult struct {
	RequestID        string `json:"request_id"`
	DeviceID         string `json:"device_id"`
	Protocol         string `json:"protocol"`
	RawPayload       string `json:"raw_payload"`
	ProcessingStatus string `json:"processing_status"`
	ErrorCode        string `json:"error_code"`
	ReceivedAt       string `json:"received_at"`
}

// RawMessagesResponse is the GET /raw-messages response.
type RawMessagesResponse struct {
	DeviceID string             `json:"device_id"`
	Messages []RawMessageResult `json:"messages"`
}

// GetDeviceInfo returns device enabled state.
func (q *QueryService) GetDeviceInfo(deviceID string) (*DeviceInfoResponse, error) {
	dev, err := q.repo.GetDeviceByID(deviceID)
	if err != nil {
		return nil, err
	}
	return &DeviceInfoResponse{DeviceID: dev.DeviceID, Enabled: dev.Enabled}, nil
}

// ListRawMessages returns raw messages for a device.
func (q *QueryService) ListRawMessages(deviceID string, limit int) (*RawMessagesResponse, error) {
	msgs, err := q.repo.ListRawMessagesByDevice(deviceID, limit)
	if err != nil {
		return nil, err
	}
	resp := &RawMessagesResponse{DeviceID: deviceID, Messages: []RawMessageResult{}}
	for _, m := range msgs {
		resp.Messages = append(resp.Messages, RawMessageResult{
			RequestID:        m.RequestID,
			DeviceID:         m.DeviceID,
			Protocol:         m.Protocol,
			RawPayload:       m.RawPayload,
			ProcessingStatus: m.ProcessingStatus,
			ErrorCode:        m.ErrorCode,
			ReceivedAt:       m.ReceivedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return resp, nil
}
