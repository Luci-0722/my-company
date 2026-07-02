#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d)"
TEST_ROOT_DIR="$TMP_DIR/project"
BACKEND_PORT=""
FRONTEND_PORT=""
DUMMY_PID=""

cleanup() {
  if [[ -n "$BACKEND_PORT" && -n "$FRONTEND_PORT" ]]; then
    NOCODE_PORT="$BACKEND_PORT" WEB_PORT="$FRONTEND_PORT" "$TMP_DIR/dev.sh" stop >/dev/null 2>&1 || true
  fi
  if [[ -n "$DUMMY_PID" ]]; then
    kill -9 "$DUMMY_PID" >/dev/null 2>&1 || true
  fi
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

read -r BACKEND_PORT FRONTEND_PORT < <(python3 - <<'PY'
import socket

ports = []
for _ in range(2):
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    ports.append(sock.getsockname()[1])
    sock.close()
print(*ports)
PY
)

mkdir -p "$TMP_DIR/bin" "$TMP_DIR/state" "$TEST_ROOT_DIR"

DUMMY_PID="$(python3 - "$BACKEND_PORT" <<'PY'
import os
import subprocess
import sys
import textwrap

code = textwrap.dedent("""
import signal
import socket
import sys
import time

signal.signal(signal.SIGTERM, lambda signum, frame: None)
sock = socket.socket()
sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
sock.bind(("127.0.0.1", int(sys.argv[1])))
sock.listen()
while True:
    time.sleep(1)
""")

process = subprocess.Popen(
    [sys.executable, "-c", code, sys.argv[1]],
    stdin=subprocess.DEVNULL,
    stdout=subprocess.DEVNULL,
    stderr=subprocess.DEVNULL,
    start_new_session=True,
)
print(process.pid)
PY
)"

for _ in $(seq 1 40); do
  if lsof -tiTCP:"$BACKEND_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
    break
  fi
  sleep 0.1
done

cat > "$TMP_DIR/bin/go" <<'SH'
#!/usr/bin/env bash
if [[ "$*" != "run -tags nocode_dev ./cmd/nocode" ]]; then
  echo "unexpected go args: $*" >&2
  exit 64
fi
python3 - <<'PY'
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            payload = json.dumps({"status": "ok"}).encode()
            self.send_response(200)
            self.send_header("content-type", "application/json")
            self.send_header("content-length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)
            return
        self.send_response(404)
        self.end_headers()
    def log_message(self, *_args):
        pass

HTTPServer(("127.0.0.1", int(os.environ["NOCODE_PORT"])), Handler).serve_forever()
PY
SH

cat > "$TMP_DIR/bin/npm" <<'SH'
#!/usr/bin/env bash
python3 - <<'PY'
import os
from http.server import BaseHTTPRequestHandler, HTTPServer

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        payload = b"ok"
        self.send_response(200)
        self.send_header("content-type", "text/plain")
        self.send_header("content-length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)
    def log_message(self, *_args):
        pass

HTTPServer(("127.0.0.1", int(os.environ["WEB_PORT"])), Handler).serve_forever()
PY
SH
chmod +x "$TMP_DIR/bin/go" "$TMP_DIR/bin/npm"

python3 - "$ROOT_DIR/scripts/dev.sh" "$TMP_DIR/dev.sh" "$TEST_ROOT_DIR" "$TMP_DIR/state" <<'PY'
from pathlib import Path
import sys

source, target, root, state = map(Path, sys.argv[1:])
text = source.read_text()
text = text.replace('ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"', f'ROOT_DIR="{root}"')
text = text.replace('STATE_DIR="$ROOT_DIR/.nocode/dev"', f'STATE_DIR="{state}"')
target.write_text(text)
target.chmod(0o755)
PY

PATH="$TMP_DIR/bin:$PATH" DEV_HTTP_ATTEMPTS=20 NOCODE_PORT="$BACKEND_PORT" WEB_PORT="$FRONTEND_PORT" "$TMP_DIR/dev.sh" restart
DUMMY_PID=""
curl -fsS "http://127.0.0.1:$BACKEND_PORT/health" >/dev/null
curl -fsS "http://127.0.0.1:$FRONTEND_PORT/" >/dev/null
