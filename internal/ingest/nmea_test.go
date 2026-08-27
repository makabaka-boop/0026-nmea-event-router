package ingest

import (
	"testing"
)

func checksumSentence(t *testing.T, body string) string {
	t.Helper()
	c := Checksum(body)
	return "$" + body + "*" + c
}

func TestNMEAChecksumValid(t *testing.T) {
	body := "GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W"
	sentence := checksumSentence(t, body)
	if _, err := NewNMEASentence(sentence); err != nil {
		t.Fatalf("expected valid checksum, got %v", err)
	}
}

func TestNMEAChecksumTampered(t *testing.T) {
	body := "GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W"
	sentence := checksumSentence(t, body)
	// Tamper with a field.
	tampered := sentence[:10] + "1" + sentence[11:]
	_, err := NewNMEASentence(tampered)
	if err != ErrChecksum {
		t.Fatalf("expected ErrChecksum, got %v", err)
	}
}

func TestParseRMC(t *testing.T) {
	body := "GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W"
	sentence := checksumSentence(t, body)
	n, err := NewNMEASentence(sentence)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := n.Parse()
	if err != nil {
		t.Fatal(err)
	}
	if pos.Latitude < 48 || pos.Latitude > 49 {
		t.Fatalf("unexpected latitude %v", pos.Latitude)
	}
	if pos.Longitude < 11 || pos.Longitude > 12 {
		t.Fatalf("unexpected longitude %v", pos.Longitude)
	}
	if pos.SpeedKn < 22 || pos.SpeedKn > 23 {
		t.Fatalf("unexpected speed %v", pos.SpeedKn)
	}
	if pos.Course < 84 || pos.Course > 85 {
		t.Fatalf("unexpected course %v", pos.Course)
	}
	if pos.Status != "A" {
		t.Fatalf("unexpected status %v", pos.Status)
	}
}

func TestParseGGA(t *testing.T) {
	body := "GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,"
	sentence := checksumSentence(t, body)
	n, err := NewNMEASentence(sentence)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := n.Parse()
	if err != nil {
		t.Fatal(err)
	}
	if pos.Latitude < 48 || pos.Latitude > 49 {
		t.Fatalf("unexpected latitude %v", pos.Latitude)
	}
	if pos.Status != "A" {
		t.Fatalf("unexpected status %v", pos.Status)
	}
}

func TestCoordinateBoundaries(t *testing.T) {
	cases := []struct {
		name string
		lat  float64
		lon  float64
		ok   bool
	}{
		{"valid", 90, 180, true},
		{"min", -90, -180, true},
		{"lat high", 90.1, 0, false},
		{"lat low", -90.1, 0, false},
		{"lon high", 0, 180.1, false},
		{"lon low", 0, -180.1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateCoordinateRange(c.lat, c.lon)
			if c.ok && err != nil {
				t.Fatalf("expected ok, got %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestValidateEventID(t *testing.T) {
	if err := ValidateEventID("evt_1"); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if err := ValidateEventID(""); err == nil {
		t.Fatal("expected error for empty")
	}
	long := make([]byte, 129)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidateEventID(string(long)); err == nil {
		t.Fatal("expected error for too-long event_id")
	}
}

func TestValidateToken(t *testing.T) {
	if err := ValidateToken("1234567890123456"); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if err := ValidateToken("short"); err == nil {
		t.Fatal("expected error for short token")
	}
}
