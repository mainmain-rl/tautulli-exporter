package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gin "github.com/gin-gonic/gin"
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
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: parseLogLevel("error"),
	}))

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
	router := newRouter()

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
	previous := gin.DefaultWriter
	gin.DefaultWriter = &buf
	defer func() { gin.DefaultWriter = previous }()

	router := newRouter()
	for _, path := range []string{"/metrics", "/health", "/"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	output := buf.String()
	if strings.Contains(output, "/metrics") || strings.Contains(output, "/health") {
		t.Errorf("Expected probe paths to be skipped in the access log, got %q", output)
	}
	if !strings.Contains(output, `"/"`) {
		t.Errorf("Expected the root request in the access log, got %q", output)
	}
}
