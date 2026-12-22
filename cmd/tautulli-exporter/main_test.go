package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tautulli-exporter/internal/config"
	"tautulli-exporter/internal/metrics"
)

// testNow is the fixed clock of the readiness tests.
var testNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// testRouter builds the router with a /ready that always reports a fresh
// successful scrape.
func testRouter(logger *slog.Logger) http.Handler {
	status := func() metrics.ScrapeStatus {
		return metrics.ScrapeStatus{LastScrape: testNow, LastSuccess: testNow}
	}
	return newRouter(logger, readyHandler(status, func() time.Time { return testNow }, time.Minute))
}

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
	router := testRouter(slog.New(slog.DiscardHandler))

	tests := []struct {
		name       string
		path       string
		expectedOK bool
		contains   []string
	}{
		{name: "root", path: "/", expectedOK: true, contains: []string{"tautulli-exporter", "/metrics", "/health"}},
		{name: "health", path: "/health", expectedOK: true, contains: []string{"ok"}},
		{name: "ready", path: "/ready", expectedOK: true, contains: []string{`"status":"ready"`}},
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
	router := testRouter(slog.New(slog.DiscardHandler))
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
	router := testRouter(slog.New(slog.DiscardHandler))
	tests := map[string]string{
		"/":       `{"health_path":"/health","metrics_path":"/metrics","ready_path":"/ready","service":"tautulli-exporter"}`,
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
	router := testRouter(newLogger(&buf, "debug", config.LogFormatText))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))

	output := buf.String()
	if !strings.Contains(output, "level=DEBUG") || !strings.Contains(output, "path=/health") {
		t.Errorf("expected /health in the access log at debug level, got %q", output)
	}
}

