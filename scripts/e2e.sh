#!/bin/sh
set -u

test -f .env || { echo 'run make configure first' >&2; exit 2; }
set -a
. ./.env
set +a

export RORI_E2E_TOKEN="${RORI_E2E_TOKEN:-${RORI_API_TOKEN:-}}"
export RORI_E2E_BASE_URL="${RORI_E2E_BASE_URL:-http://127.0.0.1:3000}"
export RADAR_E2E_BASE_URL="${RADAR_E2E_BASE_URL:-http://127.0.0.1:3100}"
export FLY_BRAIN_E2E_BASE_URL="${FLY_BRAIN_E2E_BASE_URL:-http://127.0.0.1:3200}"
test -n "$RORI_E2E_TOKEN" || { echo 'RORI_E2E_TOKEN or RORI_API_TOKEN is required' >&2; exit 2; }

failures=0

run_suite() {
  name="$1"
  health_url="$2"
  shift 2
  printf '\n=== %s ===\n' "$name"
  if ! curl --fail --silent --show-error --max-time 10 "$health_url" >/dev/null; then
    echo "FAIL: $name preflight could not reach $health_url" >&2
    failures=$((failures + 1))
    return
  fi
  if "$@"; then
    echo "PASS: $name"
  else
    status=$?
    echo "FAIL: $name exited with status $status" >&2
    failures=$((failures + 1))
  fi
}

run_suite "Mission Control browser suite" "$RORI_E2E_BASE_URL/login" sh -c 'cd web && npm run test:e2e'
run_suite "World Future Radar browser suite" "$RADAR_E2E_BASE_URL/api/health" sh -c 'cd web && npx playwright test --config=playwright.radar.config.ts'
run_suite "Fly-Brain browser suite" "$FLY_BRAIN_E2E_BASE_URL/health" sh -c 'cd web && npx playwright test --config=playwright.fly.config.ts'

# The tests can only archive the projects they create; delete those leftovers.
./scripts/purge-e2e-projects.sh || echo 'note: end-to-end test projects were not cleaned up' >&2

if [ "$failures" -ne 0 ]; then
  echo "$failures browser suite(s) failed." >&2
  exit 1
fi
echo 'All browser suites passed.'
