package ingest

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Position is the parsed, validated output of an NMEA fix sentence.
type Position struct {
	Latitude  float64
	Longitude float64
	FixTime   time.Time
	SpeedKn   float64
	Course    float64
	Status    string
}

// Parse fixes the sentence type and delegates to the appropriate parser.
func (n *NMEASentence) Parse() (*Position, error) {
	switch n.Talker() {
	case "GPRMC", "GNRMC":
		return n.parseRMC()
	case "GPGGA", "GNGGA":
		return n.parseGGA()
	case "GPVTG", "GNVTG":
		return n.parseVTG()
	case "GPGLL", "GNGLL":
		return n.parseGLL()
	case "GPZDA", "GNZDA":
		return n.parseZDA()
	default:
		return nil, fmt.Errorf("%w: unsupported sentence %q", ErrParse, n.Talker())
	}
}

func parseLatLon(latRaw, latHemi, lonRaw, lonHemi string) (float64, float64, error) {
	lat, err := parseCoord(latRaw, latHemi, "N", "S")
	if err != nil {
		return 0, 0, err
	}
	if err := ValidateLatitude(lat); err != nil {
		return 0, 0, ErrCoordinate
	}
	lon, err := parseCoord(lonRaw, lonHemi, "E", "W")
	if err != nil {
		return 0, 0, err
	}
	if err := ValidateLongitude(lon); err != nil {
		return 0, 0, ErrCoordinate
	}
	return lat, lon, nil
}

func parseCoord(raw, hemi, posHemi, negHemi string) (float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%w: empty coordinate", ErrParse)
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: bad coordinate %q", ErrParse, raw)
	}
	// NMEA lat/lon ddmm.mmmm or dddmm.mmmm
	deg := math.Floor(v / 100)
	min := v - deg*100
	dec := deg + min/60
	switch hemi {
	case posHemi:
		return dec, nil
	case negHemi:
		return -dec, nil
	default:
		return 0, fmt.Errorf("%w: bad hemisphere %q", ErrParse, hemi)
	}
}

func (n *NMEASentence) parseRMC() (*Position, error) {
	f := n.Fields()
	if len(f) < 10 {
		return nil, fmt.Errorf("%w: RMC needs at least 10 fields", ErrParse)
	}
	// $GPRMC,hhmmss.sss,A,ddmm.mmmm,N,dddmm.mmmm,E,speed,course,date,...
	fixTime, err := parseTimeDate(f[1], f[9])
	if err != nil {
		return nil, err
	}
	status := f[2]
	lat, lon, err := parseLatLon(f[3], f[4], f[5], f[6])
	if err != nil {
		return nil, err
	}
	speed, _ := strconv.ParseFloat(strings.TrimSpace(f[7]), 64)
	course, _ := strconv.ParseFloat(strings.TrimSpace(f[8]), 64)
	return &Position{Latitude: lat, Longitude: lon, FixTime: fixTime, SpeedKn: speed, Course: course, Status: status}, nil
}

func (n *NMEASentence) parseGGA() (*Position, error) {
	f := n.Fields()
	if len(f) < 10 {
		return nil, fmt.Errorf("%w: GGA needs at least 10 fields", ErrParse)
	}
	// $GPGGA,hhmmss.sss,ddmm.mmmm,N,dddmm.mmmm,E,quality,numSat,hdop,alt,...
	t, err := parseTimeDate(f[1], "")
	if err != nil {
		return nil, fmt.Errorf("%w: bad GGA time %q", ErrParse, f[1])
	}
	lat, lon, err := parseLatLon(f[2], f[3], f[4], f[5])
	if err != nil {
		return nil, err
	}
	status := "A"
	if f[6] == "0" {
		status = "V"
	}
	return &Position{Latitude: lat, Longitude: lon, FixTime: t, Status: status}, nil
}