func TestRouterSkipsProbesInAccessLog(t *testing.T) {
	var buf bytes.Buffer
	router := testRouter(newLogger(&buf, "info", config.LogFormatJSON))
	for _, path := range []string{"/metrics", "/health", "/ready", "/"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	output := strings.TrimSpace(buf.String())
	if strings.Contains(output, "/metrics") || strings.Contains(output, "/health") || strings.Contains(output, "/ready") {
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

func TestReadyHandler(t *testing.T) {
	const maxAge = 90 * time.Second
	failed := errors.New("failed to make request: connection refused")
	tests := []struct {
		name         string
		status       metrics.ScrapeStatus
		expectedCode int
		expectedBody string
	}{
		{
			name:         "fresh success is ready",
			status:       metrics.ScrapeStatus{LastScrape: testNow.Add(-10 * time.Second), LastSuccess: testNow.Add(-10 * time.Second)},
			expectedCode: http.StatusOK,
			expectedBody: `{"status":"ready","last_scrape":"2026-01-02T03:03:55Z","last_success":"2026-01-02T03:03:55Z"}`,
		},
		{
			name: "failed scrape is not ready",
			status: metrics.ScrapeStatus{
				LastScrape: testNow.Add(-5 * time.Second), LastSuccess: testNow.Add(-35 * time.Second), LastError: failed.Error(),
			},
			expectedCode: http.StatusServiceUnavailable,
			expectedBody: `{"status":"not_ready","last_scrape":"2026-01-02T03:04:00Z","last_success":"2026-01-02T03:03:30Z","error":"failed to make request: connection refused"}`,
		},
		{
			name:         "stale success is not ready",
			status:       metrics.ScrapeStatus{LastScrape: testNow.Add(-2 * time.Minute), LastSuccess: testNow.Add(-2 * time.Minute)},
			expectedCode: http.StatusServiceUnavailable,
			expectedBody: `{"status":"not_ready","last_scrape":"2026-01-02T03:02:05Z","last_success":"2026-01-02T03:02:05Z","error":"last successful scrape is older than 1m30s"}`,
		},
		{
			name:         "no scrape yet is not ready",
			expectedCode: http.StatusServiceUnavailable,
			expectedBody: `{"status":"not_ready","last_scrape":null,"last_success":null,"error":"no scrape of Tautulli completed yet"}`,
		},
		{
			name:         "first scrape failed is not ready",
			status:       metrics.ScrapeStatus{LastScrape: testNow, LastError: failed.Error()},
			expectedCode: http.StatusServiceUnavailable,
			expectedBody: `{"status":"not_ready","last_scrape":"2026-01-02T03:04:05Z","last_success":null,"error":"failed to make request: connection refused"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := readyHandler(func() metrics.ScrapeStatus { return tt.status }, func() time.Time { return testNow }, maxAge)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ready", nil))
			if w.Code != tt.expectedCode {
				t.Errorf("expected status %d, got %d", tt.expectedCode, w.Code)
			}
			if w.Body.String() != tt.expectedBody {
				t.Errorf("expected body %s, got %s", tt.expectedBody, w.Body.String())
			}
		})
	}
}

func TestReadyMaxAge(t *testing.T) {
	if got := readyMaxAge(30*time.Second, 5*time.Second); got != 90*time.Second {
		t.Errorf("expected 3 intervals (1m30s), got %s", got)
	}
	// A timeout longer than two intervals must not make a slow scrape stale
	if got := readyMaxAge(2*time.Second, 10*time.Second); got != 12*time.Second {
		t.Errorf("expected interval + timeout (12s), got %s", got)
	}
}

func TestHealthcheckURL(t *testing.T) {
	tests := []struct {
		host     string
		port     int
		ready    bool
		expected string
	}{
		{"0.0.0.0", 9105, false, "http://127.0.0.1:9105/health"},
		{"", 9105, true, "http://127.0.0.1:9105/ready"},
		{"::", 8080, false, "http://127.0.0.1:8080/health"},
		{"10.0.0.5", 9105, false, "http://10.0.0.5:9105/health"},
		{"::1", 9105, true, "http://[::1]:9105/ready"},
	}
	for _, tt := range tests {
		if got := healthcheckURL(tt.host, tt.port, tt.ready); got != tt.expected {
			t.Errorf("healthcheckURL(%q, %d, %v) = %q, expected %q", tt.host, tt.port, tt.ready, got, tt.expected)
		}
	}
}

func TestProbe(t *testing.T) {
	server := httptest.NewServer(testRouter(slog.New(slog.DiscardHandler)))
	defer server.Close()

	if err := probe(server.URL+"/health", time.Second); err != nil {
		t.Errorf("expected /health to pass, got %v", err)
	}
	if err := probe(server.URL+"/nope", time.Second); err == nil || !strings.Contains(err.Error(), "status 404") {
		t.Errorf("expected a 404 failure, got %v", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer slow.Close()
	if err := probe(slow.URL, 50*time.Millisecond); err == nil {
		t.Error("expected a timeout")
	}
}

func TestRunHealthcheck(t *testing.T) {
	server := httptest.NewServer(testRouter(slog.New(slog.DiscardHandler)))
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LISTEN_HOST", "0.0.0.0")
	t.Setenv("LISTEN_PORT", port)

	var stderr bytes.Buffer
	if code := runHealthcheck(nil, &stderr); code != 0 {
		t.Errorf("expected exit code 0, got %d (%s)", code, stderr.String())
	}
	if code := runHealthcheck([]string{"--ready"}, &stderr); code != 0 {
		t.Errorf("expected exit code 0 with --ready, got %d (%s)", code, stderr.String())
	}
	if code := runHealthcheck([]string{"--nope"}, &stderr); code != 2 {
		t.Errorf("expected exit code 2 on a bad flag, got %d", code)
	}

	server.Close()
	stderr.Reset()
	if code := runHealthcheck(nil, &stderr); code != 1 || !strings.Contains(stderr.String(), "healthcheck failed") {
		t.Errorf("expected exit code 1 once the server is down, got %d (%s)", code, stderr.String())
	}
}

func TestLoggableURLHidesPassword(t *testing.T) {
	for raw, expected := range map[string]string{
		"http://tautulli:8181":           "http://tautulli:8181",
		"http://user:s3cret@tautulli":    "http://user:xxxxx@tautulli",
		"http://user:s3cret%zz@tautulli": "(invalid URL)",
		"user:s3cret@tautulli:8181":      "(invalid URL)", // scheme forgotten
		"http://user:s3cret/x@tautulli":  "(invalid URL)", // unescaped slash
		"http://user:123/x@tautulli":     "(invalid URL)", // same, read as port 123
	} {
		if got := loggableURL(raw); got != expected {
			t.Errorf("loggableURL(%q) = %q, expected %q", raw, got, expected)
		}
	}
}
