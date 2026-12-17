package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func TestRoutes(t *testing.T) {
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
		{name: "unknown nested path 404", path: "/health/nope", expectedOK: false},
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

func TestRouterMethods(t *testing.T) {
	router := newRouter(slog.New(slog.DiscardHandler))
	tests := []struct {
		method, path string
		expected     int
	}{
		{http.MethodHead, "/health", http.StatusOK},
		{http.MethodPost, "/health", http.StatusMethodNotAllowed},
		{http.MethodPost, "/nope", http.StatusNotFound},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		if w.Code != tt.expected {
			t.Errorf("%s %s: expected %d, got %d", tt.method, tt.path, tt.expected, w.Code)
		}
	}
}

func TestJSONResponses(t *testing.T) {
	router := newRouter(slog.New(slog.DiscardHandler))
	tests := map[string]string{
		"/":       `{"health_path":"/health","metrics_path":"/metrics","service":"tautulli-exporter"}`,
		"/health": `{"status":"ok","version":"` + Version + `"}`,
	}
	for path, expected := range tests {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("%s: unexpected Content-Type %q", path, got)
		}
		if w.Body.String() != expected {
			t.Errorf("%s: expected body %s, got %s", path, expected, w.Body.String())
		}
	}
}

func TestRecoverPanics(t *testing.T) {
	var buf bytes.Buffer
	logger := newLogger(&buf, "info", config.LogFormatJSON)
	handler := accessLog(logger, recoverPanics(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 after a panic, got %d", w.Code)
	}
	output := buf.String()
	if !strings.Contains(output, "Panic while serving HTTP request") || !strings.Contains(output, `"panic":"boom"`) {
		t.Errorf("expected the panic to be logged, got %q", output)
	}
	if !strings.Contains(output, `"status":500`) {
		t.Errorf("expected the access log to record status 500, got %q", output)
	}
}

func TestAccessLogProbesAtDebugLevel(t *testing.T) {
	var buf bytes.Buffer
	router := newRouter(newLogger(&buf, "debug", config.LogFormatText))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))

	output := buf.String()
	if !strings.Contains(output, "level=DEBUG") || !strings.Contains(output, "path=/health") {
		t.Errorf("expected /health in the access log at debug level, got %q", output)
	}
}

func TestRouterSkipsProbesInAccessLog(t *testing.T) {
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