func parseTimeDate(timeRaw, dateRaw string) (time.Time, error) {
	timeRaw = strings.TrimSpace(timeRaw)
	dateRaw = strings.TrimSpace(dateRaw)
	if len(timeRaw) < 6 {
		return time.Time{}, fmt.Errorf("%w: bad time %q", ErrParse, timeRaw)
	}
	hh, err := strconv.Atoi(timeRaw[0:2])
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: bad time hour", ErrParse)
	}
	mm, err := strconv.Atoi(timeRaw[2:4])
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: bad time minute", ErrParse)
	}
	ss, err := strconv.ParseFloat(timeRaw[4:], 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: bad time second", ErrParse)
	}
	year, month, day := time.Now().UTC().Date()
	if len(dateRaw) >= 6 {
		d, err := strconv.Atoi(dateRaw[0:2])
		if err == nil {
			day = d
		}
		m, err := strconv.Atoi(dateRaw[2:4])
		if err == nil {
			month = time.Month(m)
		}
		y, err := strconv.Atoi(dateRaw[4:6])
		if err == nil {
			year = 2000 + y
		}
	}
	sec := int(ss)
	nsec := int((ss - float64(sec)) * 1e9)
	return time.Date(year, month, day, hh, mm, sec, nsec, time.UTC), nil
}

// parseVTG parses $GPVTG ground speed and course over ground.
func (n *NMEASentence) parseVTG() (*Position, error) {
	f := n.Fields()
	if len(f) < 9 {
		return nil, fmt.Errorf("%w: VTG needs at least 9 fields", ErrParse)
	}
	course, _ := strconv.ParseFloat(strings.TrimSpace(f[1]), 64)
	speedKn, _ := strconv.ParseFloat(strings.TrimSpace(f[5]), 64)
	status := "A"
	if strings.TrimSpace(f[9]) == "N" || strings.TrimSpace(f[9]) == "V" {
		status = strings.TrimSpace(f[9])
	}
	return &Position{Latitude: 0, Longitude: 0, SpeedKn: speedKn, Course: course, Status: status, FixTime: time.Now().UTC()}, nil
}

// parseGLL parses $GPGLL geographic position without time.
func (n *NMEASentence) parseGLL() (*Position, error) {
	f := n.Fields()
	if len(f) < 7 {
		return nil, fmt.Errorf("%w: GLL needs at least 7 fields", ErrParse)
	}
	lat, lon, err := parseLatLon(f[1], f[2], f[3], f[4])
	if err != nil {
		return nil, err
	}
	status := "A"
	if len(f) >= 7 {
		status = strings.TrimSpace(f[6])
	}
	return &Position{Latitude: lat, Longitude: lon, Status: status, FixTime: time.Now().UTC()}, nil
}

// parseZDA parses $GPZDA date and time only.
func (n *NMEASentence) parseZDA() (*Position, error) {
	f := n.Fields()
	if len(f) < 6 {
		return nil, fmt.Errorf("%w: ZDA needs at least 6 fields", ErrParse)
	}
	t, err := time.Parse("150405.000", strings.TrimSpace(f[1]))
	if err != nil {
		return nil, fmt.Errorf("%w: bad ZDA time %q", ErrParse, f[1])
	}
	day, _ := strconv.Atoi(strings.TrimSpace(f[2]))
	month, _ := strconv.Atoi(strings.TrimSpace(f[3]))
	year, _ := strconv.Atoi(strings.TrimSpace(f[4]))
	if year >= 100 && year < 1000 {
		year += 1900
	} else if year < 100 {
		year += 2000
	}
	if day == 0 || month == 0 {
		now := time.Now().UTC()
		day, month, year = now.Day(), int(now.Month()), now.Year()
	}
	fix := time.Date(year, time.Month(month), day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	return &Position{FixTime: fix, Status: "A"}, nil
}

// ContentMap returns a string map of the position's fields for routing.
func (p *Position) ContentMap() map[string]string {
	return map[string]string{
		"latitude":  fmt.Sprintf("%.6f", p.Latitude),
		"longitude": fmt.Sprintf("%.6f", p.Longitude),
		"speed_kn":  fmt.Sprintf("%.2f", p.SpeedKn),
		"course":    fmt.Sprintf("%.2f", p.Course),
		"status":    p.Status,
	}
}
