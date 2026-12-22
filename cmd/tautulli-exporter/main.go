package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"tautulli-exporter/internal/client"
	"tautulli-exporter/internal/config"
	"tautulli-exporter/internal/metrics"
)

// Version is the application version. It is overridden at build time via
// -ldflags "-X main.Version=<version>" (see Dockerfile); the default is a
// placeholder for local/dev builds and is never bumped by hand.
var Version string = "dev"

// parseLogLevel maps a LOG_LEVEL string (debug, info, warn, error) to a
// slog.Level. Unknown or empty values fall back to info.
func parseLogLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// newLogger builds a slog logger writing to w, filtered by the requested
// level, in JSON when format is "json" and in logfmt-style text otherwise.
func newLogger(w io.Writer, level, format string) *slog.Logger {
	options := &slog.HandlerOptions{Level: parseLogLevel(level)}
	if format == config.LogFormatJSON {
		return slog.New(slog.NewJSONHandler(w, options))
	}
	return slog.New(slog.NewTextHandler(w, options))
}

// statusRecorder captures the status code written by a handler for the
// access log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// probePaths are hit by Prometheus and health probes every few seconds; their
// requests are logged at debug level so they only show up with LOG_LEVEL=debug.
var probePaths = []string{"/metrics", "/health", "/ready"}

// accessLog logs each HTTP request through logger, so the access log follows
// LOG_LEVEL and LOG_FORMAT like every other log line.
func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)

		level := slog.LevelInfo
		if slices.Contains(probePaths, r.URL.Path) {
			level = slog.LevelDebug
		}
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		logger.Log(r.Context(), level, "HTTP request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"latency", time.Since(start).String(),
			"client_ip", clientIP(r),
		)
	})
}

// clientIP returns the host part of the peer address. Proxy headers such as
// X-Forwarded-For are deliberately ignored: they can be forged by any client.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// recoverPanics turns a panicking handler into a 500 response and an error
// log instead of an aborted connection.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				if err == http.ErrAbortHandler { //nolint:errorlint // sentinel re-panicked as is
					panic(err)
				}
				logger.Error("Panic while serving HTTP request",
					"method", r.Method, "path", r.URL.Path, "panic", fmt.Sprint(err),
					"stack", string(debug.Stack()))
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// writeJSON writes body as a JSON response with the given status.
func writeJSON(w http.ResponseWriter, status int, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// HealthCheckHandler handles health checks
func HealthCheckHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": Version,
	})
}

// RootHandler handles root requests
func RootHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service":      "tautulli-exporter",
		"metrics_path": "/metrics",
		"health_path":  "/health",
		"ready_path":   "/ready",
	})
}

// readyMaxAge is how old the last successful scrape may be for /ready to
// answer 200: three refresh intervals, and never less than one interval plus
// the API timeout, so a single slow scrape does not flip readiness.
func readyMaxAge(interval, timeout time.Duration) time.Duration {
	return max(3*interval, interval+timeout)
}

// readyResponse is the body of /ready. Timestamps are null until the first
// scrape (or success).
type readyResponse struct {
	Status      string     `json:"status"`
	LastScrape  *time.Time `json:"last_scrape"`
	LastSuccess *time.Time `json:"last_success"`
	Error       string     `json:"error,omitempty"`
}

// readyHandler answers 200 when the last scrape of Tautulli succeeded and is
// younger than maxAge, 503 otherwise (no scrape yet, failed or stale scrape).
// status and now are injected for tests.
func readyHandler(status func() metrics.ScrapeStatus, now func() time.Time, maxAge time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		s := status()
		body := readyResponse{
			Status:      "ready",
			LastScrape:  timeOrNil(s.LastScrape),
			LastSuccess: timeOrNil(s.LastSuccess),
			Error:       s.LastError,
		}
		code := http.StatusOK
		if !s.Ready(now(), maxAge) {
			body.Status = "not_ready"
			code = http.StatusServiceUnavailable
			switch {
			case body.Error != "":
			case s.LastScrape.IsZero():
				body.Error = "no scrape of Tautulli completed yet"
			default:
				body.Error = fmt.Sprintf("last successful scrape is older than %s", maxAge)
			}
		}
		writeJSON(w, code, body)
	}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	t = t.UTC().Truncate(time.Second)
	return &t
}

// newRouter builds the HTTP handler with all routes; requests are logged
// through logger. ready serves /ready (see readyHandler). GET routes also
// answer HEAD; unknown paths get a 404 and other methods a 405.
func newRouter(logger *slog.Logger, ready http.Handler) http.Handler {
	mux := http.NewServeMux()

	// Metrics endpoint: serves the latest values cached by the auto-refresh loop
	mux.Handle("GET /metrics", promhttp.Handler())

	// Liveness: the process is up
	mux.HandleFunc("GET /health", HealthCheckHandler)

	// Readiness: the last scrape of Tautulli succeeded recently
	mux.Handle("GET /ready", ready)

	// Root endpoint ({$} matches "/" only, not every path)
	mux.HandleFunc("GET /{$}", RootHandler)

	return accessLog(logger, recoverPanics(logger, mux))
}

// healthcheckTimeout bounds the whole healthcheck request.
const healthcheckTimeout = 3 * time.Second

// healthcheckURL is the URL the healthcheck subcommand probes: /health on the
// exporter's own port, or /ready with ready set. A wildcard (or empty)
// LISTEN_HOST is reached through the loopback address.
func healthcheckURL(listenHost string, listenPort int, ready bool) string {
	host := listenHost
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	path := "/health"
	if ready {
		path = "/ready"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(listenPort)) + path
}

