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

func TestMatcherSameEventContentRemainsAvailableToEveryRule(t *testing.T) {
	m := NewMatcher()
	rules := []model.RouteRule{
		{
			DeviceIDPattern:     "*",
			EventTypePattern:    "position",
			ContentKey:          "latitude",
			ContentValuePattern: ">=90",
		},
		{
			DeviceIDPattern:     "dev-*",
			EventTypePattern:    "position",
			ContentKey:          "latitude",
			ContentValuePattern: "<=100",
		},
	}

	for i, rule := range rules {
		ctx := NewMatchContext("dev-1", "position", map[string]string{"latitude": "95"})
		if !m.Match(rule, ctx) {
			t.Fatalf("rule %d should match when evaluated independently", i+1)
		}
	}

	eventContent := map[string]string{"latitude": "95", "source": "gps"}
	ctx := NewMatchContext("dev-1", "position", eventContent)
	matched := make([]bool, len(rules))
	for i, rule := range rules {
		matched[i] = m.Match(rule, ctx)
	}

	for i, got := range matched {
		if !got {
			t.Errorf("rule %d matched = false, want true for the same event", i+1)
		}
	}
	if got, ok := eventContent["latitude"]; !ok || got != "95" {
		t.Errorf("caller event content latitude = %q, present = %t; want %q, true after all rule evaluations", got, ok, "95")
	}
	if got := eventContent["source"]; got != "gps" {
		t.Errorf("unrelated caller event content source = %q, want %q", got, "gps")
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
