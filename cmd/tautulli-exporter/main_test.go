package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gin "github.com/gin-gonic/gin"

	"tautulli-exporter/internal/config"
)

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		name     string
		level    string
		expected slog.Level
	}{
		{"debug", "debug", slog.LevelDebug},
		{"DEBUG uppercase", "DEBUG", slog.LevelDebug},
		{"debug with spaces", "  debug  ", slog.LevelDebug},
		{"info", "info", slog.LevelInfo},
		{"warn", "warn", slog.LevelWarn},
		{"warning alias", "warning", slog.LevelWarn},
		{"error", "error", slog.LevelError},
		{"unknown falls back to info", "verbose", slog.LevelInfo},
		{"empty falls back to info", "", slog.LevelInfo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseLogLevel(tt.level); got != tt.expected {
				t.Errorf("parseLogLevel(%q) = %v, expected %v", tt.level, got, tt.expected)
			}
		})
	}
}

func TestNewLoggerFiltersByLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := newLogger(&buf, "error", config.LogFormatText)

	logger.Debug("hidden debug message")
	logger.Info("hidden info message")
	logger.Error("visible error message")

	output := buf.String()
	if strings.Contains(output, "hidden") {
		t.Errorf("expected debug/info records to be filtered, got %q", output)
	}
	if !strings.Contains(output, "visible error message") {
		t.Errorf("expected error record in output, got %q", output)
	}
}

func TestNewLoggerJSON(t *testing.T) {
	var buf bytes.Buffer
	logger := newLogger(&buf, "info", config.LogFormatJSON)
	logger.Debug("hidden debug message")
	logger.Info("hello", "answer", 42)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected exactly one JSON record, got %q", buf.String())
	}
	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("expected a JSON record, got %q: %v", lines[0], err)
	}
	if record["level"] != "INFO" || record["msg"] != "hello" || record["answer"] != float64(42) {
		t.Errorf("unexpected JSON record: %v", record)
	}
}

func TestGinModeFor(t *testing.T) {
	if got := ginModeFor("debug"); got != gin.DebugMode {
		t.Errorf("Expected debug mode for LOG_LEVEL=debug, got %q", got)
	}
	for _, level := range []string{"info", "warn", "error", ""} {
		if got := ginModeFor(level); got != gin.ReleaseMode {
			t.Errorf("Expected release mode for LOG_LEVEL=%q, got %q", level, got)
		}
	}
}

func TestRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newRouter(slog.New(slog.DiscardHandler))

	tests := []struct {
		name       string
		path       string
		expectedOK bool
		contains   []string
	}{
		{name: "root", path: "/", expectedOK: true, contains: []string{"tautulli-exporter", "/metrics", "/health"}},
		{name: "health", path: "/health", expectedOK: true, contains: []string{"ok"}},
		{name: "metrics", path: "/metrics", expectedOK: true},
		{name: "unknown path 404", path: "/nope", expectedOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if tt.expectedOK && w.Code != http.StatusOK {
				t.Fatalf("Expected status 200 for %s, got %d", tt.path, w.Code)
			}
			if !tt.expectedOK && w.Code == http.StatusOK {
				t.Fatalf("Expected non-200 status for %s, got %d", tt.path, w.Code)
			}
			for _, want := range tt.contains {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("Expected body of %s to contain %q, got %q", tt.path, want, w.Body.String())
				}
			}
		})
	}
}

func TestRouterSkipsProbesInAccessLog(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(gin.TestMode)

	var buf bytes.Buffer
	router := newRouter(newLogger(&buf, "info", config.LogFormatJSON))
	for _, path := range []string{"/metrics", "/health", "/"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	output := strings.TrimSpace(buf.String())
	if strings.Contains(output, "/metrics") || strings.Contains(output, "/health") {
		t.Errorf("Expected probe paths to be skipped in the access log, got %q", output)
	}

	// The access log follows LOG_FORMAT: one JSON record for "/".
	var record map[string]any
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		t.Fatalf("Expected one JSON access log record, got %q: %v", output, err)
	}
	if record["msg"] != "HTTP request" || record["path"] != "/" || record["method"] != "GET" || record["status"] != float64(200) {
		t.Errorf("Unexpected access log record: %v", record)
	}
}
