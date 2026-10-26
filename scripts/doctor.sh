#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

failures=0

check() {
	label=$1
	shift
	if "$@" >/dev/null 2>&1; then
		printf '  [ok] %s\n' "$label"
	else
		printf '  [failed] %s\n' "$label"
		failures=$((failures + 1))
	fi
}

has_service() {
	service=$1
	docker compose ps --status running --services 2>/dev/null | awk -v service="$service" '$0 == service { found = 1 } END { exit !found }'
}

has_local_process() {
	service=$1
	file=".paro/$service.pid"
	[ -f "$file" ] || return 1
	pid=$(cat "$file")
	case "$pid" in ''|*[!0-9]*) return 1 ;; esac
	[ "$pid" -gt 1 ] && kill -0 "$pid" 2>/dev/null || return 1
	[ "$(ps -p "$pid" -o command=)" = "$root/bin/jarvisd $service" ]
}

has_api() { has_service api || has_local_process api; }
has_worker() { has_service worker || has_local_process worker; }

has_console() {
	has_service console || curl --fail --silent --show-error --max-time 5 http://127.0.0.1:3000/login >/dev/null
}

has_radar() {
	has_service radar || curl --fail --silent --show-error --max-time 5 http://127.0.0.1:3100/api/health >/dev/null
}

echo "JARVIS system check"
check "configuration" test -s .env
check "vault key" test -s .paro/vault.key
check "Docker daemon" docker info
check "PostgreSQL" has_service postgres
check "Temporal" has_service temporal
check "API service" has_api
check "workflow worker" has_worker
check "web console process" has_console
check "World Future Radar process" has_radar
check "API health" curl --fail --silent --show-error --max-time 5 http://127.0.0.1:8080/healthz
check "console health" curl --fail --silent --show-error --max-time 5 http://127.0.0.1:3000/login
check "World Future Radar health" curl --fail --silent --show-error --max-time 5 http://127.0.0.1:3100/api/health

if [ "$failures" -ne 0 ]; then
	echo "$failures check(s) failed. Run 'docker compose ps' and 'make logs' for details." >&2
	exit 1
fi

echo "All services are healthy."
