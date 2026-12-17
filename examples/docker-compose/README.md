# Docker Compose: tautulli-exporter

Runs the exporter against an **existing** Tautulli and publishes its metrics on <http://localhost:9105/metrics>, ready for your Prometheus to scrape.

## Quick start

From this directory (`examples/docker-compose/`):

```bash
cp .env.example .env
```

Set `TAUTULLI_URL` and `TAUTULLI_APIKEY` in `.env` (API key: Tautulli → Settings → Web Interface → API), then:

```bash
docker compose up -d
```

`TAUTULLI_URL` is resolved **from inside the container**:

- Tautulli on the same machine as Docker: `http://host.docker.internal:8181` (works on Linux too, through `host-gateway`). Tautulli must listen on `0.0.0.0` (its default), not only on `127.0.0.1`.
- Tautulli on another machine: its address, e.g. `http://192.168.1.10:8181`.
- Tautulli in another Compose project: attach `tautulli-exporter` to that project's network and use the service name, e.g. `http://tautulli:8181`.

## Checking it works

```bash
curl -s localhost:9105/metrics | grep -E '^tautulli_(up|stream_count) '
```

`tautulli_up 1` means the exporter reaches Tautulli. With `tautulli_up 0`, the reason is in the logs:

```bash
docker compose logs tautulli-exporter
```

## Configuration

Everything goes in `.env`; see [`.env.example`](.env.example) and the [main README](../../README.md#configuration) for what each variable does. `EXPORTER_VERSION` pins the image tag (default `latest`) and `EXPORTER_PORT` changes the published port.

## Prometheus and Grafana

Add the exporter to your Prometheus scrape config:

```yaml
scrape_configs:
  - job_name: tautulli-exporter
    scrape_interval: 30s
    static_configs:
      - targets: ["<docker-host>:9105"]
```

Then import [`grafana-dashboard.json`](../../grafana-dashboard.json) into Grafana.

## Updating

```bash
docker compose pull && docker compose up -d
```
