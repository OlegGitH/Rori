#!/bin/sh
set -eu

test -f .env || { echo 'run make configure first' >&2; exit 2; }
set -a
. ./.env
set +a

api_base="${JARVIS_SMOKE_API_URL:-http://127.0.0.1:8080}"
console_base="${JARVIS_SMOKE_CONSOLE_URL:-http://127.0.0.1:3000}"
radar_base="${JARVIS_SMOKE_RADAR_URL:-http://127.0.0.1:3100}"
fly_brain_base="${JARVIS_SMOKE_FLY_BRAIN_URL:-http://127.0.0.1:3200}"
test -n "${JARVIS_API_TOKEN:-}" || { echo 'JARVIS_API_TOKEN is required' >&2; exit 2; }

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

fetch "Authenticated identity endpoint" "$temporary/me.json" -H "Authorization: Bearer $JARVIS_API_TOKEN" "$api_base/v1/auth/me"
check_json "Bootstrap identity is an active administrator" "$temporary/me.json" 'import json,sys; u=json.load(open(sys.argv[1])); assert u["id"] and u["role"] == "admin" and u["status"] == "active"'

fetch "Mission Control login page" "$temporary/login.html" "$console_base/login"
grep -q 'Sign in to Mission Control' "$temporary/login.html" && pass "Mission Control login content" || fail "Mission Control login content"

LOGIN_BODY="$temporary/login.json" JARVIS_SMOKE_TOKEN="$JARVIS_API_TOKEN" python3 - <<'PY'
import json, os
with open(os.environ["LOGIN_BODY"], "w", encoding="utf-8") as handle:
    json.dump({"token": os.environ["JARVIS_SMOKE_TOKEN"]}, handle)
PY
fetch "Mission Control browser login" "$temporary/user.json" \
  -D "$temporary/login.headers" -c "$temporary/cookies" \
  -H 'Content-Type: application/json' --data-binary "@$temporary/login.json" \
  "$console_base/api/auth/login"
check_json "Browser session resolves the administrator" "$temporary/user.json" 'import json,sys; assert json.load(open(sys.argv[1]))["user"]["role"] == "admin"'
grep -qi 'set-cookie: jarvis_access=.*HttpOnly.*SameSite=strict' "$temporary/login.headers" && pass "Browser cookie is HTTP-only and SameSite strict" || fail "Browser cookie security attributes"

fetch "Mission Control snapshot" "$temporary/snapshot.json" -b "$temporary/cookies" "$console_base/api/control-plane/snapshot"
check_json "Snapshot reports a healthy live backend" "$temporary/snapshot.json" 'import json,sys; s=json.load(open(sys.argv[1])); assert s["source"] == "live" and s["backendStatus"] == "healthy" and "agents" in s and "totals" in s'

fetch "Radar backend overview" "$temporary/radar-api.json" -H "Authorization: Bearer $JARVIS_API_TOKEN" "$api_base/v1/radar?period=7d"
check_json "Radar seed lineage and domain inventory" "$temporary/radar-api.json" 'import json,sys; r=json.load(open(sys.argv[1])); assert r["dataset"] == "seeded_milestone_1" and len(r["domains"]) >= 12 and r["counts"]["active_events"] >= 12 and isinstance(r["developments"], list)'

fetch "Radar application health" "$temporary/radar-health.json" "$radar_base/api/health"
check_json "Radar application identity" "$temporary/radar-health.json" 'import json,sys; h=json.load(open(sys.argv[1])); assert h["status"] == "ok" and h["application"] == "world-future-radar"'

# Fly-Brain 0.1.2+ serves JSON health from its Node server (the old static image returned plain "ok").
fetch "Fly-Brain health endpoint" "$temporary/fly-brain-health.json" "$fly_brain_base/health"
check_json "Fly-Brain application identity" "$temporary/fly-brain-health.json" 'import json,sys; h=json.load(open(sys.argv[1])); assert h["status"] == "ok" and h["app"] == "fly-brain"'

fetch "Radar browser login" "$temporary/radar-user.json" \
  -D "$temporary/radar-login.headers" -c "$temporary/radar-cookies" \
  -H 'Content-Type: application/json' --data-binary "@$temporary/login.json" \
  "$radar_base/api/auth/login"
grep -qi 'set-cookie: radar_access=.*HttpOnly.*SameSite=strict' "$temporary/radar-login.headers" && pass "Radar cookie is HTTP-only and SameSite strict" || fail "Radar cookie security attributes"

fetch "Radar forecast detail" "$temporary/radar-forecast.json" -b "$temporary/radar-cookies" "$radar_base/api/radar/forecasts/enterprise-agent-control"
check_json "Radar forecast history and opposing evidence" "$temporary/radar-forecast.json" 'import json,sys; f=json.load(open(sys.argv[1])); assert f["ref"].startswith("FRC-") and len(f["history"]) >= 2 and {e["stance"] for e in f["evidence"]} == {"supports","contradicts"}'

fetch "Radar project telemetry" "$temporary/project-app.json" -b "$temporary/cookies" "$console_base/api/control-plane/project-apps/world-future-radar"
check_json "Radar project telemetry is online" "$temporary/project-app.json" 'import json,sys; a=json.load(open(sys.argv[1])); assert a["status"] == "online" and a["counts"]["domains"] >= 12 and a["public_url"].endswith("/radar")'

fetch "Fly-Brain project telemetry" "$temporary/fly-brain-project.json" -b "$temporary/cookies" "$console_base/api/control-plane/project-apps/fly-brain"
# 0.1.2+ persists private ideas; the workspace starts empty until an explicit import, so no fixed count.
check_json "Fly-Brain project telemetry is online" "$temporary/fly-brain-project.json" 'import json,sys; a=json.load(open(sys.argv[1])); assert a["status"] == "online" and a["data_source"] == "persisted_user_ideas" and isinstance(a["counts"]["ideas"], int) and a["counts"]["ideas"] >= 0 and a["public_url"].endswith(":3200")'

echo 'Smoke checks passed: API/auth, console, independent Radar and Fly-Brain apps, project telemetry, and persisted radar lineage.'
