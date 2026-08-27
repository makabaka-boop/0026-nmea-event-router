package router

import (
	"testing"

	"nmea-event-router/internal/model"
)

func TestMatchPatternWildcard(t *testing.T) {
	if !matchPattern("*", "anything") {
		t.Fatal("expected wildcard match")
	}
	if matchPattern("foo", "bar") {
		t.Fatal("expected no match")
	}
}

func TestMatchPatternNumeric(t *testing.T) {
	if !matchPattern(">=90", "90.000000") {
		t.Fatal("expected >=90 match")
	}
	if matchPattern(">=90", "89.999999") {
		t.Fatal("expected no match for < 90")
	}
}

func TestMatcherDeviceEvent(t *testing.T) {
	m := NewMatcher()
	rule := model.RouteRule{DeviceIDPattern: "dev-*", EventTypePattern: "ignition_on"}
	ctx := NewMatchContext("dev-1", "ignition_on", nil)
	if !m.Match(rule, ctx) {
		t.Fatal("expected match")
	}
	ctx2 := NewMatchContext("other", "ignition_on", nil)
	if m.Match(rule, ctx2) {
		t.Fatal("expected no match on device")
	}
}

func TestMatcherContentKey(t *testing.T) {
	m := NewMatcher()
	rule := model.RouteRule{
		DeviceIDPattern:     "*",
		EventTypePattern:    "position",
		ContentKey:          "latitude",
		ContentValuePattern: ">=90",
	}
	ctx := NewMatchContext("dev-1", "position", map[string]string{"latitude": "90.000000"})
	if !m.Match(rule, ctx) {
		t.Fatal("expected content match")
	}
	ctx2 := NewMatchContext("dev-1", "position", map[string]string{"latitude": "10.0"})
	if m.Match(rule, ctx2) {
		t.Fatal("expected no content match")
	}
}

func TestContentExtractorFlatten(t *testing.T) {
	e := NewContentExtractor()
	src := map[string]interface{}{
		"ignition": true,
		"speed":    42.5,
		"meta":     map[string]interface{}{"city": "beijing"},
		"tags":     []interface{}{"a", "b"},
	}
	out := e.Flatten(src)
	if out["ignition"] != "true" {
		t.Fatalf("unexpected ignition %q", out["ignition"])
	}
	if out["meta.city"] != "beijing" {
		t.Fatalf("unexpected meta.city %q", out["meta.city"])
	}
	if out["tags.count"] != "2" {
		t.Fatalf("unexpected tags.count %q", out["tags.count"])
	}
}
