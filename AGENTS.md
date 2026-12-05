# Tautulli Exporter — Agent Instructions

This document guides AI agents working on the tautulli-exporter codebase.

## What this repo does

A lightweight Go-based Prometheus exporter for Tautulli (Plex monitoring). It:
1. Calls Tautulli's `/api/v2?cmd=get_activity` API periodically
2. Scrapes streaming session data (count, bandwidth by type)
3. Exposes everything as Prometheus metrics on `/metrics`

**Expected load:** Single instance, one Tautulli server. Not multi-tenant or high-concurrency.

## Architecture

```
┌─────────────────┐     ┌──────────────────────┐     ┌─────────────┐
│   Tautulli API  │────▶│    metrics.Refresh    │─────▶│ Prometheus  │
│   (HTTP GET)    │     │                      │     │   Registry   │
└─────────────────┘     └──────────────────────┘     └─────────────┘
                              │
                              ▼
                    ┌──────────────────┐
                    │  HTTP Handler    │
                    │  /metrics        │
                    └──────────────────┘
```

### Components

| Package | Responsibility |
|---------|---------------|
| `internal/client` | HTTP client to Tautulli API, parses activity JSON |
| `internal/metrics` | Prometheus metric definitions + refresh logic |
| `cmd/tautulli-exporter` | HTTP server, graceful shutdown |

## API Contract (Tautulli)

**Endpoint:** `{TAUTULLI_URL}/{TAUTULLI_BASE_PATH}/api/v2?apikey={TAUTULLI_APIKEY}&cmd=get_activity`

**Response shape:**
```json
{
  "response": {
    "result": "success",
    "data": {
      "stream_count": 2,
      "sessions": [
        {
          "session_key": 123,
          "user": "alice",
          "state": "playing",
          "bandwidth": 250.5,
          ...
        }
      ]
    }
  }
}
```

**Error handling:** If `result != "success"`, return error with the API message.

## Metrics

| Name | Type | Description |
|------|------|-------------|
| `tautulli_up` | gauge | 1 if last scrape succeeded, 0 otherwise |
| `tautulli_stream_count` | gauge | Total active streams |
| `tautulli_bandwidth_*_kbps` | gauge | Bandwidth by type (total/LAN/WAN) |
| `tautulli_scrape_duration_seconds` | histogram | Time per scrape |
| `tautulli_scrape_errors_total` | counter | Failed scrapes |
| `tautulli_session_bandwidth_kbps` | gauge_vec | Per-session bandwidth (10 label strings) |

## Configuration

All via environment variables:

| Variable | Default | Required? |
|----------|---------|-----------|
| `TAUTULLI_APIKEY` | — | **Yes** |
| `TAUTULLI_URL` | `http://127.0.0.1:8181` | No |
| `TAUTULLI_BASE_PATH` | `` (empty) | No |
| `TAUTULLI_TIMEOUT` | 5s | No |
| `TAUTULLI_VERIFY_SSL` | true | No |
| `LISTEN_HOST` | `0.0.0.0` | No |
| `LISTEN_PORT` | 9105 | No |

## Key Functions & Callers

### `client.NewTautulliClient(config)`
- Creates HTTP client with custom transport (no keep-alives)
- **Caller:** `main()` constructs config, then client

### `client.GetActivity(ctx)`
- Makes authenticated GET request to Tautulli API
- Returns `*TautulliActivity` or error
- **Caller:** `metrics.RefreshMetrics()`

### `metrics.RefreshMetrics(client)`
- Calls `client.GetActivity()`
- Updates all Prometheus gauges
- Resets session bandwidth gauge vector before updating
- **Caller:** `metrics.MetricsHandler()` → HTTP `/metrics` handler

### `main()`
- Loads config from env vars
- Validates `TAUTULLI_APIKEY` (required)
- Sets up Gin router with `/`, `/health`, `/metrics`
- Starts HTTP server in goroutine
- Waits for SIGINT/SIGTERM, then graceful shutdown (5s timeout)

## Testing Patterns

### Client tests (`internal/client/*_test.go`)
- `TestNewTautulliClient`: validates config passthrough
- `TestGetActivitySuccess`: mock server returns 200 + JSON
- `TestGetActivityError`: mock server returns `"result": "error"`
- `TestGetActivityTimeout`: context deadline exceeded

### Metrics tests (`internal/metrics/*_test.go`)
- `TestAsFloat64`: type conversion (nil, int, float64, string)
- `TestAsInt`: type conversion
- `TestNormalizeTranscodeDecision`: maps Tautulli strings to stable labels
- `TestSessionTitle`: builds "Series - Episode" or full title
- `TestSessionLabels`: extracts labels from session

**Note:** Tests use Allure framework (`allure.Wrap`).

## Prometheus Client Usage

```go
import "github.com/prometheus/client_golang/prometheus"

// Gauge: single value
gauge := prometheus.NewGauge(prometheus.GaugeOpts{
    Name: "tautulli_stream_count",
    Help: "Total number of active streams.",
})

// GaugeVec: labeled values (one series per label combo)
gaugeVec := prometheus.NewGaugeVec(prometheus.GaugeOpts{
    Name: "tautulli_session_bandwidth_kbps",
}, []string{"session_key", "user", ...})

// Register once at init()
prometheus.MustRegister(gauge)
prometheus.MustRegister(gaugeVec)

// Update: gauge.Set(value) or gaugeVec.With(labels).Set(value)
```

## Deployment

### Docker
```bash
docker run -p 9105:9105 \
  -e TAUTULLI_APIKEY=... \
  ghcr.io/mainmain-rl/tautulli-exporter:latest
```

### Kubernetes (sidecar)
- Port 9105 for Prometheus to scrape
- Health probe: `GET /health` on port 9105

## Gotchas

1. **SSL verification:** If Tautulli uses self-signed certs, set `TAUTULLI_VERIFY_SSL=false`.
2. **Base path:** Some Tautulli instances use `/app` or similar; configure via `TAUTULLI_BASE_PATH`.
3. **Session bandwidth reset:** `RefreshMetrics` resets the gauge vector before updating—critical for correctness.
4. **Graceful shutdown:** Server has 5s timeout to stop; if Tautulli doesn't respond, scrape errors accumulate.
5. **No auth in metrics handler:** The `/metrics` endpoint doesn't require API key; only `GetActivity` does.

## File Structure

```
cmd/tautulli-exporter/main.go          # HTTP server entrypoint
internal/client/client.go             # Tautulli API client
internal/client/client_test.go        # Client tests
internal/metrics/metrics.go           # Prometheus metrics + refresh logic
internal/metrics/metrics_test.go      # Metric helper tests
grafana-dashboard.json                # Grafana dashboard (optional)
.github/workflows/*.yaml              # CI: pre-commit, allure, build/push
```

## How to Extend

- **New metric:** Add definition in `metrics.go`, register in `init()`, update `RefreshMetrics`.
- **New API endpoint:** Add route in `main()` (Gin router).
- **New scrape command:** Modify `client.GetActivity` URL params, parse new response fields.

## How to Debug

1. Check `/health` endpoint for service status.
2. Check `/metrics` for latest scrape (look at `tautulli_scrape_duration_seconds`, `tautulli_up`).
3. Review logs for "Failed to fetch activity from Tautulli".
4. Verify env vars (especially `TAUTULLI_APIKEY`).
