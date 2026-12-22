package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the application configuration
type Config struct {
	TautulliURL             string
	TautulliAPIKey          string
	TautulliBasePath        string
	TautulliTimeout         time.Duration
	TautulliVerifySSL       bool
	TautulliCAFile          string // PEM CAs trusted for Tautulli, on top of the system pool
	TautulliRefreshInterval time.Duration
	// TautulliLibraryRefreshInterval is the poll interval of get_libraries.
	TautulliLibraryRefreshInterval time.Duration
	// HiddenSessionLabels lists tautulli_session_bandwidth_kbps labels whose
	// value is blanked (e.g. ip_address, title) for privacy or cardinality.
	HiddenSessionLabels []string
	ListenHost          string
	ListenPort          int
	LogLevel            string
	LogFormat           string // LogFormatText or LogFormatJSON
	Version             string
	// Warnings lists invalid environment values that were replaced by their
	// default. They are returned rather than logged because the logger is
	// configured from this very config.
	Warnings []string
}

// LoadConfig loads configuration from environment variables
func LoadConfig(version string) Config {
	l := &loader{}
	return Config{
		TautulliURL:                    strings.TrimRight(strings.TrimSpace(getEnv("TAUTULLI_URL", "http://127.0.0.1:8181")), "/"),
		TautulliAPIKey:                 strings.TrimSpace(getEnv("TAUTULLI_APIKEY", "")),
		TautulliBasePath:               normalizeBasePath(getEnv("TAUTULLI_BASE_PATH", "")),
		TautulliTimeout:                l.duration("TAUTULLI_TIMEOUT", 5*time.Second),
		TautulliVerifySSL:              l.boolean("TAUTULLI_VERIFY_SSL", true),
		TautulliCAFile:                 strings.TrimSpace(getEnv("TAUTULLI_CA_FILE", "")),
		TautulliRefreshInterval:        l.duration("TAUTULLI_REFRESH_INTERVAL", 30*time.Second),
		TautulliLibraryRefreshInterval: l.duration("TAUTULLI_LIBRARY_REFRESH_INTERVAL", 10*time.Minute),
		HiddenSessionLabels:            getEnvAsList("TAUTULLI_HIDE_SESSION_LABELS"),
		ListenHost:                     getEnv("LISTEN_HOST", "0.0.0.0"),
		ListenPort:                     l.port("LISTEN_PORT", 9105),
		LogLevel:                       getEnv("LOG_LEVEL", "info"),
		LogFormat:                      l.logFormat("LOG_FORMAT"),
		Version:                        version,
		Warnings:                       l.warnings,
	}
}

// loader parses typed environment values and records the invalid ones.
type loader struct {
	warnings []string
}

func (l *loader) warn(key, value string, defaultValue any, expected string) {
	l.warnings = append(l.warnings,
		fmt.Sprintf("invalid %s=%q (expected %s), using default %v", key, value, expected, defaultValue))
}

// duration accepts a number of seconds ("5") or a Go duration ("5s", "1m30s").
// Zero, negative or unparsable values fall back to the default.
func (l *loader) duration(key string, defaultValue time.Duration) time.Duration {
	raw := strings.TrimSpace(getEnv(key, ""))
	if raw == "" {
		return defaultValue
	}

	var d time.Duration
	if seconds, err := strconv.Atoi(raw); err == nil {
		d = time.Duration(seconds) * time.Second
	} else if parsed, err := time.ParseDuration(raw); err == nil {
		d = parsed
	} else {
		l.warn(key, raw, defaultValue, `seconds or a duration such as "5s"`)
		return defaultValue
	}

	if d <= 0 {
		l.warn(key, raw, defaultValue, "a positive duration")
		return defaultValue
	}
	return d
}

// boolean accepts true/false, 1/0, yes/no and on/off (any case). Anything else
// falls back to the default, so a typo never silently disables a safe default
// such as TLS verification.
func (l *loader) boolean(key string, defaultValue bool) bool {
	raw := strings.ToLower(strings.TrimSpace(getEnv(key, "")))
	switch raw {
	case "":
		return defaultValue
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		l.warn(key, raw, defaultValue, "true or false")
		return defaultValue
	}
}

// Log formats accepted by LOG_FORMAT.
const (
	LogFormatText = "text"
	LogFormatJSON = "json"
)

// logFormat accepts "text" or "json" (any case); anything else falls back to
// text.
func (l *loader) logFormat(key string) string {
	raw := strings.ToLower(strings.TrimSpace(getEnv(key, "")))
	switch raw {
	case "":
		return LogFormatText
	case LogFormatText, LogFormatJSON:
		return raw
	default:
		l.warn(key, raw, LogFormatText, "text or json")
		return LogFormatText
	}
}

// port accepts an integer between 1 and 65535.
func (l *loader) port(key string, defaultValue int) int {
	raw := strings.TrimSpace(getEnv(key, ""))
	if raw == "" {
		return defaultValue
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > 65535 {
		l.warn(key, raw, defaultValue, "a port between 1 and 65535")
		return defaultValue
	}
	return value
}

// normalizeBasePath returns "" or a path with one leading slash and no trailing
// one, ready to be appended to TautulliURL.
func normalizeBasePath(raw string) string {
	path := strings.Trim(strings.TrimSpace(raw), "/")
	if path == "" {
		return ""
	}
	return "/" + path
}

// Helper functions for environment variables
func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

// getEnvAsList splits a comma-separated value, trimming spaces and dropping
// empty items.
func getEnvAsList(key string) []string {
	var items []string
	for _, item := range strings.Split(getEnv(key, ""), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}
