# Tautulli Exporter — Agent Instructions

This document guides AI agents working on the tautulli-exporter codebase.

## Features

- **Lightweight**: Written in Go for minimal resource usage
- **Fast**: Efficient HTTP client and Prometheus metrics handling
- **Container-friendly**: Easy to deploy in Docker/Kubernetes
- **Health checks**: `/health` (liveness: the process is up) and `/ready` (readiness: the last scrape of Tautulli succeeded recently)
- **Environment-based configuration**: All settings via environment variables
- **Grafana Dashboard**: A functional [Grafana Dashboard](grafana-dashboard.json)

## Project Overview

A lightweight Go-based Prometheus exporter for [Tautulli](https://tautulli.com/) (Plex monitoring).

![Logo](images/tautulli_exporter_logo.png)

**What it does:**
1. Calls Tautulli's `/api/v2?cmd=get_activity` (and `cmd=server_status`) API periodically in the background (default every 30s), and `cmd=get_libraries` on a slower loop (default every 10m)
2. Scrapes streaming session data (count, bandwidth by type), the Plex server status and library item counts into the Prometheus registry
3. Exposes everything as Prometheus metrics on `/metrics` (serves the latest cached values; never calls Tautulli itself)

**Expected load:** Single instance, one Tautulli server. Not multi-tenant or high-concurrency.

## Architecture

```
main(): ctx cancelled on SIGINT/SIGTERM
   │ go
   ▼
┌──────────────────────────────────┐
│ metrics.StartAutoRefresh(ctx, …) │
└──────────────────────────────────┘
   │ now, then every TAUTULLI_REFRESH_INTERVAL
   ▼
┌──────────────────────────────────┐   HTTP GET     ┌───────────────────┐
│ metrics.RefreshMetrics(ctx, c)   │───────────────▶│ Tautulli API      │
│  └─ client.GetActivity(ctx)      │◀───────────────│ cmd=get_activity  │
└──────────────────────────────────┘     JSON       └───────────────────┘
   │ Set / Reset gauges
   ▼
┌──────────────────────────────────┐  GET /metrics  ┌───────────────────┐
│ Prometheus default registry      │◀───────────────│ Prometheus        │
│  served by promhttp.Handler()    │ (HTTP server)  │                   │
└──────────────────────────────────┘                └───────────────────┘
```

`/metrics` only reads the registry: a Prometheus scrape never triggers a call to Tautulli.

### Components

| Package | Responsibility |
|---------|---------------|
| `internal/client` | HTTP client to Tautulli API, parses activity JSON |
| `internal/config` | Environment variables → `Config`, with defaults and warnings for invalid values |
| `internal/metrics` | Prometheus metric definitions + refresh logic |
| `cmd/tautulli-exporter` | Logger, HTTP server and routes, graceful shutdown |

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

**Other commands** (same envelope):
- `cmd=server_status` → `data: {"connected": true}` (Tautulli's connection to Plex; a flag in memory, cheap).
- `cmd=get_libraries` → `data: [{"section_id": "2", "section_name": "TV Shows", "section_type": "show", "count": "62", "parent_count": "240", "child_count": "3745"}, …]`. Counts are strings; `parent_count`/`child_count` only exist for `show`, `artist` and `photo`. Tautulli queries Plex for every library, hence the slower loop.

**Error handling:** If `result != "success"`, return error with the API message. Tautulli answers API errors with HTTP 400 and the same envelope: the client reports the message with the status (`client.call`).

## Metrics

| Name | Type | Description |
|------|------|-------------|
| `tautulli_up` | gauge | 1 if last scrape succeeded, 0 otherwise |
| `tautulli_exporter_build_info` | gauge | Always 1; labels `version`, `goversion`, `revision` (set once at startup) |
| `tautulli_stream_count` | gauge | Total active streams |
| `tautulli_stream_count_transcode` | gauge | Streams currently being transcoded |
| `tautulli_stream_count_direct_play` | gauge | Streams in direct play |
| `tautulli_stream_count_direct_stream` | gauge | Streams in direct stream (remux) |
| `tautulli_bandwidth_total_kbps` | gauge | Total bandwidth across all streams, in Kbps |
| `tautulli_bandwidth_lan_kbps` | gauge | Bandwidth used by LAN streams, in Kbps |
| `tautulli_bandwidth_wan_kbps` | gauge | Bandwidth used by WAN streams, in Kbps |
| `tautulli_scrape_duration_seconds` | histogram | Time spent calling the Tautulli API per scrape |
| `tautulli_scrape_errors_total` | counter | Failed calls to the Tautulli API, by `cmd` (`get_activity`, `server_status`, `get_libraries`) |
| `tautulli_session_bandwidth_kbps` | gauge_vec | Per-session bandwidth (11 labels; some can be blanked with `TAUTULLI_HIDE_SESSION_LABELS`) |
| `tautulli_user_stream_count` | gauge_vec | Active streams per `user`; not exported when `user` is hidden |
| `tautulli_user_bandwidth_kbps` | gauge_vec | Bandwidth per `user`, in Kbps; not exported when `user` is hidden |
| `tautulli_last_scrape_timestamp_seconds` | gauge | Unix timestamp of the last scrape attempt |
| `tautulli_last_success_timestamp_seconds` | gauge | Unix timestamp of the last successful scrape (0 until the first one) |
| `tautulli_plex_server_up` | gauge | 1 if Tautulli is connected to the Plex Media Server (`server_status`, polled with `get_activity`), 0 otherwise |
| `tautulli_library_items` | gauge | Items per Plex library; labels `section_id`, `library`, `section_type` (`get_libraries`, every `TAUTULLI_LIBRARY_REFRESH_INTERVAL`) |
| `tautulli_library_parent_items` | gauge | Seasons (show), albums (artist) or photos (photo) per library; same labels, only for those types |
| `tautulli_library_child_items` | gauge | Episodes (show), tracks (artist) or videos (photo) per library; same labels, only for those types |

## Configuration

All configuration is via environment variables. See [`.env.example`](.env.example) for the full list. Invalid values fall back to the default and are logged as a warning at startup.

| Variable | Default | Required? | Description |
|----------|---------|-----------|-------------|
| `TAUTULLI_URL` | `http://127.0.0.1:8181` | No | Base URL of your Tautulli instance |
| `TAUTULLI_APIKEY` | — | **Yes** | Tautulli API key (Settings → Web Interface) |
| `TAUTULLI_BASE_PATH` | `""` | No | Base path if Tautulli is behind a custom HTTP_ROOT |
| `TAUTULLI_TIMEOUT` | `5` | No | Timeout for API calls: seconds (`5`) or a Go duration (`5s`, `1m`) |
| `TAUTULLI_VERIFY_SSL` | `true` | No | `false` for self-signed HTTPS (accepts true/false, 1/0, yes/no, on/off) |
| `TAUTULLI_CA_FILE` | `""` | No | PEM CA file trusted for Tautulli's HTTPS on top of the system pool; the exporter exits if it is unreadable. Ignored when `TAUTULLI_VERIFY_SSL=false` |
| `TAUTULLI_REFRESH_INTERVAL` | `30` | No | Background poll interval: seconds or a Go duration |
| `TAUTULLI_LIBRARY_REFRESH_INTERVAL` | `10m` | No | Poll interval of `get_libraries` (library item counts): seconds or a Go duration |
| `TAUTULLI_HIDE_SESSION_LABELS` | `""` | No | Comma-separated session labels to blank, e.g. `ip_address,title` (privacy / cardinality) |
| `LISTEN_HOST` | `0.0.0.0` | No | Host the exporter binds to |
| `LISTEN_PORT` | `9105` | No | Port the exporter listens on |
| `LOG_LEVEL` | `info` | No | debug, info, warn, error |
| `LOG_FORMAT` | `text` | No | `text` or `json`; applies to every log line, HTTP access log included |

## Key Functions & Callers

### `client.NewTautulliClient(config)`
- Creates HTTP client with custom transport (no keep-alives)
- **Caller:** `main()` constructs config, then client

### `client.GetActivity(ctx)` / `GetServerStatus(ctx)` / `GetLibraries(ctx)`
- Authenticated GET on the Tautulli API through `client.call(ctx, cmd, out)` (envelope, errors, API key redaction)
- Return `*TautulliActivity`, `*ServerStatus`, `[]Library`, or an error
- **Callers:** `metrics.RefreshMetrics()`, `metrics.refreshServerStatus()`, `metrics.RefreshLibraryMetrics()`

### `metrics.RefreshMetrics(ctx, client)`
- Calls `client.GetActivity(ctx)`; a cancelled `ctx` (shutdown) aborts the request without counting a scrape error
- Updates all Prometheus gauges
- Resets session bandwidth gauge vector before updating
- Records the outcome (`metrics.LastScrapeStatus()`: last scrape, last success, last error) for `/ready`; a cancelled scrape is not recorded
- On failure, sets the stream and bandwidth gauges to 0 and clears the session and user series (`setActivityMetrics` with an empty activity); a cancelled scrape changes nothing
- **Caller:** `metrics.StartAutoRefresh()` (background loop)

### `metrics.StartAutoRefresh(ctx, client, interval)`
- Runs `RefreshMetrics` then `refreshServerStatus` (`tautulli_plex_server_up`) immediately, then every `interval`
- Stops when `ctx` is cancelled (wired to SIGINT/SIGTERM in `main()`)
- **Caller:** `main()` in a goroutine

### `metrics.StartLibraryRefresh(ctx, client, interval)`
- Runs `RefreshLibraryMetrics` (`get_libraries` → `tautulli_library_*`) immediately, then every `TAUTULLI_LIBRARY_REFRESH_INTERVAL`; until the first success it retries every 30s (`libraryRetryInterval`)
- An empty library list counts as a failure: Tautulli answers that when Plex is unreachable
- A failure (here or in `server_status`) keeps the previous values and increments `tautulli_scrape_errors_total{cmd=…}`; it never changes `tautulli_up` or `/ready`, which follow `get_activity` only
- `tautulli_plex_server_up` is only meaningful while Tautulli answers: alert on `tautulli_up == 1 and tautulli_plex_server_up == 0`
- **Caller:** `main()` in a goroutine

### `main()`
- `tautulli-exporter healthcheck [--ready]` (`runHealthcheck`): GETs `/health` (or `/ready`) on `LISTEN_HOST`/`LISTEN_PORT` (wildcard host → `127.0.0.1`) and exits 0 on 200, 1 otherwise. Used by the Docker `HEALTHCHECK`, since the distroless image has no shell, curl or wget
- Loads config from env vars
- Validates `TAUTULLI_APIKEY` (required)
- Starts the background auto-refresh loop
- Sets up the `net/http` routes `/`, `/health`, `/ready`, `/metrics` (`newRouter`: `http.ServeMux` + slog access log + panic recovery; `/metrics` served from `promhttp`, cached values)
- `/health` is liveness (always 200); `/ready` is readiness (`readyHandler`): 200 when `metrics.LastScrapeStatus()` reports a successful last scrape younger than `readyMaxAge` (3 × refresh interval, at least interval + timeout), 503 with `status`, `last_scrape`, `last_success`, `error` otherwise
- Starts HTTP server in goroutine
- Waits for SIGINT/SIGTERM, then graceful shutdown (5s timeout)

## Testing Patterns

Run everything with `go test -race ./...` (CI also collects coverage). Unit tests use the Allure framework (`allure.Wrap`, via a `withAllure` helper) and write their results to `allure-results/` (git-ignored).

| Package | What the tests cover |
|---------|----------------------|
| `internal/client` | Config passthrough; `GetActivity`, `GetLibraries`, `GetServerStatus` against `httptest` servers: success, `"result": "error"`, HTTP 400 with the API message, timeout; API key escaped in the URL and redacted from errors |
| `internal/config` | Defaults, overrides, invalid values falling back to the default with a warning (numbers, durations, ports, booleans) |
| `internal/metrics` | Value conversions (`asFloat64`, `asInt`), transcode decision, session titles and labels; full `RefreshMetrics` against a mock Tautulli (success, failure, cancelled context, decimal bandwidth); `StartAutoRefresh` loop; hidden session labels; scrape status and readiness; library and Plex server metrics (`library_test.go`: values, failures keep values and leave `tautulli_up`, loop) |
| `cmd/tautulli-exporter` | `LOG_LEVEL` parsing and filtering, `healthcheck` subcommand (URL, exit codes, timeout), routes (`/`, `/health`, `/ready`, `/metrics`, 404), `/ready` (fresh success → 200; failure, stale success, no scrape yet → 503), probes skipped in the access log |

Name new tests after the behaviour they check and keep them next to the code (`*_test.go` in the same package).

### End-to-end test (`test/e2e/`)

`test/e2e/run.sh <image> [platform] [expected-version]` starts `fake_tautulli.py` (3 fixed sessions, 2 libraries, Plex connected, API key `e2e-secret-key`) and the exporter image (host network), then checks:
- `/health`, `/` and `/metrics`;
- every metric value derived from the fixture;
- the Docker health status turns `healthy` (image `HEALTHCHECK`, run every 2s);
- `/ready` answers 200, then 503 once the fake Tautulli is stopped (while `/health` stays 200);
- that the API key never appears in the logs.

CI runs it on every pull request (amd64) and on each release candidate (amd64 + arm64). To run it locally (Docker required):

```bash
docker build -t tautulli-exporter:local . && test/e2e/run.sh tautulli-exporter:local
```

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

The runtime image is `gcr.io/distroless/static-debian13:nonroot` (pinned by digest, bumped by Dependabot): no shell, CA certificates included, runs as UID `65532`. `HEALTHCHECK` runs `/app/tautulli-exporter healthcheck`.

```bash
docker run -p 9105:9105 \
  -e TAUTULLI_APIKEY=... \
  ghcr.io/mainmain-rl/tautulli-exporter:latest
```

### Kubernetes (Sidecar)

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: tautulli-exporter
spec:
  containers:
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
        httpGet:
          path: /health
          port: 9105
      livenessProbe:
        httpGet:
          path: /health
          port: 9105
```

**Notes:**
- Run as a sidecar next to the Tautulli container (same pod)
- Both probes use `/health` on purpose: in a sidecar, a failing `/ready` would mark the whole pod NotReady and cut Service traffic to Tautulli too. `/ready` only suits an exporter in its own pod
- Use `127.0.0.1` for internal service communication
- API key should be in a Kubernetes secret

## Grafana Dashboard

A functional dashboard is provided in [`grafana-dashboard.json`](grafana-dashboard.json).
Import it into Grafana to visualize the metrics.

### Docker Compose example (`examples/docker-compose/`)

The exporter alone, pointed at an existing Tautulli. Only `TAUTULLI_URL` and `TAUTULLI_APIKEY` are required (`.env`); `host.docker.internal` is mapped through `host-gateway` so a Tautulli on the Docker host is reachable on Linux too. CI checks it with `docker compose config`.

## Build & Run Locally

```bash
# Build the Go application
go build -o tautulli-exporter ./cmd/tautulli-exporter

# Run with environment variables
export TAUTULLI_APIKEY="your_api_key"
./tautulli-exporter

# Access metrics at http://localhost:9105/metrics
```

## CI/CD Workflows

| Workflow | Trigger | Purpose |
|----------|---------|---------|
| `pre-commit` | Push to `main` + pull requests | Run pre-commit hooks (format, lint, YAML…); `go-test` is skipped here because `tests` runs it |
| `tests` | Push to `main` + pull requests | `go test -race` with coverage + Allure PR summary, `govulncheck`, Docker build (amd64, no push) + end-to-end test of the image (`test/e2e/run.sh`), Compose example check (`docker compose config`) |
| `build_and_push_dev` | Push to `dev-*` / `dev/*` branches | Build and push Docker image to dev registry |
| `release-please` | Push to `main` | Opens/updates the **release PR** (next version from conventional commits, `CHANGELOG.md`, `.release-please-manifest.json`) |
| `release` | Push to `main` | When the manifest version is not tagged yet (i.e. the release PR was merged): tests → release candidate image `X.Y.Z-rc.N` → end-to-end tests (amd64 + arm64) → pre-release `vX.Y.Z-rc.N` → issue asking to test and approve the candidate → **manual approval** (environment `production`) → promotion of the same digest to `X.Y.Z` / `X.Y` / `latest` + tag `vX.Y.Z` + GitHub Release |
| `build_and_push_tag` | Push of a tag by a human (e.g. v2.0.1) | Fallback/manual release: build, push and create the GitHub Release |
| `ghcr-cleanup` | Weekly (Mon 03:17 UTC) + manual | Deletes from GHCR: `dev-*` tags of deleted branches; `dev-*` / `*-rc.N` tags, untagged images and orphaned signatures older than 30 days. Never touches `X.Y.Z`, `X.Y`, `latest` or anything attached to their image (an rc promoted to a release shares its digest, so it is kept). **Dry run** (logs only) until the repository variable `GHCR_CLEANUP_ENABLED=true`; a manual run picks the mode. Needs the package to grant this repository the Admin role (Package settings → Manage Actions access) |

`release`, `build_and_push_dev` and `build_and_push_tag` call the reusable `_docker-image.yaml` (build, Trivy scan of the image, multi-arch push with SBOM + provenance, then keyless **cosign** signature of the pushed digest, verified right away). The calling job must grant `packages: write` and `id-token: write`. The signature is attached to the digest: promotion only retags it, and the `promote` job checks that `X.Y.Z`, `X.Y` and `latest` resolve to the candidate digest and pass `cosign verify`. `build_and_push_tag` first runs the tests, and once the image is pushed it **creates the GitHub Release automatically** (`--prerelease` for `vX.Y.Z-suffix` tags). Actions in these workflows are pinned by commit SHA.

### Dependency updates

[Dependabot](.github/dependabot.yml) opens weekly PRs for Go modules, GitHub Actions (SHA pins included) and the Dockerfile base images. Minor/patch updates are grouped per ecosystem; major updates come one per PR. Tools pinned in `mise.toml` (Go, golangci-lint, gofumpt, pre-commit) are not covered and are bumped by hand.

## Working on Issues

**One issue = one branch = one pull request.** Never group several issues in a global PR, even when they are small, related or requested together.

- Create each branch from an up-to-date `main`, with only the changes (code, tests, docs) that its issue needs.
- Put `Closes #N` in the PR description, and use a conventional PR title: each fix then gets its own changelog entry and can be reviewed or reverted alone.
- If two issues touch the same lines, still open two PRs: mention the dependency in the second one and rebase it once the first is merged.

## Dev Releases (Preview Images)

**To build a dev Docker image, the branch name must begin with `dev`** (`dev-*` or `dev/*` — enforced by the `build_and_push_dev` workflow trigger `branches: [dev-*,dev/*]`). The workflow publishes an image tagged with the branch name to GHCR on every push, e.g. branch `dev-my-fix` → `ghcr.io/mainmain-rl/tautulli-exporter:dev-my-fix`.

Dev images are testing artifacts only and never replace an official release. Only semver tags (`vX.Y.Z`) with a matching GitHub Release (see Release Process below) count as releases.

## Release Process

**NEVER push directly to `main` — not even with the user's go-ahead.** All changes to `main` go through a pull request. Only feature branches and tags may be pushed.

**A tag alone is NOT a release.** Every tag must also have a matching GitHub Release. Never consider a release "done" until both the tag and the release exist.

Releases are automated with [Release Please](https://github.com/googleapis/release-please) and the `release` workflow. Versions come from the **conventional commit** titles merged into `main` (squash-merge titles count): `fix:` → patch, `feat:` → minor, `feat!:` / `BREAKING CHANGE:` → major; `ci:`, `chore:`, `docs:`… do not trigger a release on their own.

1. **Branch & implement:** work on a feature branch off `main` (any branch name); run `pre-commit run --all-files` before committing (conventional commits).
2. **PR & merge:** push the branch, open a PR against `main`, get it merged **through GitHub** (never `git push origin main`). Use a conventional PR title: it becomes the squash commit and the changelog entry.
3. **Release PR:** Release Please keeps a PR `chore(main): release X.Y.Z` up to date (version + `CHANGELOG.md`). Merge it when you want to release. To force a version, set `release-as` in `release-please-config.json` (and remove it after the release).
4. **Candidate:** the merge starts the `release` workflow: tests, image `X.Y.Z-rc.N` (Trivy scan, SBOM, provenance, cosign signature; the binary already reports `X.Y.Z`), end-to-end tests (`test/e2e/run.sh`, amd64 + arm64), then a GitHub **pre-release** `vX.Y.Z-rc.N`.
5. **Approve:** the `promote` job waits for a reviewer of the `production` environment (Actions → the run → *Review deployments*). The `validation-issue` job opens an issue labelled `release-candidate`, assigned to the repository owner, with the test commands and the link to that run; it closes by itself when the run ends, and a failure of this job never blocks the release. You can pull `ghcr.io/mainmain-rl/tautulli-exporter:X.Y.Z-rc.N` and try it first. Only one `release` run is active at a time and a push to `main` never cancels it: newer pushes wait (only the latest is kept) until the candidate is approved or rejected. To release a newer `main` instead, reject the candidate: the waiting run, or else the next push, builds `rc.N+1`.
6. **Promotion:** on approval, the **same image digest** is retagged `X.Y.Z`, `X.Y` and `latest` (no rebuild), tag `vX.Y.Z` and its GitHub Release (notes from `CHANGELOG.md`) are created, and the release PR is labelled `autorelease: tagged`.
7. **Verify:** `gh release view vX.Y.Z` and the run summary.

**Setup (once):** environment `production` with at least one required reviewer and deployments limited to `main` (the workflow refuses to release otherwise), and a `RELEASE_PLEASE_TOKEN` secret (fine-grained PAT or GitHub App token with Contents + Pull requests write) so the release PR triggers the required checks.

**Manual fallback:** pushing an annotated tag `vX.Y.Z` (or `vX.Y.Z-suffix` for a pre-release) still runs `build_and_push_tag`, which builds, publishes and creates the GitHub Release. Tags created by the `release` workflow use the default token and do not trigger it. It never moves the `latest` image tag, because the version may be a patch of an older one. If the new version should become `latest`, move it by hand:

```bash
docker buildx imagetools create \
  --tag ghcr.io/mainmain-rl/tautulli-exporter:latest \
  ghcr.io/mainmain-rl/tautulli-exporter:X.Y.Z
```

**Never push unless the user explicitly asks; never publish a release without the user's go-ahead; never push to `main` directly, under any circumstance.**

## Issue Priorities

Every issue gets exactly one priority label. Work on them in this order:

| Label | Use it for |
|-------|------------|
| `must-have` | Affects most users: wrong metrics, crash, data or secret leak, broken release. Fix before the next release |
| `should-fix` | Real problem, but limited to some setups or with a workaround. Fix soon |
| `nice-to-have` | Cleanup, small improvement or rare case. No deadline |

Type labels (`bug`, `enhancement`, `documentation`…) can be added next to the priority.

## Pre-commit Hooks

Run `pre-commit run --all-files` before committing:

| Hook | Purpose |
|------|---------|
| `trailing-whitespace` | Remove trailing whitespace from files |
| `end-of-file-fixer` | Ensure files end with newline |
| `check-yaml` | Validate YAML syntax (workflows, config) |
| `check-merge-conflict` | Reject files with unresolved merge conflicts |
| `check-added-large-files` | Prevent committing large files (>100MB) |
| `go-fumpt` | Format Go code (gofumpt with strict rules) |
| `go-test` | Run all tests (`go test ./...`) |
| `go-lint` | Lint Go code, test files included (golangci-lint) |

## File Structure

```
cmd/tautulli-exporter/main.go          # HTTP server entrypoint
cmd/tautulli-exporter/main_test.go     # Logger, router and handler tests
internal/client/client.go             # Tautulli API client
internal/client/client_test.go        # Client tests
internal/config/config.go             # Environment-based config loading
internal/config/config_test.go        # Config tests
internal/metrics/metrics.go           # Prometheus metrics + refresh logic
internal/metrics/metrics_test.go      # Metric helper tests
internal/metrics/library.go           # Library + Plex server metrics (get_libraries, server_status)
internal/metrics/library_test.go      # Library + Plex server metric tests
grafana-dashboard.json                # Grafana dashboard (optional)
.env.example                          # Environment variable template
.github/workflows/pre-commit.yaml     # Pre-commit hooks (lint, test, format)
.github/workflows/tests.yaml               # Tests (race, coverage, Allure), govulncheck, Docker build check
.github/workflows/build_and_push_dev.yaml   # Dev build/push workflow
.github/workflows/build_and_push_tag.yaml   # Tag release build/push (manual fallback)
.github/workflows/release-please.yaml      # Release PR (version + CHANGELOG)
.github/workflows/release.yaml             # Release candidate, e2e, approval, promotion
.github/workflows/_docker-image.yaml       # Reusable build/scan/push/sign
.github/workflows/ghcr-cleanup.yaml        # Weekly GHCR cleanup (dev/rc/untagged images)
release-please-config.json                 # Release Please config
.release-please-manifest.json              # Current released version
test/e2e/run.sh                            # End-to-end test of an image (fake Tautulli)
test/e2e/fake_tautulli.py                  # Fake Tautulli API used by run.sh
examples/docker-compose/                   # Exporter-only Compose example (README, .env.example)
```

## How to Extend

- **New metric:** Add definition in `metrics.go`, register in `init()`, update `RefreshMetrics`.
- **New API endpoint:** Add a route in `newRouter()` (`http.ServeMux` pattern such as `"GET /path"`).
- **New scrape command:** Add a `client.GetXxx` method on top of `client.call(ctx, cmd, &out)`, a refresh function in `internal/metrics` that counts its failures in `tautulli_scrape_errors_total{cmd}` without touching `tautulli_up`, and answer the command in `test/e2e/fake_tautulli.py`.

## How to Debug

1. Check `/health` (process up) and `/ready` (its JSON body shows the last scrape, last success and error).
2. Check `/metrics` for latest scrape (look at `tautulli_scrape_duration_seconds`, `tautulli_up`).
3. Review logs for "Failed to fetch activity from Tautulli".
4. Verify env vars (especially `TAUTULLI_APIKEY`).

## Gotchas

1. **SSL verification:** If Tautulli uses self-signed certs, point `TAUTULLI_CA_FILE` at the CA (or the certificate itself). `TAUTULLI_VERIFY_SSL=false` also works but disables verification entirely (a warning is logged).
2. **Base path:** Some Tautulli instances use `/app` or similar; configure via `TAUTULLI_BASE_PATH`.
3. **Session bandwidth reset:** `RefreshMetrics` resets the gauge vector before updating—critical for correctness.
4. **Graceful shutdown:** Server has 5s timeout to stop; if Tautulli doesn't respond, scrape errors accumulate.
5. **No auth in metrics handler:** The `/metrics` endpoint doesn't require API key; only `GetActivity` does.
