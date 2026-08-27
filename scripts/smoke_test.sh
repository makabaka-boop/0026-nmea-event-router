#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BIN="$ROOT/bin/nmea-event-router"
DATA_DIR="$(mktemp -d)"
PORT="${SMOKE_PORT:-18080}"
DB_PATH="$DATA_DIR/service.db"
PID=""

cleanup() {
  if [[ -n "$PID" ]] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$DATA_DIR" "$BIN"
}
trap cleanup EXIT

echo "[smoke] building binary..."
CGO_ENABLED=0 go build -o "$BIN" ./cmd/server

echo "[smoke] starting server on :$PORT..."
HTTP_ADDR=":$PORT" DB_PATH="$DB_PATH" "$BIN" &
PID=$!

# Wait for health check.
for i in $(seq 1 50); do
  if curl -fsS "http://127.0.0.1:$PORT/healthz" >/tmp/smoke_health.json 2>/dev/null; then
    break
  fi
  sleep 0.2
done

echo "[smoke] health check..."
STATUS=$(curl -fsS "http://127.0.0.1:$PORT/healthz" | grep -o '"status":"ok"')
if [[ "$STATUS" != '"status":"ok"' ]]; then
  echo "[smoke] health check failed" >&2
  exit 1
fi
echo "[smoke] healthz OK"

# Compute NMEA checksum (XOR of all chars in body).
compute_checksum() {
  local body="$1"
  local cks=0
  local i ch
  for (( i=0; i<${#body}; i++ )); do
    ch="${body:$i:1}"
    printf -v ord '%d' "'$ch"
    cks=$(( cks ^ ord ))
  done
  printf '%02X' "$cks"
}

echo "[smoke] posting NMEA..."
BODY="GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W"
CKS="$(compute_checksum "$BODY")"
SENTENCE="\$$BODY*$CKS"
NMEA_RESP=$(curl -fsS -X POST "http://127.0.0.1:$PORT/ingest/nmea" \
  -H 'Content-Type: application/json' \
  -d "{\"device_id\":\"dev-demo\",\"device_token\":\"demo-token-0123456789abcdef\",\"nmea_sentence\":\"$SENTENCE\"}")
echo "[smoke] nmea response: $NMEA_RESP"

echo "[smoke] posting event..."
EVT_ID="evt_smoke_$(date +%s)"
EVT_RESP=$(curl -fsS -X POST "http://127.0.0.1:$PORT/ingest/event" \
  -H 'Content-Type: application/json' \
  -d "{\"device_id\":\"dev-demo\",\"device_token\":\"demo-token-0123456789abcdef\",\"event_id\":\"$EVT_ID\",\"event_type\":\"ignition_on\",\"occurred_at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"payload\":{\"ignition\":true}}")
echo "[smoke] event response: $EVT_RESP"

echo "[smoke] querying positions..."
POS_RESP=$(curl -fsS "http://127.0.0.1:$PORT/devices/dev-demo/positions")
echo "$POS_RESP" | grep -q '"latitude"' || { echo "[smoke] no positions returned" >&2; exit 1; }

echo "[smoke] querying event..."
EVT_GET=$(curl -fsS "http://127.0.0.1:$PORT/events/$EVT_ID")
echo "$EVT_GET" | grep -q '"routing_results"' || { echo "[smoke] event detail failed" >&2; exit 1; }

echo "[smoke] ALL CHECKS PASSED"
