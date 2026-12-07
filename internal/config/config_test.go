package config

import (
	"os"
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
		"TAUTULLI_TIMEOUT", "TAUTULLI_VERIFY_SSL", "TAUTULLI_REFRESH_INTERVAL",
		"LISTEN_HOST", "LISTEN_PORT", "LOG_LEVEL",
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
	if cfg.ListenHost != "0.0.0.0" {
		t.Errorf("Expected default listen host, got %q", cfg.ListenHost)
	}
	if cfg.ListenPort != 9105 {
		t.Errorf("Expected 9105 listen port, got %d", cfg.ListenPort)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("Expected info log level, got %q", cfg.LogLevel)
	}
	if cfg.Version != "test" {
		t.Errorf("Expected version 'test', got %q", cfg.Version)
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
	t.Setenv("TAUTULLI_REFRESH_INTERVAL", "60")
	t.Setenv("LISTEN_HOST", "127.0.0.1")
	t.Setenv("LISTEN_PORT", "19105")
	t.Setenv("LOG_LEVEL", "debug")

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
	if cfg.TautulliRefreshInterval != 60*time.Second {
		t.Errorf("Expected 60s refresh interval, got %v", cfg.TautulliRefreshInterval)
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
}

func TestGetEnvAsBool(t *testing.T) {
	withAllure(t, testGetEnvAsBool)
}

func testGetEnvAsBool(t *testing.T) {
	tests := []struct {
		name         string
		value        string
		defaultValue bool
		expected     bool
	}{
		{"true", "true", false, true},
		{"TRUE uppercase", "TRUE", false, true},
		{"1", "1", false, true},
		{"false", "false", true, false},
		{"garbage is false", "maybe", true, false},
		{"empty falls back to default", "", true, true},
		{"empty false default", "", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TEST_BOOL", tt.value)
			if got := getEnvAsBool("TEST_BOOL", tt.defaultValue); got != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, got)
			}
		})
	}
}
