#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

failures=0

port() {
	value=$(printenv "$1" || true)
	if [ -z "$value" ] && [ -f .env ]; then
		value=$(sed -n "s/^$1=//p" .env | tail -n 1)
	fi
	printf '%s\n' "${value:-$2}"
}
console_url=http://127.0.0.1:$(port RORI_CONSOLE_PORT 3000)
api_url=http://127.0.0.1:$(port RORI_API_PORT 8080)

# Containers that were just started need a moment before they answer.
wait_for() {
	attempts=0
	until curl --fail --silent --max-time 5 "$1" >/dev/null 2>&1; do
		attempts=$((attempts + 1))
		[ "$attempts" -lt 45 ] || return 1
		sleep 2
	done
}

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
	[ "$(ps -p "$pid" -o command=)" = "$root/bin/rorid $service" ]
}

has_api() { has_service api || has_local_process api; }
has_worker() { has_service worker || has_local_process worker; }

has_console() {
	has_service console || curl --fail --silent --show-error --max-time 5 "$console_url/login" >/dev/null
}

if has_service api || has_local_process api; then
	wait_for "$api_url/healthz" || true
fi
if has_service console; then
	wait_for "$console_url/login" || true
fi

echo "Rori system check"
check "configuration" test -s .env
check "vault key" test -s .paro/vault.key
check "Docker daemon" docker info
check "PostgreSQL" has_service postgres
check "Temporal" has_service temporal
check "API service" has_api
check "workflow worker" has_worker
check "web console process" has_console
check "API health" curl --fail --silent --show-error --max-time 5 "$api_url/healthz"
check "console health" curl --fail --silent --show-error --max-time 5 "$console_url/login"

if [ "$failures" -ne 0 ]; then
	echo "$failures check(s) failed. Run 'docker compose ps' and 'make logs' for details." >&2
	exit 1
fi

echo "All services are healthy."
