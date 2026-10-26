#!/usr/bin/env bash
# Run source-built services against the existing Docker application database.
set -euo pipefail
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"
mode=${1:-start}
if [[ "$mode" != start && "$mode" != stop ]]; then
  echo "Usage: $0 [start|stop]" >&2
  exit 2
fi

stop_managed() {
  local service=$1 file=".paro/$1.pid" pid command cwd
  [[ -f "$file" ]] || return 0
  read -r pid < "$file"
  if [[ ! "$pid" =~ ^[0-9]+$ ]] || (( pid <= 1 )); then
    echo "Invalid managed PID for $service" >&2; return 1
  fi
  if ! kill -0 "$pid" 2>/dev/null; then rm "$file"; return 0; fi
  command=$(ps -p "$pid" -o command=)
  if [[ "$command" != "$root/bin/jarvisd $service" ]]; then
    # Also recognize the previous local launcher, but only in this repository.
    cwd=$(lsof -a -p "$pid" -d cwd -Fn 2>/dev/null | sed -n 's/^n//p')
    if [[ "$command" != "./bin/jarvisd $service" || "$cwd" != "$root" ]]; then
      echo "Refusing to stop an unrelated process recorded in $file" >&2; return 1
    fi
  fi
  kill -TERM "$pid"
  for ((i=0; i<20; i++)); do
    if ! kill -0 "$pid" 2>/dev/null; then rm "$file"; return 0; fi
    sleep 1
  done
  echo "$service did not finish graceful shutdown; inspect .paro/logs/$service.log" >&2
  return 1
}

if [[ "$mode" == stop ]]; then
  stop_managed worker
  stop_managed api
  echo "Local API and worker stopped. Database and workflow history are retained."
  exit 0
fi

[[ -f .env ]] || { echo "Missing .env; run make configure first." >&2; exit 1; }
set -a
source .env
set +a
python3 - <<'PY'
import os
from urllib.parse import urlparse
url = urlparse(os.environ.get("DATABASE_URL", ""))
if (url.hostname, url.port, url.path, url.username) != ("127.0.0.1", 55433, "/paro", "jarvis"):
    raise SystemExit("Local development requires DATABASE_URL for the existing Docker database at 127.0.0.1:55433/paro; no temporary database is created.")
if os.environ.get("JARVIS_ENV") == "production":
    raise SystemExit("Use the deployment configuration for production, not this local development launcher.")
PY
docker info >/dev/null
docker volume inspect paro_postgres-data >/dev/null || {
  echo "The existing paro_postgres-data volume is missing. Restore it or explicitly initialize a new installation; refusing to silently create an empty workspace." >&2
  exit 1
}
mkdir -p bin .paro/logs
go build -o bin/jarvisd ./cmd/jarvisd
docker compose stop api worker console
# The old static Fly-Brain image cannot enforce project access policies, and
# starting Radar with --no-build would otherwise serve whatever image was last
# built (it served 0.1.0 while the source was 0.1.4). Rebuild both from source.
docker compose -f compose.yaml -f compose.local-dev.yaml build fly-brain radar
docker compose -f compose.yaml -f compose.local-dev.yaml up -d --no-deps --no-build --wait --wait-timeout 60 postgres redis temporal radar fly-brain
stop_managed worker
stop_managed api
python3 - <<'PY'
import os, subprocess
from urllib.parse import quote
env = os.environ.copy()
env["DATABASE_URL"] = "postgres://postgres:" + quote(env["POSTGRES_PASSWORD"], safe="") + "@127.0.0.1:55433/paro?sslmode=disable"
raise SystemExit(subprocess.run(["./bin/jarvisd", "migrate"], env=env).returncode)
PY
export JARVIS_LISTEN=127.0.0.1:8080
export JARVIS_INSTALLER_DIR="$root/bin/device"
python3 - <<'PYLAUNCH'
import subprocess
from pathlib import Path
binary = str(Path("bin/jarvisd").resolve())
for service in ("api", "worker"):
    path = Path(".paro/logs") / (service + ".log")
    with path.open("ab", buffering=0) as log:
        process = subprocess.Popen([binary, service], stdin=subprocess.DEVNULL,
                                   stdout=log, stderr=subprocess.STDOUT,
                                   start_new_session=True)
    path.chmod(0o600)
    Path(".paro/" + service + ".pid").write_text(str(process.pid) + "\n")
PYLAUNCH
for ((i=0; i<30; i++)); do
  if curl --fail --silent --max-time 2 http://127.0.0.1:8080/readyz >/dev/null; then
    echo "API ready at http://127.0.0.1:8080; existing projects and workflows use the persistent Docker volume."
    echo "Worker log: .paro/logs/worker.log. Start the source console with make web-dev."
    exit 0
  fi
  sleep 1
done
echo "API did not become ready; inspect .paro/logs/api.log and .paro/logs/worker.log." >&2
exit 1
