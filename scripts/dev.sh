#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FRONTEND_DIR="${NOCODE_FRONTEND_DIR:-/Users/lucheng/Projects/nocode_agent/web}"
GO_BIN="${GO_BIN:-/Users/lucheng/sdk/go1.26.3/bin/go}"
BACKEND_HOST="${NOCODE_HOST:-127.0.0.1}"
BACKEND_PORT="${NOCODE_PORT:-8765}"
FRONTEND_PORT="${NOCODE_WEB_PORT:-5174}"
STATE_PATH="${NOCODE_STATE_PATH:-$ROOT_DIR/.nocode/state.json}"
CONFIG_PATH="${NOCODE_CONFIG_PATH:-}"

backend_pid=""
frontend_pid=""

cleanup() {
  local exit_code=$?
  trap - EXIT INT TERM
  echo
  echo "Stopping NoCode dev stack..."
  if [[ -n "$frontend_pid" ]] && kill -0 "$frontend_pid" 2>/dev/null; then
    kill "$frontend_pid" 2>/dev/null || true
  fi
  if [[ -n "$backend_pid" ]] && kill -0 "$backend_pid" 2>/dev/null; then
    kill "$backend_pid" 2>/dev/null || true
  fi
  wait "$frontend_pid" 2>/dev/null || true
  wait "$backend_pid" 2>/dev/null || true
  exit "$exit_code"
}

trap cleanup EXIT INT TERM

require_file() {
  if [[ ! -e "$1" ]]; then
    echo "Missing required path: $1" >&2
    exit 1
  fi
}

require_file "$GO_BIN"
require_file "$FRONTEND_DIR/package.json"

mkdir -p "$(dirname "$STATE_PATH")"

echo "Starting NoCode Go backend..."
echo "  Backend:  http://$BACKEND_HOST:$BACKEND_PORT"
echo "  Frontend: http://127.0.0.1:$FRONTEND_PORT"
echo "  State:    $STATE_PATH"
echo

(
  cd "$ROOT_DIR"
  export NOCODE_HOST="$BACKEND_HOST"
  export NOCODE_PORT="$BACKEND_PORT"
  export NOCODE_STATE_PATH="$STATE_PATH"
  if [[ -n "$CONFIG_PATH" ]]; then
    export NOCODE_CONFIG_PATH="$CONFIG_PATH"
  fi
  exec "$GO_BIN" run ./cmd/nocode
) &
backend_pid=$!

(
  cd "$FRONTEND_DIR"
  export VITE_NOCODE_API_BASE="http://$BACKEND_HOST:$BACKEND_PORT"
  exec npm run dev -- --port "$FRONTEND_PORT"
) &
frontend_pid=$!

while true; do
  if ! kill -0 "$backend_pid" 2>/dev/null; then
    wait "$backend_pid"
    exit $?
  fi
  if ! kill -0 "$frontend_pid" 2>/dev/null; then
    wait "$frontend_pid"
    exit $?
  fi
  sleep 1
done
