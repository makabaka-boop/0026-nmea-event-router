package ingest

import (
	"fmt"
	"strconv"
	"strings"
)

// NMEASentence holds a raw NMEA sentence.
type NMEASentence struct {
	Raw string
}

// NewNMEASentence parses and validates the checksum of a NMEA sentence.
func NewNMEASentence(raw string) (*NMEASentence, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("%w: empty sentence", ErrParse)
	}
	s = strings.TrimPrefix(s, "$")
	if s == "" {
		return nil, fmt.Errorf("%w: empty after $", ErrParse)
	}
	starIdx := strings.LastIndex(s, "*")
	if starIdx < 0 || starIdx != len(s)-3 {
		return nil, fmt.Errorf("%w: missing or malformed checksum", ErrChecksum)
	}
	body := s[:starIdx]
	cksumHex := s[starIdx+1:]
	expected, err := strconv.ParseUint(cksumHex, 16, 8)
	if err != nil {
		return nil, fmt.Errorf("%w: bad checksum hex", ErrChecksum)
	}
	var xor byte
	for i := 0; i < len(body); i++ {
		xor ^= body[i]
	}
	if xor != byte(expected) {
		return nil, ErrChecksum
	}
	return &NMEASentence{Raw: raw}, nil
}

// Checksum computes the NMEA checksum for a sentence body (without $ and *hh).
func Checksum(body string) string {
	var xor byte
	for i := 0; i < len(body); i++ {
		xor ^= body[i]
	}
	return fmt.Sprintf("%02X", xor)
}

// Fields returns the comma-separated fields of the sentence body (without checksum).
func (n *NMEASentence) Fields() []string {
	s := strings.TrimSpace(strings.TrimPrefix(n.Raw, "$"))
	if i := strings.LastIndex(s, "*"); i >= 0 {
		s = s[:i]
	}
	return strings.Split(s, ",")
}

// Talker returns the sentence type identifier (e.g. GPRMC, GPGGA).
func (n *NMEASentence) Talker() string {
	f := n.Fields()
	if len(f) == 0 {
		return ""
	}
	id := f[0]
	// Typically 5-6 chars; strip the talker prefix if present (e.g. GP or GN).
	if len(id) >= 5 {
		return id[len(id)-5:]
	}
	return id
}
