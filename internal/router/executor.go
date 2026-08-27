package router

import (
	"log"
	"sync"

	"nmea-event-router/internal/model"
)

// ActionExecutor performs the action specified by a matched rule.
type ActionExecutor struct {
	logger *log.Logger
}

// NewActionExecutor returns an ActionExecutor.
func NewActionExecutor(logger *log.Logger) *ActionExecutor {
	return &ActionExecutor{logger: logger}
}

// ExecutionResult captures the outcome of running an action.
type ExecutionResult struct {
	Delivered string
	Target    string
	Detail    string
}

// Execute runs the action for a matched rule. It is a no-op for store_only.
func (e *ActionExecutor) Execute(rule model.RouteRule, ctx MatchContext, wg *sync.WaitGroup) ExecutionResult {
	switch rule.Action {
	case model.ActionStoreOnly:
		return ExecutionResult{Delivered: model.DeliveredOK, Target: "store", Detail: "stored"}
	case model.ActionLogAlert:
		defer wg.Done()
		e.logger.Printf("[ALERT] device=%s event=%s rule=%s", ctx.DeviceID, ctx.EventType, rule.Name)
		return ExecutionResult{Delivered: model.DeliveredOK, Target: "log", Detail: "alert logged"}
	case model.ActionForwardMock:
		defer wg.Done()
		e.logger.Printf("[FORWARD] device=%s event=%s rule=%s", ctx.DeviceID, ctx.EventType, rule.Name)
		return ExecutionResult{Delivered: model.DeliveredOK, Target: "forwarder:mocked", Detail: "forwarded (mock)"}
	default:
		return ExecutionResult{Delivered: model.DeliveredFailed, Target: "", Detail: "unknown action"}
	}
}
