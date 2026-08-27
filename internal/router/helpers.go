package router

import "strconv"

// fmtSscan parses a float from a string without importing fmt in hot paths.
func fmtSscan(s string, v *float64) (int, error) {
	f, err := strconv.ParseFloat(stringsTrim(s), 64)
	if err != nil {
		return 0, err
	}
	*v = f
	return 1, nil
}

func stringsTrim(s string) string {
	// minimal whitespace trim
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
