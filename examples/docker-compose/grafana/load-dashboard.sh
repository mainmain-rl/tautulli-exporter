#!/bin/sh
# Loads ../../grafana-dashboard.json into Grafana, then makes it the home dashboard.
#
# The dashboard uses Grafana's v2 schema, which file provisioning
# (/etc/grafana/provisioning/dashboards) does not read: it is pushed through the
# v2 dashboard API instead. PUT creates it or updates it, so every
# `docker compose up` applies the latest file.
set -eu

GRAFANA="${GRAFANA_URL:-http://grafana:3000}"
AUTH="${GF_SECURITY_ADMIN_USER}:${GF_SECURITY_ADMIN_PASSWORD}"
UID_NAME=tautulli-exporter
API="$GRAFANA/apis/dashboard.grafana.app/v2beta1/namespaces/default/dashboards/$UID_NAME"

echo "Waiting for Grafana at $GRAFANA"
i=0
until curl -fsS "$GRAFANA/api/health" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then echo "Grafana did not become healthy in 120s" >&2; exit 1; fi
  sleep 2
done

body=/tmp/dashboard.json
{
  printf '{"apiVersion":"dashboard.grafana.app/v2beta1","kind":"Dashboard","metadata":{"name":"%s"},"spec":' "$UID_NAME"
  cat /dashboard/grafana-dashboard.json
  printf '}'
} >"$body"

curl -fsS -o /dev/null -u "$AUTH" -H 'Content-Type: application/json' \
  -X PUT "$API" --data-binary "@$body"
curl -fsS -o /dev/null -u "$AUTH" -H 'Content-Type: application/json' \
  -X PUT "$GRAFANA/api/org/preferences" --data "{\"homeDashboardUID\":\"$UID_NAME\"}"

echo "Dashboard \"$UID_NAME\" loaded and set as the home dashboard"
