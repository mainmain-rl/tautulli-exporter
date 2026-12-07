package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	gin "github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"tautulli-exporter/internal/client"
	"tautulli-exporter/internal/config"
	"tautulli-exporter/internal/metrics"
)

var Version string = "2.0.1"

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

func main() {
	// Load configuration
	cfg := config.LoadConfig(Version)

	// Validate required configuration
	if cfg.TautulliAPIKey == "" {
		log.Fatal("TAUTULLI_APIKEY environment variable is required")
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
	gin.SetMode(gin.ReleaseMode)
	router := gin.Default()

	// Metrics endpoint: serves the latest values cached by the auto-refresh loop
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// Health endpoint
	router.GET("/health", HealthCheckHandler)

	// Root endpoint
	router.GET("/", RootHandler)

	// Handle graceful shutdown: cancelling this context stops the refresh loop
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// Background refresh loop keeps the Prometheus registry up to date
	go metrics.StartAutoRefresh(ctx, tautulliClient, cfg.TautulliRefreshInterval)

	log.Print("Thanks to use Tautulli Exporter ! (https://github.com/mainmain-rl/tautulli-exporter)")
	log.Printf("Starting tautulli-exporter: %s", cfg.Version)
	log.Printf("Tautulli instance target: %s", cfg.TautulliURL)
	log.Printf("Tautulli refresh interval: %s", cfg.TautulliRefreshInterval)
	log.Printf("HTTP server listening on port: %d", cfg.ListenPort)

	// Start server in goroutine
	server := &http.Server{Addr: fmt.Sprintf("%s:%d", cfg.ListenHost, cfg.ListenPort), Handler: router}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down server...")

	// Create shutdown context with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Shutdown the server
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}

	log.Println("tautulli-exporter shut down cleanly")
}