// runHealthcheck implements "tautulli-exporter healthcheck [--ready]", used by
// the Docker HEALTHCHECK since the distroless image has no shell, curl or
// wget. It returns the process exit code: 0 on a 200 answer, 1 otherwise.
func runHealthcheck(args []string, stderr io.Writer) int {
	ready := false
	for _, arg := range args {
		switch arg {
		case "--ready", "-ready":
			ready = true
		default:
			_, _ = fmt.Fprintf(stderr, "usage: tautulli-exporter healthcheck [--ready]\n")
			return 2
		}
	}

	// Only LISTEN_HOST and LISTEN_PORT are used: config warnings are not
	// repeated on every probe.
	cfg := config.LoadConfig(Version)
	target := healthcheckURL(cfg.ListenHost, cfg.ListenPort, ready)
	if err := probe(target, healthcheckTimeout); err != nil {
		_, _ = fmt.Fprintf(stderr, "healthcheck failed: %v\n", err)
		return 1
	}
	return 0
}

// probe GETs target and fails unless it answers 200 within timeout.
func probe(target string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	// The exporter is local: never go through an HTTP(S)_PROXY from the environment
	httpClient := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", target, resp.StatusCode)
	}
	return nil
}

// loggableURL masks the password of a URL. An invalid URL is not returned at
// all, since there is no reliable way to find a password in it.
func loggableURL(raw string) string {
	u, err := url.Parse(raw)
	// An "@" outside the credentials: "user:123/x@host" parses as host "user", port 123
	if err != nil || u.Host == "" || (u.User == nil && strings.Contains(raw, "@")) {
		return "(invalid URL)"
	}
	return u.Redacted()
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck(os.Args[2:], os.Stderr))
	}

	// Load configuration
	cfg := config.LoadConfig(Version)

	// Structured logging, filtered by LOG_LEVEL, formatted by LOG_FORMAT
	logger := newLogger(os.Stderr, cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	for _, warning := range cfg.Warnings {
		logger.Warn("Invalid configuration value", "detail", warning)
	}

	// Validate required configuration
	if cfg.TautulliAPIKey == "" {
		logger.Error("TAUTULLI_APIKEY environment variable is required")
		os.Exit(1)
	}

	// Create Tautulli client
	tautulliConfig := client.Config{
		TautulliURL:       cfg.TautulliURL,
		TautulliAPIKey:    cfg.TautulliAPIKey,
		TautulliBasePath:  cfg.TautulliBasePath,
		TautulliTimeout:   cfg.TautulliTimeout,
		TautulliVerifySSL: cfg.TautulliVerifySSL,
	}
	switch {
	case !cfg.TautulliVerifySSL:
		logger.Warn("TLS verification of Tautulli is disabled (TAUTULLI_VERIFY_SSL=false); " +
			"prefer TAUTULLI_CA_FILE to trust a self-signed certificate")
		if cfg.TautulliCAFile != "" {
			logger.Warn("TAUTULLI_CA_FILE is ignored because TAUTULLI_VERIFY_SSL=false")
		}
	case cfg.TautulliCAFile != "":
		rootCAs, err := client.LoadCAPool(cfg.TautulliCAFile)
		if err != nil {
			logger.Error("Invalid TAUTULLI_CA_FILE", "path", cfg.TautulliCAFile, "error", err)
			os.Exit(1)
		}
		tautulliConfig.TautulliRootCAs = rootCAs
		logger.Info("Trusting extra CA certificates for Tautulli", "path", cfg.TautulliCAFile)
	}
	tautulliClient := client.NewTautulliClient(tautulliConfig)

	ignoredLabels := metrics.SetHiddenSessionLabels(cfg.HiddenSessionLabels)
	if len(ignoredLabels) > 0 {
		logger.Warn("Ignoring unknown or non-hideable session labels in TAUTULLI_HIDE_SESSION_LABELS",
			"ignored", ignoredLabels, "hideable", metrics.SessionLabelNames[1:])
	}
	hiddenLabels := slices.DeleteFunc(slices.Clone(cfg.HiddenSessionLabels), func(name string) bool {
		return slices.Contains(ignoredLabels, name)
	})

	// HTTP routes
	maxAge := readyMaxAge(cfg.TautulliRefreshInterval, cfg.TautulliTimeout)
	router := newRouter(logger, readyHandler(metrics.LastScrapeStatus, time.Now, maxAge))

	// Handle graceful shutdown: cancelling this context stops the refresh loop
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// tautulli_exporter_build_info{version, goversion, revision}
	metrics.SetBuildInfo(cfg.Version)

	// Background refresh loop keeps the Prometheus registry up to date
	go metrics.StartAutoRefresh(ctx, tautulliClient, cfg.TautulliRefreshInterval)
	go metrics.StartLibraryRefresh(ctx, tautulliClient, cfg.TautulliLibraryRefreshInterval)

	logger.Info("Thanks to use Tautulli Exporter!", "repository", "https://github.com/mainmain-rl/tautulli-exporter")
	logger.Info("Starting tautulli-exporter", "version", cfg.Version)
	logger.Info("Tautulli instance target", "url", loggableURL(cfg.TautulliURL))
	logger.Info("Tautulli refresh interval", "interval", cfg.TautulliRefreshInterval.String(),
		"library_interval", cfg.TautulliLibraryRefreshInterval.String())
	if len(hiddenLabels) > 0 {
		logger.Info("Hidden session labels", "labels", hiddenLabels)
	}
	logger.Info("HTTP server listening", "host", cfg.ListenHost, "port", cfg.ListenPort)

	// Start server in goroutine
	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.ListenHost, strconv.Itoa(cfg.ListenPort)),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("Shutting down server...")

	// Create shutdown context with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Shutdown the server
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Warn("Server shutdown error", "error", err)
	}

	logger.Info("tautulli-exporter shut down cleanly")
}
