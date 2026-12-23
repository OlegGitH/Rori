#!/bin/sh
set -eu

test -f .env || { echo 'run make configure first' >&2; exit 2; }
set -a
. ./.env
set +a

api_base="${RORI_SMOKE_API_URL:-http://127.0.0.1:${RORI_API_PORT:-8080}}"
console_base="${RORI_SMOKE_CONSOLE_URL:-http://127.0.0.1:${RORI_CONSOLE_PORT:-3000}}"
test -n "${RORI_API_TOKEN:-}" || { echo 'RORI_API_TOKEN is required' >&2; exit 2; }

temporary="$(mktemp -d)"
cleanup() { rm -rf "$temporary"; }
trap cleanup EXIT INT TERM

pass() { printf 'PASS: %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }
fetch() {
  name="$1"
  output="$2"
  shift 2
  if curl --fail --silent --show-error --max-time 15 "$@" >"$output"; then pass "$name"; else fail "$name"; fi
}
check_json() {
  name="$1"
  input="$2"
  program="$3"
  if python3 -c "$program" "$input"; then
    pass "$name"
  else
    printf 'Response excerpt: ' >&2
    head -c 800 "$input" >&2 || true
    printf '\n' >&2
    fail "$name"
  fi
}

fetch "API health endpoint" "$temporary/health.json" "$api_base/healthz"
check_json "API health status is ok" "$temporary/health.json" 'import json,sys; assert json.load(open(sys.argv[1]))["status"] == "ok"'

unauthorized="$(curl --silent --output /dev/null --write-out '%{http_code}' "$api_base/v1/sessions")"
test "$unauthorized" = "401" && pass "Unauthenticated API request is rejected" || fail "Unauthenticated API status: expected 401, got $unauthorized"

fetch "Authenticated identity endpoint" "$temporary/me.json" -H "Authorization: Bearer $RORI_API_TOKEN" "$api_base/v1/auth/me"
check_json "Bootstrap identity is an active administrator" "$temporary/me.json" 'import json,sys; u=json.load(open(sys.argv[1])); assert u["id"] and u["role"] == "admin" and u["status"] == "active"'

fetch "Mission Control login page" "$temporary/login.html" "$console_base/login"
grep -q 'Sign in to Mission Control' "$temporary/login.html" && pass "Mission Control login content" || fail "Mission Control login content"

LOGIN_BODY="$temporary/login.json" RORI_SMOKE_TOKEN="$RORI_API_TOKEN" python3 - <<'PY'
import json, os
with open(os.environ["LOGIN_BODY"], "w", encoding="utf-8") as handle:
    json.dump({"token": os.environ["RORI_SMOKE_TOKEN"]}, handle)
PY
fetch "Mission Control browser login" "$temporary/user.json" \
  -D "$temporary/login.headers" -c "$temporary/cookies" \
  -H 'Content-Type: application/json' --data-binary "@$temporary/login.json" \
  "$console_base/api/auth/login"
check_json "Browser session resolves the administrator" "$temporary/user.json" 'import json,sys; assert json.load(open(sys.argv[1]))["user"]["role"] == "admin"'
grep -qi 'set-cookie: jarvis_access=.*HttpOnly.*SameSite=strict' "$temporary/login.headers" && pass "Browser cookie is HTTP-only and SameSite strict" || fail "Browser cookie security attributes"

fetch "Mission Control snapshot" "$temporary/snapshot.json" -b "$temporary/cookies" "$console_base/api/control-plane/snapshot"
check_json "Snapshot reports a healthy live backend" "$temporary/snapshot.json" 'import json,sys; s=json.load(open(sys.argv[1])); assert s["backendStatus"] == "healthy" and "agents" in s and "totals" in s'

echo 'Smoke checks passed: API and authentication, console sign-in and live snapshot.'
