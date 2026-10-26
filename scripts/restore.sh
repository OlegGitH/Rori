#!/bin/sh
# Restore an approved local backup only while native writers are stopped.
set -eu
umask 077
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"
file=${1:?usage: scripts/restore.sh BACKUP.sql.gz}
case "$file" in .backup/*.sql.gz) ;; *) echo 'restore accepts only .backup/*.sql.gz' >&2; exit 2;; esac
test -f "$file"
for service in api worker; do
  pid_file=".paro/$service.pid"
  if test -f "$pid_file"; then
    pid=$(cat "$pid_file")
    case "$pid" in ''|*[!0-9]*) echo "Invalid native $service PID; inspect it before restoring." >&2; exit 2;; esac
    if test "$pid" -le 1; then echo "Invalid native $service PID." >&2; exit 2; fi
    if kill -0 "$pid" 2>/dev/null; then
      echo "Restore refused: native $service is still running. Stop native API and worker before restoring the live database. Prefer an isolated restore drill first." >&2
      exit 2
    fi
  fi
done
# Verify/decompress completely before stopping anything or opening the database.
raw=$(mktemp .backup/.restore-XXXXXX)
trap 'rm -f "$raw"' EXIT INT TERM
gzip -dc "$file" > "$raw"
previously_running=$(docker compose ps --status running --services)
restart() {
  rm -f "$raw"
  for service in $previously_running; do
    case "$service" in api|worker) docker compose start "$service" >/dev/null 2>&1 || true;; esac
  done
}
trap restart EXIT INT TERM
docker compose stop api worker
# A decompression or SQL failure cannot silently leave a partial live restore.
docker compose exec -T postgres psql --username postgres --dbname paro --single-transaction --set ON_ERROR_STOP=1 < "$raw"
restart
trap - EXIT INT TERM
