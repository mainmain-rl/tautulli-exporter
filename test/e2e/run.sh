#!/usr/bin/env bash
# End-to-end test of a published (or locally built) exporter image.
#
# Starts a fake Tautulli, runs the image against it and checks /health,
# /ready and /metrics, then stops the fake Tautulli and checks that /ready
# turns 503. Used by the Release workflow on each release candidate, for every
# platform, before it can be promoted.
#
# Usage: test/e2e/run.sh <image> [platform] [expected-version]
#   e.g. test/e2e/run.sh ghcr.io/mainmain-rl/tautulli-exporter@sha256:... linux/arm64 2.2.0
set -euo pipefail

IMAGE="$1"
PLATFORM="${2:-linux/amd64}"
EXPECTED_VERSION="${3:-}"

DIR="$(cd "$(dirname "$0")" && pwd)"
FAKE_PORT=18181
EXPORTER_PORT=19105
API_KEY="e2e-secret-key"
CONTAINER="tautulli-exporter-e2e"
FAILURES=0

cleanup() {
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  if [[ -n "${FAKE_PID:-}" ]]; then kill "$FAKE_PID" 2>/dev/null || true; fi
}
trap cleanup EXIT

fail() { echo "❌ $*"; FAILURES=$((FAILURES + 1)); }
pass() { echo "✅ $*"; }

python3 "$DIR/fake_tautulli.py" "$FAKE_PORT" "$API_KEY" &
FAKE_PID=$!

echo "▶ Starting $IMAGE ($PLATFORM)"
docker run -d --name "$CONTAINER" --platform "$PLATFORM" --network host \
  -e TAUTULLI_URL="http://127.0.0.1:${FAKE_PORT}" \
  -e TAUTULLI_APIKEY="$API_KEY" \
  -e TAUTULLI_REFRESH_INTERVAL=2s \
  -e TAUTULLI_HIDE_SESSION_LABELS=ip_address \
  -e LISTEN_PORT="$EXPORTER_PORT" \
  --health-interval 2s --health-start-period 30s \
  "$IMAGE" >/dev/null

# Emulated platforms (QEMU) start slowly: wait up to 60s for /health
health=""
for _ in $(seq 1 60); do
  if health="$(curl -fsS "http://127.0.0.1:${EXPORTER_PORT}/health" 2>/dev/null)"; then break; fi
  sleep 1
done
if [[ -z "$health" ]]; then
  docker logs "$CONTAINER" || true
  echo "❌ /health never answered"
  exit 1
fi
pass "/health answers: $health"

if [[ -n "$EXPECTED_VERSION" ]]; then
  if [[ "$health" == *"\"version\":\"${EXPECTED_VERSION}\""* ]]; then
    pass "version is $EXPECTED_VERSION"
  else
    fail "expected version $EXPECTED_VERSION in /health"
  fi
fi

# Wait for a successful scrape of the fake Tautulli (activity and libraries)
metrics=""
for _ in $(seq 1 30); do
  metrics="$(curl -fsS "http://127.0.0.1:${EXPORTER_PORT}/metrics")"
  if grep -qx 'tautulli_up 1' <<<"$metrics" && grep -q '^tautulli_library_items{' <<<"$metrics"; then break; fi
  sleep 1
done

expect_line() { # exact metric line
  if grep -qxF "$1" <<<"$metrics"; then pass "$1"; else fail "missing: $1"; fi
}
expect_match() { # extended regex on a metric line
  if grep -qE "$1" <<<"$metrics"; then pass "$2"; else fail "$2 (no line matches: $1)"; fi
}

expect_line 'tautulli_up 1'
expect_line 'tautulli_stream_count 3'
expect_line 'tautulli_stream_count_transcode 1'
expect_line 'tautulli_stream_count_direct_play 1'
expect_line 'tautulli_stream_count_direct_stream 1'
expect_line 'tautulli_bandwidth_total_kbps 12000'
expect_line 'tautulli_bandwidth_lan_kbps 2000'
expect_line 'tautulli_bandwidth_wan_kbps 10000'
expect_line 'tautulli_scrape_errors_total{cmd="get_activity"} 0'
expect_line 'tautulli_scrape_errors_total{cmd="server_status"} 0'
expect_line 'tautulli_scrape_errors_total{cmd="get_libraries"} 0'
expect_line 'tautulli_plex_server_up 1'
expect_line 'tautulli_library_items{library="Movies",section_id="1",section_type="movie"} 1234'
expect_line 'tautulli_library_items{library="TV Shows",section_id="2",section_type="show"} 62'
expect_line 'tautulli_library_parent_items{library="TV Shows",section_id="2",section_type="show"} 240'
expect_line 'tautulli_library_child_items{library="TV Shows",section_id="2",section_type="show"} 3745'
if grep -q '^tautulli_library_parent_items{library="Movies"' <<<"$metrics"; then fail "a movie library has no parent items"; else pass "no parent items for a movie library"; fi
expect_match '^tautulli_scrape_duration_seconds_count [1-9]' 'scrape duration histogram observed'
expect_match '^tautulli_last_scrape_timestamp_seconds [0-9.e+]+$' 'last scrape timestamp set'
expect_match '^tautulli_last_success_timestamp_seconds [1-9][0-9.e+]+$' 'last success timestamp set'
expect_match "^tautulli_exporter_build_info\\{.*version=\"${EXPECTED_VERSION:-[^\"]+}\".*\\} 1$" 'build_info exposes the version'

