package router

import (
	"fmt"
	"log"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nmea-event-router/internal/model"
)

type synchronizedLogWriter struct {
	writes  atomic.Int32
	reached chan struct{}
	release chan struct{}
}

func (w *synchronizedLogWriter) Write(p []byte) (int, error) {
	w.writes.Add(1)
	w.reached <- struct{}{}
	<-w.release
	return len(p), nil
}

type executionCallResult struct {
	result ExecutionResult
	err    error
}

func invokeExecute(executor *ActionExecutor, rule model.RouteRule, ctx MatchContext) executionCallResult {
	method := reflect.ValueOf(executor).MethodByName("Execute")
	if !method.IsValid() {
		return executionCallResult{err: fmt.Errorf("ActionExecutor.Execute is unavailable")}
	}

	args := []reflect.Value{reflect.ValueOf(rule), reflect.ValueOf(ctx)}
	switch method.Type().NumIn() {
	case 2:
	case 3:
		args = append(args, reflect.ValueOf(&sync.WaitGroup{}))
	default:
		return executionCallResult{err: fmt.Errorf("unexpected Execute parameter count %d", method.Type().NumIn())}
	}

	values := method.Call(args)
	if len(values) != 1 {
		return executionCallResult{err: fmt.Errorf("unexpected Execute result count %d", len(values))}
	}
	result, ok := values[0].Interface().(ExecutionResult)
	if !ok {
		return executionCallResult{err: fmt.Errorf("unexpected Execute result type %T", values[0].Interface())}
	}
	return executionCallResult{result: result}
}

func nmeaSentence(payload string) string {
	var checksum byte
	for i := 0; i < len(payload); i++ {
		checksum ^= payload[i]
	}
	return fmt.Sprintf("$%s*%02X", payload, checksum)
}

func TestBoundaryLatitudeForwardConcurrentExecutionDoesNotPanic(t *testing.T) {
	const concurrentCalls = 2

	writer := &synchronizedLogWriter{
		reached: make(chan struct{}, concurrentCalls),
		release: make(chan struct{}),
	}
	start := make(chan struct{})
	results := make(chan executionCallResult, concurrentCalls)

	rule := model.RouteRule{
		Name:   "forward-valid-boundary-position",
		Action: model.ActionForwardMock,
	}
	ctx := NewMatchContext("seed-device", "position", map[string]string{
		"latitude": "90.000000",
		"raw_nmea": nmeaSentence("GPRMC,120000.00,A,9000.000,N,00000.000,E,0.0,0.0,270826,,,A"),
	})

	for i := 0; i < concurrentCalls; i++ {
		executor := NewActionExecutor(log.New(writer, "", 0))
		go func() {
			<-start
			results <- invokeExecute(executor, rule, ctx)
		}()
	}
	close(start)

	for i := 0; i < concurrentCalls; i++ {
		select {
		case <-writer.reached:
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d of %d concurrent forward actions reached the log boundary", writer.writes.Load(), concurrentCalls)
		}
	}
	if got := writer.writes.Load(); got != concurrentCalls {
		t.Fatalf("log write calls = %d, want %d", got, concurrentCalls)
	}
	close(writer.release)

	for i := 0; i < concurrentCalls; i++ {
		select {
		case call := <-results:
			if call.err != nil {
				t.Fatal(call.err)
			}
			if call.result.Delivered != model.DeliveredOK {
				t.Errorf("delivered = %q, want %q", call.result.Delivered, model.DeliveredOK)
			}
			if call.result.Target != "forwarder:mocked" {
				t.Errorf("target = %q, want forwarder:mocked", call.result.Target)
			}
			if call.result.Detail != "forwarded (mock)" {
				t.Errorf("detail = %q, want forwarded (mock)", call.result.Detail)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d of %d concurrent forward actions completed", i, concurrentCalls)
		}
	}
}
