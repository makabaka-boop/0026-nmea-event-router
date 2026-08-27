package store

import (
	"fmt"
	"testing"
)

func TestGetRawMessageByRequestIDDoesNotReusePreviousRequest(t *testing.T) {
	db, err := Open("file:rawmessage-request-isolation?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open in-memory store: %v", err)
	}
	defer db.Close()

	repo := NewRepository(db)

	type messageWant struct {
		requestID        string
		deviceID         string
		protocol         string
		rawPayload       string
		processingStatus string
	}
	type routeWant struct {
		eventID   string
		ruleID    string
		matched   bool
		action    string
		target    string
		delivered string
		detail    string
	}

	first := messageWant{
		requestID:        "req-first-device",
		deviceID:         "device-alpha",
		protocol:         "nmea0183",
		rawPayload:       "$GPGGA,FIRST*00",
		processingStatus: "routed",
	}
	second := messageWant{
		requestID:        "req-second-device",
		deviceID:         "device-bravo",
		protocol:         "nmea2000",
		rawPayload:       "SECOND-CAN-FRAME",
		processingStatus: "partially_routed",
	}
	firstRoutes := []routeWant{
		{eventID: "101", ruleID: "201", matched: true, action: "webhook", target: "https://first.invalid/events", delivered: "delivered", detail: "first-device-route"},
	}
	secondRoutes := []routeWant{
		{eventID: "102", ruleID: "202", matched: true, action: "mqtt", target: "devices/bravo", delivered: "delivered", detail: "second-device-primary-route"},
		{eventID: "102", ruleID: "203", matched: true, action: "archive", target: "audit/bravo", delivered: "pending", detail: "second-device-audit-route"},
	}

	insertMessage := func(w messageWant, routes []routeWant) int64 {
		t.Helper()
		result, err := db.Exec(`
			INSERT INTO raw_messages
				(request_id, device_id, protocol, raw_payload, processing_status, error_code, received_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			w.requestID, w.deviceID, w.protocol, w.rawPayload, w.processingStatus, "", "2026-08-27T08:00:00Z")
		if err != nil {
			t.Fatalf("insert raw message %q: %v", w.requestID, err)
		}
		rawID, err := result.LastInsertId()
		if err != nil {
			t.Fatalf("read inserted raw message id for %q: %v", w.requestID, err)
		}
		if rawID <= 0 {
			t.Fatalf("insert raw message %q returned invalid id %d", w.requestID, rawID)
		}
		for _, route := range routes {
			if _, err := db.Exec(`
				INSERT INTO route_results
					(raw_message_id, event_id, rule_id, matched, action, target, delivered, detail, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				rawID, route.eventID, route.ruleID, route.matched, route.action, route.target,
				route.delivered, route.detail, "2026-08-27T08:00:01Z"); err != nil {
				t.Fatalf("insert route result for %q: %v", w.requestID, err)
			}
		}
		return rawID
	}

	firstID := insertMessage(first, firstRoutes)
	secondID := insertMessage(second, secondRoutes)
	if first.requestID == second.requestID || firstID == secondID {
		t.Fatalf("test setup did not create two distinct messages: request IDs %q/%q, row IDs %d/%d", first.requestID, second.requestID, firstID, secondID)
	}

	assertLookup := func(w messageWant, wantID int64, wantRoutes []routeWant) {
		t.Helper()
		got, err := repo.GetRawMessageByRequestID(w.requestID)
		if err != nil {
			t.Fatalf("GetRawMessageByRequestID(%q): %v", w.requestID, err)
		}
		if got == nil {
			t.Fatalf("GetRawMessageByRequestID(%q) returned nil without an error", w.requestID)
		}
		if got.ID != wantID || got.RequestID != w.requestID || got.DeviceID != w.deviceID ||
			got.Protocol != w.protocol || got.RawPayload != w.rawPayload || got.ProcessingStatus != w.processingStatus {
			t.Fatalf("lookup for %q returned another event: got id=%d request_id=%q device_id=%q protocol=%q raw_payload=%q processing_status=%q; want id=%d request_id=%q device_id=%q protocol=%q raw_payload=%q processing_status=%q",
				w.requestID, got.ID, got.RequestID, got.DeviceID, got.Protocol, got.RawPayload, got.ProcessingStatus,
				wantID, w.requestID, w.deviceID, w.protocol, w.rawPayload, w.processingStatus)
		}

		gotRoutes, err := repo.ListRouteResultsByMessage(got.ID)
		if err != nil {
			t.Fatalf("ListRouteResultsByMessage(%d) for %q: %v", got.ID, w.requestID, err)
		}
		if len(gotRoutes) != len(wantRoutes) {
			t.Fatalf("route results for %q came from another event: got %d routes %+v; want %d routes %+v", w.requestID, len(gotRoutes), gotRoutes, len(wantRoutes), wantRoutes)
		}
		for i, want := range wantRoutes {
			gotRoute := gotRoutes[i]
			if gotRoute.RawMessageID != wantID || fmt.Sprint(gotRoute.EventID) != want.eventID ||
				fmt.Sprint(gotRoute.RuleID) != want.ruleID || gotRoute.Matched != want.matched ||
				gotRoute.Action != want.action || gotRoute.Target != want.target ||
				gotRoute.Delivered != want.delivered || gotRoute.Detail != want.detail {
				t.Fatalf("route result %d for %q came from another event: got %+v; want raw_message_id=%d event_id=%s rule_id=%s matched=%t action=%q target=%q delivered=%q detail=%q",
					i, w.requestID, gotRoute, wantID, want.eventID, want.ruleID, want.matched,
					want.action, want.target, want.delivered, want.detail)
			}
		}
	}

	assertLookup(first, firstID, firstRoutes)
	assertLookup(second, secondID, secondRoutes)
}