sessions="$(grep -c '^tautulli_session_bandwidth_kbps{' <<<"$metrics" || true)"
if [[ "$sessions" == "3" ]]; then pass "3 session series"; else fail "expected 3 session series, got $sessions"; fi
expect_match '^tautulli_session_bandwidth_kbps\{.*session_key="101".*title="Some Show - Pilot".*transcode_decision="transcode".*user="alice"\} 8000$' 'alice: episode title, transcode, 8000 kbps'
expect_match '^tautulli_session_bandwidth_kbps\{.*session_key="102".*title="A Movie".*transcode_decision="direct_play".*\} 2000\.5$' 'bob: direct_play, string bandwidth keeps decimals'
expect_match '^tautulli_session_bandwidth_kbps\{.*session_key="103".*transcode_decision="direct_stream".*\} 1999\.5$' 'carol: copy -> direct_stream'
expect_line 'tautulli_user_stream_count{user="alice"} 1'
expect_line 'tautulli_user_stream_count{user="bob"} 1'
expect_line 'tautulli_user_stream_count{user="carol"} 1'
expect_line 'tautulli_user_bandwidth_kbps{user="bob"} 2000.5'
if grep -q 'ip_address="[^"]' <<<"$metrics"; then fail "ip_address should be blanked (TAUTULLI_HIDE_SESSION_LABELS)"; else pass "ip_address blanked"; fi

# Docker HEALTHCHECK (the image's own "healthcheck" subcommand, run every 2s here)
health_status=""
for _ in $(seq 1 30); do
  health_status="$(docker inspect --format '{{.State.Health.Status}}' "$CONTAINER")"
  if [[ "$health_status" == "healthy" ]]; then break; fi
  sleep 1
done
if [[ "$health_status" == "healthy" ]]; then pass "Docker health status is healthy"; else fail "Docker health status: expected healthy, got ${health_status:-none}"; fi

# get_ready sets ready_code and ready_body from GET /ready
get_ready() {
  local response
  response="$(curl -s -w '\n%{http_code}' "http://127.0.0.1:${EXPORTER_PORT}/ready" || true)"
  ready_code="${response##*$'\n'}"
  ready_body="${response%$'\n'*}"
}

# /ready: 200 while Tautulli answers...
get_ready
if [[ "$ready_code" == "200" && "$ready_body" == *'"status":"ready"'* ]]; then
  pass "/ready answers 200: $ready_body"
else
  fail "/ready: expected 200, got ${ready_code}: $ready_body"
fi

# ...and 503 once it is gone (next scrape fails within one refresh interval)
kill "$FAKE_PID" 2>/dev/null || true
wait "$FAKE_PID" 2>/dev/null || true
FAKE_PID=""
for _ in $(seq 1 30); do
  get_ready
  if [[ "$ready_code" == "503" ]]; then break; fi
  sleep 1
done
if [[ "$ready_code" == "503" && "$ready_body" == *'"status":"not_ready"'* ]]; then
  pass "/ready answers 503 once Tautulli is down: $ready_body"
else
  fail "/ready: expected 503 once Tautulli is down, got ${ready_code}: $ready_body"
fi
if curl -fsS "http://127.0.0.1:${EXPORTER_PORT}/health" >/dev/null; then
  pass "/health still answers 200 (liveness)"
else
  fail "/health should keep answering while Tautulli is down"
fi

logs="$(docker logs "$CONTAINER" 2>&1)"
if grep -qF "$API_KEY" <<<"$logs"; then fail "the API key appears in the logs"; else pass "API key absent from the logs"; fi

if ((FAILURES > 0)); then
  echo
  echo "---- /metrics ----"; grep '^tautulli_' <<<"$metrics" || true
  echo "---- logs ----"; echo "$logs"
  echo "❌ ${FAILURES} check(s) failed"
  exit 1
fi
echo "🎉 All end-to-end checks passed on $PLATFORM"
