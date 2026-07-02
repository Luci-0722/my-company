#!/usr/bin/env bash
set -euo pipefail

# 本地开发一键启停脚本。
# 默认同时管理 Go 后端和 Vite 前端，可通过环境变量覆盖端口：
# NOCODE_PORT=8765 WEB_PORT=5173 scripts/dev.sh start

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STATE_DIR="$ROOT_DIR/.nocode/dev"
BACKEND_PID_FILE="$STATE_DIR/backend.pid"
FRONTEND_PID_FILE="$STATE_DIR/frontend.pid"
BACKEND_LOG="$STATE_DIR/backend.log"
FRONTEND_LOG="$STATE_DIR/frontend.log"
BACKEND_PORT="${NOCODE_PORT:-8765}"
WEB_PORT="${WEB_PORT:-5173}"
HOST="${NOCODE_HOST:-127.0.0.1}"

mkdir -p "$STATE_DIR"

usage() {
  cat <<EOF
用法:
  scripts/dev.sh start      启动后端和前端
  scripts/dev.sh stop       停止后端和前端
  scripts/dev.sh restart    重启后端和前端
  scripts/dev.sh status     查看运行状态

地址:
  后端: http://$HOST:$BACKEND_PORT
  前端: http://127.0.0.1:$WEB_PORT/

日志:
  $BACKEND_LOG
  $FRONTEND_LOG
EOF
}

pid_is_running() {
  local pid="${1:-}"
  [[ -n "$pid" ]] && kill -0 "$pid" >/dev/null 2>&1
}

pid_from_file() {
  local file="$1"
  if [[ -f "$file" ]]; then
    tr -d '[:space:]' < "$file"
  fi
  return 0
}

port_pid() {
  local port="$1"
  lsof -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null | head -n 1 || true
}

current_pgid() {
  ps -o pgid= -p "$$" 2>/dev/null | tr -d '[:space:]'
}

process_pgid() {
  local pid="$1"
  ps -o pgid= -p "$pid" 2>/dev/null | tr -d '[:space:]'
}

process_cwd() {
  local pid="$1"
  lsof -a -p "$pid" -d cwd -Fn 2>/dev/null | sed -n 's/^n//p' | head -n 1 || true
}

signal_process() {
  local pid="$1"
  local signal="$2"
  local pgid
  pgid="$(process_pgid "$pid")"
  if [[ -n "$pgid" && "$pgid" != "$(current_pgid)" && "$pgid" != "1" ]]; then
    kill "-$signal" "-$pgid" >/dev/null 2>&1 || true
    return 0
  fi
  kill "-$signal" "$pid" >/dev/null 2>&1 || true
}

backend_command_pids() {
  pgrep -f 'go run ./cmd/nocode' 2>/dev/null || true
}

wait_for_http() {
  local url="$1"
  local label="$2"
  local attempts="${DEV_HTTP_ATTEMPTS:-360}"
  for _ in $(seq 1 "$attempts"); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      echo "$label 已就绪: $url"
      return 0
    fi
    sleep 0.25
  done
  echo "$label 启动后暂未响应，请查看日志。" >&2
  return 1
}

stop_backend_commands() {
  local pid
  local found=0
  for pid in $(backend_command_pids); do
    if [[ "$pid" == "$$" || "$(process_cwd "$pid")" != "$ROOT_DIR" ]]; then
      continue
    fi
    found=1
    echo "停止遗留后端启动进程: PID ${pid}"
    signal_process "$pid" "TERM"
  done
  if [[ "$found" == "0" ]]; then
    return 0
  fi
  for _ in $(seq 1 40); do
    found=0
    for pid in $(backend_command_pids); do
      if [[ "$pid" != "$$" && "$(process_cwd "$pid")" == "$ROOT_DIR" ]]; then
        found=1
        break
      fi
    done
    if [[ "$found" == "0" ]]; then
      return 0
    fi
    sleep 0.1
  done
  for pid in $(backend_command_pids); do
    if [[ "$pid" == "$$" || "$(process_cwd "$pid")" != "$ROOT_DIR" ]]; then
      continue
    fi
    echo "后端启动进程未正常退出，强制停止: PID ${pid}"
    signal_process "$pid" "9"
  done
}

wait_for_port_free() {
  local port="$1"
  local label="$2"
  local pid
  for _ in $(seq 1 40); do
    pid="$(port_pid "$port")"
    if [[ -z "$pid" ]]; then
      return 0
    fi
    sleep 0.1
  done
  pid="$(port_pid "$port")"
  if [[ -n "$pid" ]]; then
    echo "${label} 端口 ${port} 仍被 PID ${pid} 占用，强制停止。" >&2
    signal_process "$pid" "9"
  fi
  for _ in $(seq 1 20); do
    pid="$(port_pid "$port")"
    if [[ -z "$pid" ]]; then
      return 0
    fi
    sleep 0.1
  done
  pid="$(port_pid "$port")"
  if [[ -n "$pid" ]]; then
    echo "${label} 端口 ${port} 未能释放，仍被 PID ${pid} 占用。" >&2
    return 1
  fi
}

