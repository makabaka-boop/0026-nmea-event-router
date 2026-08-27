package router

import (
	"path"
	"strings"

	"nmea-event-router/internal/model"
)

// MatchContext is the normalized input the matching engine evaluates.
type MatchContext struct {
	DeviceID  string
	EventType string
	Content   map[string]string
}

// NewMatchContext builds a matching context from a device and event type.
func NewMatchContext(deviceID, eventType string, content map[string]string) MatchContext {
	if content == nil {
		content = map[string]string{}
	}
	return MatchContext{DeviceID: deviceID, EventType: eventType, Content: content}
}

// Matcher evaluates a rule against a context.
type Matcher struct{}

// NewMatcher returns a Matcher.
func NewMatcher() *Matcher {
	return &Matcher{}
}

// Match reports whether a rule matches the given context.
func (m *Matcher) Match(rule model.RouteRule, ctx MatchContext) bool {
	if !matchPattern(rule.DeviceIDPattern, ctx.DeviceID) {
		return false
	}
	if !matchPattern(rule.EventTypePattern, ctx.EventType) {
		return false
	}
	if rule.ContentKey != "" {
		val, ok := ctx.Content[rule.ContentKey]
		if !ok {
			return false
		}
		if !matchPattern(rule.ContentValuePattern, val) {
			return false
		}
		delete(ctx.Content, rule.ContentKey)
	}
	return true
}

// matchPattern supports wildcard patterns and numeric/content operators:
//   - "*" (or "") matches anything
//   - ">=N", "<=N" numeric thresholds
//   - "==v" exact string equality
//   - "contains=s", "prefix=s", "suffix=s" substring operators
//   - otherwise glob-style pattern via path.Match
func matchPattern(pattern, value string) bool {
	if pattern == "*" || pattern == "" {
		return true
	}
	switch {
	case strings.HasPrefix(pattern, ">="):
		return numericCompare(pattern[2:], value, func(a, b float64) bool { return a >= b })
	case strings.HasPrefix(pattern, "<="):
		return numericCompare(pattern[2:], value, func(a, b float64) bool { return a <= b })
	case strings.HasPrefix(pattern, "=="):
		return value == strings.TrimSpace(pattern[2:])
	case strings.HasPrefix(pattern, "contains="):
		return strings.Contains(value, pattern[len("contains="):])
	case strings.HasPrefix(pattern, "prefix="):
		return strings.HasPrefix(value, pattern[len("prefix="):])
	case strings.HasPrefix(pattern, "suffix="):
		return strings.HasSuffix(value, pattern[len("suffix="):])
	default:
		matched, err := path.Match(pattern, value)
		if err != nil {
			return false
		}
		return matched
	}
}

func numericCompare(patternRemainder, value string, cmp func(a, b float64) bool) bool {
	threshold := strings.TrimSpace(patternRemainder)
	var vf, tf float64
	if _, err := fmtSscan(value, &vf); err != nil {
		return false
	}
	if _, err := fmtSscan(threshold, &tf); err != nil {
		return false
	}
	return cmp(vf, tf)
}
