package service

import "time"

// HealthService provides the health check payload.
type HealthService struct{}

// NewHealthService returns a HealthService.
func NewHealthService() *HealthService {
	return &HealthService{}
}

// HealthResponse is the GET /healthz response.
type HealthResponse struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

// Check returns an OK health status with the current time.
func (h *HealthService) Check() *HealthResponse {
	return &HealthResponse{
		Status: "ok",
		Time:   time.Now().UTC().Format(time.RFC3339Nano),
	}
}
