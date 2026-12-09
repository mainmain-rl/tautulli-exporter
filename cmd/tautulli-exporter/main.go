package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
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

// newRouter builds the Gin router with all HTTP routes.
func newRouter() *gin.Engine {
	router := gin.Default()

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
	tautulliClient := client.NewTautulliClient(tautulliConfig)

	// Set up Gin HTTP server
	gin.SetMode(ginModeFor(cfg.LogLevel))
	router := newRouter()

	// Handle graceful shutdown: cancelling this context stops the refresh loop
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// Background refresh loop keeps the Prometheus registry up to date
	go metrics.StartAutoRefresh(ctx, tautulliClient, cfg.TautulliRefreshInterval)

	logger.Info("Thanks to use Tautulli Exporter!", "repository", "https://github.com/mainmain-rl/tautulli-exporter")
	logger.Info("Starting tautulli-exporter", "version", cfg.Version)
	logger.Info("Tautulli instance target", "url", cfg.TautulliURL)
	logger.Info("Tautulli refresh interval", "interval", cfg.TautulliRefreshInterval.String())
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
