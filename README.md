# Tautulli Exporter (Go Version)

![alt text](images/tautulli_exporter_logo.png)

[![Pre-commit Checks](https://github.com/mainmain-rl/tautulli-exporter/actions/workflows/pre-commit.yaml/badge.svg)](https://github.com/mainmain-rl/tautulli-exporter/actions/workflows/pre-commit.yaml)[![Tag release](https://github.com/mainmain-rl/tautulli-exporter/actions/workflows/build_and_push_tag.yaml/badge.svg)](https://github.com/mainmain-rl/tautulli-exporter/actions/workflows/build_and_push_tag.yaml)[![Dev release](https://github.com/mainmain-rl/tautulli-exporter/actions/workflows/build_and_push_dev.yaml/badge.svg)](https://github.com/mainmain-rl/tautulli-exporter/actions/workflows/build_and_push_dev.yaml)

A Prometheus exporter for [Tautulli](https://tautulli.com/) written in Go. It calls Tautulli's API and exposes current Plex streaming activity (stream counts by type, bandwidth usage, `get_activity`), the Plex server status (`server_status`) and library sizes (`get_libraries`) as Prometheus metrics.

## Features

- **Lightweight**: Written in Go for minimal resource usage
- **Fast**: Efficient HTTP client and Prometheus metrics handling
- **Container-friendly**: Easy to deploy in Docker/Kubernetes
- **Health checks**: `/health` (liveness: the process is up) and `/ready` (readiness: the last scrape of Tautulli succeeded recently)
- **Environment-based configuration**: All settings via environment variables
- **Grafana Dashboard**: A functional [Grafana Dashboard](grafana-dashboard.json)

## Metrics Exposed

| Metric | Type | Description |
|---|---|---|
| `tautulli_up` | gauge | 1 if the last scrape of the Tautulli API succeeded, 0 otherwise |
| `tautulli_exporter_build_info` | gauge | Always 1, labeled with the exporter `version`, `goversion` and `revision` |
| `tautulli_stream_count` | gauge | Total number of active streams |
| `tautulli_stream_count_transcode` | gauge | Streams currently being transcoded |
| `tautulli_stream_count_direct_play` | gauge | Streams in direct play |
| `tautulli_stream_count_direct_stream` | gauge | Streams in direct stream (remux) |
| `tautulli_bandwidth_total_kbps` | gauge | Total bandwidth across all streams, in Kbps |
| `tautulli_bandwidth_lan_kbps` | gauge | Bandwidth used by LAN streams, in Kbps |
| `tautulli_bandwidth_wan_kbps` | gauge | Bandwidth used by WAN streams, in Kbps |
| `tautulli_scrape_duration_seconds` | histogram | Time spent calling the Tautulli API per scrape |
| `tautulli_scrape_errors_total` | counter | Failed calls to the Tautulli API, by `cmd` (`get_activity`, `server_status`, `get_libraries`) |
| `tautulli_session_bandwidth_kbps` | gauge | Bandwidth by session (one time series per active session) |
| `tautulli_user_stream_count` | gauge | Active streams per user (`user` label); not exported when `user` is in `TAUTULLI_HIDE_SESSION_LABELS` |
| `tautulli_user_bandwidth_kbps` | gauge | Bandwidth of all active streams of a user, in Kbps; same rule |
| `tautulli_last_scrape_timestamp_seconds` | gauge | Unix timestamp of the last scrape attempt |
| `tautulli_last_success_timestamp_seconds` | gauge | Unix timestamp of the last successful scrape (0 until the first one) |
| `tautulli_plex_server_up` | gauge | 1 if Tautulli is connected to the Plex Media Server (`server_status`, polled with `get_activity`), 0 otherwise |
| `tautulli_library_items` | gauge | Items per Plex library; labels `section_id`, `library`, `section_type` (`get_libraries`, every `TAUTULLI_LIBRARY_REFRESH_INTERVAL`) |
| `tautulli_library_parent_items` | gauge | Seasons (show), albums (artist) or photos (photo) per library; same labels, only for those types |
| `tautulli_library_child_items` | gauge | Episodes (show), tracks (artist) or videos (photo) per library; same labels, only for those types |

## Configuration

All configuration is via environment variables. See [`.env.example`](.env.example) for the full list. Invalid values fall back to the default and are logged as a warning at startup:

| Variable | Default | Description |
|---|---|---|
| `TAUTULLI_URL` | `http://127.0.0.1:8181` | Base URL of your Tautulli instance |
| `TAUTULLI_APIKEY` | — | **Required.** Tautulli API key (Settings → Web Interface) |
| `TAUTULLI_BASE_PATH` | `""` | Base path if Tautulli is served under a custom HTTP root (e.g. `/tautulli`) |
| `TAUTULLI_TIMEOUT` | `5` | Timeout for API calls: seconds (`5`) or a duration (`5s`, `1m`) |
| `TAUTULLI_VERIFY_SSL` | `true` | Set to `false` for self-signed HTTPS |
| `TAUTULLI_CA_FILE` | `""` | PEM file of CA certificates to trust for Tautulli's HTTPS, on top of the system ones (safer than `TAUTULLI_VERIFY_SSL=false`) |
| `TAUTULLI_REFRESH_INTERVAL` | `30` | Background poll interval, in seconds or as a duration (values are cached and served on `/metrics`) |
| `TAUTULLI_LIBRARY_REFRESH_INTERVAL` | `10m` | Poll interval of the library counts (`get_libraries`), seconds or a duration. A failure there never changes `tautulli_up` |
| `TAUTULLI_HIDE_SESSION_LABELS` | `""` | Comma-separated labels of `tautulli_session_bandwidth_kbps` to blank, e.g. `ip_address,title` (privacy, fewer series) |
| `LISTEN_PORT` | `9105` | Port the exporter listens on |
| `LISTEN_HOST` | `0.0.0.0` | Host the exporter binds to |
| `LOG_LEVEL` | `info` | Logging level (debug, info, warn, error) |
| `LOG_FORMAT` | `text` | Log format: `text` (logfmt-style) or `json` (Loki, ELK…); the HTTP access log follows it |

## Endpoints

| Path | Description |
|---|---|
| `/metrics` | Prometheus metrics (latest cached values; a scrape never calls Tautulli) |
| `/health` | **Liveness**: always `200` while the process runs |
| `/ready` | **Readiness**: `200` when the last scrape of Tautulli succeeded and is recent, `503` otherwise (no scrape yet, failure, or a success older than 3 × `TAUTULLI_REFRESH_INTERVAL`, at least interval + `TAUTULLI_TIMEOUT`). The JSON body gives `status`, `last_scrape`, `last_success` and `error` |

## Running with Docker

```bash
docker run -p 9105:9105 \
  -e TAUTULLI_URL=http://tautulli:8181 \
  -e TAUTULLI_APIKEY=your-api-key \
  ghcr.io/mainmain-rl/tautulli-exporter:latest
```

The image is based on [distroless `static`](https://github.com/GoogleContainerTools/distroless) (no shell or package manager, CA certificates included) and runs as the numeric non-root user `65532`. Its Docker `HEALTHCHECK` runs the binary itself: `tautulli-exporter healthcheck` GETs `/health` on `LISTEN_PORT` and exits 0 or 1 (`healthcheck --ready` probes `/ready` instead, e.g. in a Compose `healthcheck:` override).

### Verifying the image signature

Published images (releases, release candidates, dev branches) are signed with [cosign](https://github.com/sigstore/cosign), keyless, by this repository's GitHub Actions workflows. To verify one:

```bash
cosign verify ghcr.io/mainmain-rl/tautulli-exporter:X.Y.Z \
  --certificate-identity-regexp 'https://github.com/mainmain-rl/tautulli-exporter/.github/workflows/.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Each image also carries an SBOM and a SLSA provenance attestation.

### Docker Compose

[`examples/docker-compose/`](examples/docker-compose/) runs the exporter against your existing Tautulli: set `TAUTULLI_URL` and `TAUTULLI_APIKEY` in `.env`, then `docker compose up -d`.

## Kubernetes Deployment (Sidecar)

```yaml
- name: tautulli-exporter
  image: ghcr.io/mainmain-rl/tautulli-exporter:latest
  ports:
    - name: metrics
      containerPort: 9105
  env:
    - name: TAUTULLI_URL
      value: "http://127.0.0.1:8181"
    - name: TAUTULLI_APIKEY
      valueFrom:
        secretKeyRef:
          name: tautulli-exporter
          key: apikey
  readinessProbe:
    httpGet: { path: /health, port: 9105 }
  livenessProbe:
    httpGet: { path: /health, port: 9105 }
```

Both probes use `/health` on purpose. In a sidecar, a failing `/ready` (a wrong API key, for example) would mark the whole pod NotReady and cut Service traffic to Tautulli too. To detect scrape failures, alert on `tautulli_up == 0`.

When Tautulli cannot be reached, stream and bandwidth metrics drop to 0 and session and user series disappear, while `tautulli_plex_server_up` keeps its last value (0 before the first answer). To detect that Plex itself is down, alert on `tautulli_up == 1 and tautulli_plex_server_up == 0`.

If the exporter runs in its own pod, `/ready` can be its readiness probe. Prometheus must then not scrape it through the Service address, or it loses `/metrics` (and `tautulli_up 0`) whenever a scrape of Tautulli fails.

## Upgrading to 2.4

- **`tautulli_scrape_errors_total` has a new `cmd` label** (`get_activity`, `server_status`, `get_libraries`). To count only what it counted before, use `tautulli_scrape_errors_total{cmd="get_activity"}`; for a single total, use `sum without (cmd) (tautulli_scrape_errors_total)`.
- **The Docker image no longer has a shell or `wget`.** Remove custom health checks that rely on them: the image has its own. To define one anyway, use `["CMD", "/app/tautulli-exporter", "healthcheck"]`.
- **The container runs as UID `65532`** (it was `nobody`). If you use `TAUTULLI_CA_FILE`, make sure this user can read the file.

## Building and Running Locally

```bash
# Build the Go application
go build -o tautulli-exporter ./cmd/tautulli-exporter

# Run with environment variables
export TAUTULLI_APIKEY="your_api_key"
./tautulli-exporter

# Access metrics at http://localhost:9105/metrics
```

## Development

```bash
go test -race ./...           # unit tests
pre-commit run --all-files    # format, lint, tests
docker build -t tautulli-exporter:local . && test/e2e/run.sh tautulli-exporter:local   # end-to-end test
```

See [AGENTS.md](AGENTS.md) for the architecture, the test layout and the release process. This exporter started as a Go rewrite of an earlier Python version; metric names and help texts were kept.