spawn_detached() {
  local pid_file="$1"
  local log_file="$2"
  shift 2
  python3 - "$ROOT_DIR" "$pid_file" "$log_file" "$@" <<'PY'
import os
import subprocess
import sys

cwd, pid_file, log_file, *cmd = sys.argv[1:]
os.makedirs(os.path.dirname(log_file), exist_ok=True)
with open(log_file, "ab", buffering=0) as log:
    process = subprocess.Popen(
        cmd,
        cwd=cwd,
        stdin=subprocess.DEVNULL,
        stdout=log,
        stderr=subprocess.STDOUT,
        start_new_session=True,
    )
with open(pid_file, "w", encoding="utf-8") as handle:
    handle.write(str(process.pid))
PY
}

ensure_port_free() {
  local port="$1"
  local label="$2"
  local pid
  pid="$(port_pid "$port")"
  if [[ -n "$pid" ]]; then
    echo "$label 端口 $port 已被 PID $pid 占用，请先运行 scripts/dev.sh stop 或手动处理。" >&2
    return 1
  fi
}

start_backend() {
  local pid
  pid="$(pid_from_file "$BACKEND_PID_FILE")"
  if pid_is_running "$pid"; then
    echo "后端已在运行: PID ${pid}"
    return 0
  fi
  rm -f "$BACKEND_PID_FILE"
  ensure_port_free "$BACKEND_PORT" "后端"
  echo "启动后端: http://$HOST:$BACKEND_PORT"
  spawn_detached "$BACKEND_PID_FILE" "$BACKEND_LOG" env "NOCODE_HOST=$HOST" "NOCODE_PORT=$BACKEND_PORT" go run -tags nocode_dev ./cmd/nocode
}

start_frontend() {
  local pid
  pid="$(pid_from_file "$FRONTEND_PID_FILE")"
  if pid_is_running "$pid"; then
    echo "前端已在运行: PID ${pid}"
    return 0
  fi
  rm -f "$FRONTEND_PID_FILE"
  ensure_port_free "$WEB_PORT" "前端"
  echo "启动前端: http://127.0.0.1:$WEB_PORT/"
  spawn_detached "$FRONTEND_PID_FILE" "$FRONTEND_LOG" npm --prefix web run dev -- --host 127.0.0.1 --port "$WEB_PORT" --strictPort
}

stop_by_pid_file() {
  local file="$1"
  local label="$2"
  local pid
  pid="$(pid_from_file "$file")"
  if ! pid_is_running "$pid"; then
    rm -f "$file"
    echo "$label 未运行。"
    return 0
  fi
  echo "停止 ${label}: PID ${pid}"
  signal_process "$pid" "TERM"
  for _ in $(seq 1 20); do
    if ! pid_is_running "$pid"; then
      rm -f "$file"
      return 0
    fi
    sleep 0.1
  done
  echo "${label} 未正常退出，强制停止: PID ${pid}"
  signal_process "$pid" "9"
  rm -f "$file"
}

stop_port_process() {
  local port="$1"
  local label="$2"
  local pid
  while true; do
    pid="$(port_pid "$port")"
    if [[ -z "$pid" ]]; then
      return 0
    fi
    echo "停止占用 ${label} 端口 ${port} 的进程: PID ${pid}"
    signal_process "$pid" "TERM"
    wait_for_port_free "$port" "$label"
  done
}

start_all() {
  start_backend
  start_frontend
  wait_for_http "http://$HOST:$BACKEND_PORT/health" "后端"
  wait_for_http "http://127.0.0.1:$WEB_PORT/" "前端"
}

stop_all() {
  stop_by_pid_file "$FRONTEND_PID_FILE" "前端"
  stop_by_pid_file "$BACKEND_PID_FILE" "后端"
  stop_backend_commands
  stop_port_process "$WEB_PORT" "前端"
  stop_port_process "$BACKEND_PORT" "后端"
  stop_backend_commands
  stop_port_process "$BACKEND_PORT" "后端"
}

status_one() {
  local file="$1"
  local port="$2"
  local label="$3"
  local pid
  pid="$(pid_from_file "$file")"
  if pid_is_running "$pid"; then
    echo "${label}: 运行中，PID ${pid}，端口 ${port}"
    return 0
  fi
  pid="$(port_pid "$port")"
  if [[ -n "$pid" ]]; then
    echo "${label}: 端口 ${port} 被 PID ${pid} 占用（非脚本 PID 文件记录）"
    return 0
  fi
  echo "${label}: 未运行"
}

case "${1:-}" in
  start)
    start_all
    ;;
  stop)
    stop_all
    ;;
  restart)
    stop_all
    start_all
    ;;
  status)
    status_one "$BACKEND_PID_FILE" "$BACKEND_PORT" "后端"
    status_one "$FRONTEND_PID_FILE" "$WEB_PORT" "前端"
    ;;
  -h|--help|help|"")
    usage
    ;;
  *)
    echo "未知命令: $1" >&2
    usage
    exit 1
    ;;
esac
