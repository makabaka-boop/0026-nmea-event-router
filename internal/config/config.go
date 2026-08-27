package config

import (
	"os"
	"strconv"
)

// Config holds all runtime configuration for the service.
type Config struct {
	HTTPAddr    string
	DBPath      string
	LogLevel    string
	TokenPepper string
}

// Default returns the baseline configuration.
func Default() Config {
	return Config{
		HTTPAddr:    ":8080",
		DBPath:      "data/service.db",
		LogLevel:    "info",
		TokenPepper: "nmea-event-router",
	}
}

// Load reads configuration from environment variables, falling back to defaults.
func Load() Config {
	c := Default()
	if v := os.Getenv("HTTP_ADDR"); v != "" {
		c.HTTPAddr = v
	}
	if v := os.Getenv("DB_PATH"); v != "" {
		c.DBPath = v
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		c.LogLevel = v
	}
	if v := os.Getenv("TOKEN_PEPPER"); v != "" {
		c.TokenPepper = v
	}
	return c
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// MaxPayloadBytes returns the maximum allowed JSON payload size (default 64KB).
func MaxPayloadBytes() int {
	return envInt("MAX_PAYLOAD_BYTES", 64*1024)
}
