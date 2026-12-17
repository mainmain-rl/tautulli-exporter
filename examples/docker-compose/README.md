# Docker Compose stack: exporter + Prometheus + Grafana

A ready-to-run monitoring stack for an **existing** Tautulli instance:

| Service | URL | What it does |
|---------|-----|--------------|
| `tautulli-exporter` | <http://localhost:9105/metrics> | Polls Tautulli every 30s and exposes the metrics |
| `prometheus` | <http://localhost:9090> | Scrapes the exporter every 30s, keeps 30 days, evaluates [starter alerts](prometheus/alerts.yml) |
| `grafana` | <http://localhost:3000> | Prometheus datasource preconfigured; the [dashboard](../../grafana-dashboard.json) is the home page |
| `grafana-dashboard` | — | One-shot job that loads the dashboard into Grafana, then exits |

## Quick start

From this directory (`examples/docker-compose/`):

```bash
cp .env.example .env
```

Set `TAUTULLI_URL` and `TAUTULLI_APIKEY` in `.env` (API key: Tautulli → Settings → Web Interface → API), then:

```bash
docker compose up -d
```

Open <http://localhost:3000> and log in with `admin` / `admin` (Grafana asks you to change the password; set `GRAFANA_ADMIN_PASSWORD` in `.env` to choose it up front). The dashboard fills in within a minute.

`TAUTULLI_URL` is resolved **from inside the exporter container**:

- Tautulli on the same machine as Docker: `http://host.docker.internal:8181` (works on Linux too, through `host-gateway`). Tautulli must listen on `0.0.0.0` (its default), not only on `127.0.0.1`.
- Tautulli on another machine: its address, e.g. `http://192.168.1.10:8181`.
- Tautulli in another Compose project: attach `tautulli-exporter` to that project's network and use the service name, e.g. `http://tautulli:8181`.

## Checking it works

```bash
docker compose ps -a
```

```bash
curl -s localhost:9105/metrics | grep -E '^tautulli_(up|stream_count) '
```

`tautulli_up 1` means the exporter reaches Tautulli. With `tautulli_up 0`, the reason is in the exporter logs:

```bash
docker compose logs tautulli-exporter
```

## Configuration

Everything goes in `.env`; see [`.env.example`](.env.example). Besides the two required values you can set the other exporter variables passed through in [`docker-compose.yml`](docker-compose.yml) (`TAUTULLI_BASE_PATH`, `TAUTULLI_VERIFY_SSL`, `TAUTULLI_HIDE_SESSION_LABELS`, `LOG_LEVEL`; the full list is in the [main README](../../README.md#configuration)), the exporter image tag (`EXPORTER_VERSION`), the Grafana admin credentials, Prometheus retention and the published ports.

## Alerts

[`prometheus/alerts.yml`](prometheus/alerts.yml) holds three starter rules: exporter not scraped, Tautulli unreachable, stale scrapes. They show up in Prometheus under *Alerts*. To get notified, add an Alertmanager and point Prometheus at it (`alerting:` in [`prometheus/prometheus.yml`](prometheus/prometheus.yml)).

## Why a loader job for the dashboard

`grafana-dashboard.json` uses Grafana's v2 dashboard schema, which Grafana's file provisioning does not read (the dashboard would appear with no panels). The `grafana-dashboard` job pushes it through Grafana's v2 dashboard API instead, on every `docker compose up`, so the dashboard always matches the file. Edits made in the Grafana UI are overwritten on the next `up`: save a copy under another name to keep them.

## Updating and removing

```bash
docker compose pull && docker compose up -d
```

`docker compose down` stops the stack and keeps the Prometheus and Grafana data; `docker compose down -v` also deletes it.
