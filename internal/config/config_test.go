package config

import (
	"os"
	"strings"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func withAllure(t *testing.T, test func(*testing.T)) {
	allure.Wrap(t, func(a *allure.Context) {
		test(a.T())
	})
}

func TestLoadConfigDefaults(t *testing.T) {
	withAllure(t, testLoadConfigDefaults)
}

func testLoadConfigDefaults(t *testing.T) {
	// Clear the environment so defaults apply (t.Setenv restores it afterwards).
	for _, key := range []string{
		"TAUTULLI_URL", "TAUTULLI_APIKEY", "TAUTULLI_BASE_PATH",
		"TAUTULLI_TIMEOUT", "TAUTULLI_VERIFY_SSL", "TAUTULLI_CA_FILE", "TAUTULLI_REFRESH_INTERVAL", "TAUTULLI_LIBRARY_REFRESH_INTERVAL",
		"LISTEN_HOST", "LISTEN_PORT", "LOG_LEVEL", "TAUTULLI_HIDE_SESSION_LABELS",
		"LOG_FORMAT",
	} {
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("failed to unset %s: %v", key, err)
		}
	}

	cfg := LoadConfig("test")

	if cfg.TautulliURL != "http://127.0.0.1:8181" {
		t.Errorf("Expected default TautulliURL, got %q", cfg.TautulliURL)
	}
	if cfg.TautulliAPIKey != "" {
		t.Errorf("Expected empty API key, got %q", cfg.TautulliAPIKey)
	}
	if cfg.TautulliTimeout != 5*time.Second {
		t.Errorf("Expected 5s timeout, got %v", cfg.TautulliTimeout)
	}
	if !cfg.TautulliVerifySSL {
		t.Error("Expected SSL verification enabled by default")
	}
	if cfg.TautulliRefreshInterval != 30*time.Second {
		t.Errorf("Expected 30s refresh interval, got %v", cfg.TautulliRefreshInterval)
	}
	if cfg.TautulliLibraryRefreshInterval != 10*time.Minute {
		t.Errorf("Expected 10m library refresh interval, got %v", cfg.TautulliLibraryRefreshInterval)
	}
	if cfg.ListenHost != "0.0.0.0" {
		t.Errorf("Expected default listen host, got %q", cfg.ListenHost)
	}
	if cfg.ListenPort != 9105 {
		t.Errorf("Expected 9105 listen port, got %d", cfg.ListenPort)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("Expected info log level, got %q", cfg.LogLevel)
	}
	if cfg.LogFormat != LogFormatText {
		t.Errorf("Expected text log format, got %q", cfg.LogFormat)
	}
	if cfg.Version != "test" {
		t.Errorf("Expected version 'test', got %q", cfg.Version)
	}
	if len(cfg.HiddenSessionLabels) != 0 {
		t.Errorf("Expected no hidden session labels, got %v", cfg.HiddenSessionLabels)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("Expected no warnings, got %v", cfg.Warnings)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	withAllure(t, testLoadConfigOverrides)
}

func testLoadConfigOverrides(t *testing.T) {
	t.Setenv("TAUTULLI_URL", "http://tautulli.example:8181")
	t.Setenv("TAUTULLI_APIKEY", "secret")
	t.Setenv("TAUTULLI_BASE_PATH", "/plex")
	t.Setenv("TAUTULLI_TIMEOUT", "10")
	t.Setenv("TAUTULLI_VERIFY_SSL", "false")
	t.Setenv("TAUTULLI_CA_FILE", " /certs/ca.pem ")
	t.Setenv("TAUTULLI_REFRESH_INTERVAL", "60")
	t.Setenv("TAUTULLI_LIBRARY_REFRESH_INTERVAL", "1h")
	t.Setenv("LISTEN_HOST", "127.0.0.1")
	t.Setenv("LISTEN_PORT", "19105")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("LOG_FORMAT", " JSON ")
	t.Setenv("TAUTULLI_HIDE_SESSION_LABELS", " ip_address, ,title ")

	cfg := LoadConfig("test")

	if cfg.TautulliURL != "http://tautulli.example:8181" {
		t.Errorf("Expected overridden URL, got %q", cfg.TautulliURL)
	}
	if cfg.TautulliAPIKey != "secret" {
		t.Errorf("Expected overridden API key, got %q", cfg.TautulliAPIKey)
	}
	if cfg.TautulliBasePath != "/plex" {
		t.Errorf("Expected overridden base path, got %q", cfg.TautulliBasePath)
	}
	if cfg.TautulliTimeout != 10*time.Second {
		t.Errorf("Expected 10s timeout, got %v", cfg.TautulliTimeout)
	}
	if cfg.TautulliVerifySSL {
		t.Error("Expected SSL verification disabled")
	}
	if cfg.TautulliCAFile != "/certs/ca.pem" {
		t.Errorf("Expected trimmed CA file path, got %q", cfg.TautulliCAFile)
	}
	if cfg.TautulliRefreshInterval != 60*time.Second {
		t.Errorf("Expected 60s refresh interval, got %v", cfg.TautulliRefreshInterval)
	}
	if cfg.TautulliLibraryRefreshInterval != time.Hour {
		t.Errorf("Expected 1h library refresh interval, got %v", cfg.TautulliLibraryRefreshInterval)
	}
	if cfg.ListenHost != "127.0.0.1" {
		t.Errorf("Expected overridden listen host, got %q", cfg.ListenHost)
	}
	if cfg.ListenPort != 19105 {
		t.Errorf("Expected 19105 listen port, got %d", cfg.ListenPort)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("Expected debug log level, got %q", cfg.LogLevel)
	}
	if cfg.LogFormat != LogFormatJSON {
		t.Errorf("Expected json log format, got %q", cfg.LogFormat)
	}
	if strings.Join(cfg.HiddenSessionLabels, ",") != "ip_address,title" {
		t.Errorf("Expected hidden labels [ip_address title], got %v", cfg.HiddenSessionLabels)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("Expected no warnings, got %v", cfg.Warnings)
	}
}

func TestLoadConfigInvalidNumbers(t *testing.T) {
	withAllure(t, testLoadConfigInvalidNumbers)
}

func testLoadConfigInvalidNumbers(t *testing.T) {
	t.Setenv("TAUTULLI_TIMEOUT", "not-a-number")
	t.Setenv("LISTEN_PORT", "not-a-number")

	cfg := LoadConfig("test")

	if cfg.TautulliTimeout != 5*time.Second {
		t.Errorf("Expected fallback timeout of 5s, got %v", cfg.TautulliTimeout)
	}
	if cfg.ListenPort != 9105 {
		t.Errorf("Expected fallback port 9105, got %d", cfg.ListenPort)
	}
	if len(cfg.Warnings) != 2 {
		t.Errorf("Expected 2 warnings, got %v", cfg.Warnings)
	}
}

func TestLoadConfigDurations(t *testing.T) {
	withAllure(t, testLoadConfigDurations)
}

func testLoadConfigDurations(t *testing.T) {
	tests := []struct {
		value    string
		expected time.Duration
		warns    bool
	}{
		{"10", 10 * time.Second, false},
		{"5s", 5 * time.Second, false},
		{"1m30s", 90 * time.Second, false},
		{"500ms", 500 * time.Millisecond, false},
		{"0", 5 * time.Second, true},
		{"-3", 5 * time.Second, true},
		{"-1s", 5 * time.Second, true},
		{"soon", 5 * time.Second, true},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("TAUTULLI_TIMEOUT", tt.value)
			cfg := LoadConfig("test")
			if cfg.TautulliTimeout != tt.expected {
				t.Errorf("TAUTULLI_TIMEOUT=%q: expected %v, got %v", tt.value, tt.expected, cfg.TautulliTimeout)
			}
			if got := len(cfg.Warnings) > 0; got != tt.warns {
				t.Errorf("TAUTULLI_TIMEOUT=%q: expected warning=%v, got %v", tt.value, tt.warns, cfg.Warnings)
			}
		})
	}
}

