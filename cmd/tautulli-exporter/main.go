package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	gin "github.com/gin-gonic/gin"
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

// newLogger builds a slog logger writing text logs to stderr, filtered by
// the requested level.
func newLogger(level string) *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: parseLogLevel(level),
	}))
}

// ginModeFor maps LOG_LEVEL to the closest gin mode: debug enables gin's
// debug mode (verbose route logging), anything else uses release mode.
func ginModeFor(level string) string {
	if parseLogLevel(level) == slog.LevelDebug {
		return gin.DebugMode
	}
	return gin.ReleaseMode
}

// HealthCheckHandler handles health checks
func HealthCheckHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"version": Version,
	})
}

// RootHandler handles root requests
func RootHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"service":      "tautulli-exporter",
		"metrics_path": "/metrics",
		"health_path":  "/health",
	})
}

// probePaths are hit by Prometheus and health probes every few seconds; they
// are left out of the access log unless gin runs in debug mode.
var probePaths = []string{"/metrics", "/health"}

// newRouter builds the Gin router with all HTTP routes.
func newRouter() *gin.Engine {
	router := gin.New()

	loggerConfig := gin.LoggerConfig{}
	if gin.Mode() != gin.DebugMode {
		loggerConfig.SkipPaths = probePaths
	}
	router.Use(gin.LoggerWithConfig(loggerConfig), gin.Recovery())

	// Metrics endpoint: serves the latest values cached by the auto-refresh loop
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// Health endpoint
	router.GET("/health", HealthCheckHandler)

	// Root endpoint
	router.GET("/", RootHandler)

	return router
}

func main() {
	// Load configuration
	cfg := config.LoadConfig(Version)

	// Structured logging, filtered by LOG_LEVEL
	logger := newLogger(cfg.LogLevel)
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

	// Set up Gin HTTP server
	gin.SetMode(ginModeFor(cfg.LogLevel))
	router := newRouter()

	// Handle graceful shutdown: cancelling this context stops the refresh loop
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// tautulli_exporter_build_info{version, goversion, revision}
	metrics.SetBuildInfo(cfg.Version)

	// Background refresh loop keeps the Prometheus registry up to date
	go metrics.StartAutoRefresh(ctx, tautulliClient, cfg.TautulliRefreshInterval)

	logger.Info("Thanks to use Tautulli Exporter!", "repository", "https://github.com/mainmain-rl/tautulli-exporter")
	logger.Info("Starting tautulli-exporter", "version", cfg.Version)
	logger.Info("Tautulli instance target", "url", cfg.TautulliURL)
	logger.Info("Tautulli refresh interval", "interval", cfg.TautulliRefreshInterval.String())
	if len(hiddenLabels) > 0 {
		logger.Info("Hidden session labels", "labels", hiddenLabels)
	}
	logger.Info("HTTP server listening", "host", cfg.ListenHost, "port", cfg.ListenPort)

	// Start server in goroutine
	server := &http.Server{Addr: fmt.Sprintf("%s:%d", cfg.ListenHost, cfg.ListenPort), Handler: router}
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