func TestLoadConfigInvalidPort(t *testing.T) {
	withAllure(t, testLoadConfigInvalidPort)
}

func testLoadConfigInvalidPort(t *testing.T) {
	for _, value := range []string{"0", "70000", "-1"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("LISTEN_PORT", value)
			cfg := LoadConfig("test")
			if cfg.ListenPort != 9105 || len(cfg.Warnings) != 1 {
				t.Errorf("LISTEN_PORT=%q: expected fallback 9105 with a warning, got %d %v", value, cfg.ListenPort, cfg.Warnings)
			}
		})
	}
}

func TestLoadConfigInvalidLogFormat(t *testing.T) {
	withAllure(t, testLoadConfigInvalidLogFormat)
}

func testLoadConfigInvalidLogFormat(t *testing.T) {
	t.Setenv("LOG_FORMAT", "yaml")
	cfg := LoadConfig("test")
	if cfg.LogFormat != LogFormatText || len(cfg.Warnings) != 1 {
		t.Errorf("LOG_FORMAT=yaml: expected fallback to text with a warning, got %q %v", cfg.LogFormat, cfg.Warnings)
	}
}

func TestLoaderBoolean(t *testing.T) {
	withAllure(t, testLoaderBoolean)
}

func testLoaderBoolean(t *testing.T) {
	tests := []struct {
		name         string
		value        string
		defaultValue bool
		expected     bool
	}{
		{"true", "true", false, true},
		{"TRUE uppercase", "TRUE", false, true},
		{"1", "1", false, true},
		{"yes", "yes", false, true},
		{"on", "On", false, true},
		{"false", "false", true, false},
		{"0", "0", true, false},
		{"no", "no", true, false},
		{"off", "OFF", true, false},
		{"garbage keeps the default (true)", "maybe", true, true},
		{"garbage keeps the default (false)", "maybe", false, false},
		{"empty falls back to default", "", true, true},
		{"empty false default", "", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TEST_BOOL", tt.value)
			l := &loader{}
			if got := l.boolean("TEST_BOOL", tt.defaultValue); got != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, got)
			}
			if strings.HasPrefix(tt.name, "garbage") && len(l.warnings) != 1 {
				t.Errorf("Expected a warning for %q, got %v", tt.value, l.warnings)
			}
		})
	}
}

func TestLoadConfigNormalizesConnectionSettings(t *testing.T) {
	withAllure(t, testLoadConfigNormalizesConnectionSettings)
}

func testLoadConfigNormalizesConnectionSettings(t *testing.T) {
	t.Setenv("TAUTULLI_URL", " http://tautulli:8181// \n")
	t.Setenv("TAUTULLI_APIKEY", " secret\n")

	for raw, expected := range map[string]string{
		"": "", "/": "", " \n": "",
		"tautulli": "/tautulli", "/tautulli": "/tautulli", " //tautulli/ \n": "/tautulli", "a/b/": "/a/b",
	} {
		t.Setenv("TAUTULLI_BASE_PATH", raw)
		cfg := LoadConfig("test")
		if cfg.TautulliBasePath != expected {
			t.Errorf("base path %q: expected %q, got %q", raw, expected, cfg.TautulliBasePath)
		}
		if cfg.TautulliURL != "http://tautulli:8181" {
			t.Errorf("expected a trimmed URL, got %q", cfg.TautulliURL)
		}
		if cfg.TautulliAPIKey != "secret" {
			t.Errorf("expected a trimmed API key, got %q", cfg.TautulliAPIKey)
		}
	}
}
