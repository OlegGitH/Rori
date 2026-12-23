#!/bin/sh
set -eu
test -f .env || { echo 'run make configure first' >&2; exit 2; }
set -a
. ./.env
set +a
# Container/image caches and multi-platform compilers need a separate budget.
# This check runs before even the isolated stack cleanup/provisioning commands.
minimum_free_gib=20
if [ "${RORI_TEST_SKIP_BUILD:-false}" = "true" ]; then minimum_free_gib=2; fi
python3 scripts/check_test_capacity.py --min-free-gib "$minimum_free_gib"
test_project="${RORI_TEST_PROJECT:-paro-integration}"
# Cleanup runs "down --volumes" on this project. Refuse any name that could be
# the developer stack (project "paro" owns the paro_postgres-data volume).
case "$test_project" in
  paro-integration|paro-integration-*|rori-integration|rori-integration-*) ;;
  *) echo "RORI_TEST_PROJECT must start with paro-integration or rori-integration; refusing to delete volumes of '$test_project'." >&2; exit 2 ;;
esac
postgres_port="${TEST_POSTGRES_PORT:-15432}"
api_port="${TEST_API_PORT:-18080}"
cleanup() { docker compose -p "$test_project" -f compose.yaml -f compose.test.yaml down --volumes --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT INT TERM
compose() { docker compose -p "$test_project" -f compose.yaml -f compose.test.yaml "$@"; }
cleanup
if [ "${RORI_TEST_SKIP_BUILD:-false}" = "true" ]; then
  compose up -d --no-build --wait postgres temporal mock-openai
else
  compose build api worker migrate mock-openai
  compose up -d --no-build --wait postgres temporal mock-openai
fi
compose run --rm temporal-namespace
compose run --rm migrate
TEST_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:${postgres_port}/paro?sslmode=disable" go test -count=1 -run Integration ./cmd/rorid
TEST_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:${postgres_port}/paro?sslmode=disable" go test -count=1 -run Integration ./internal/state
TEST_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:${postgres_port}/paro?sslmode=disable" go test -count=1 -run Integration ./internal/durable
TEST_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:${postgres_port}/paro?sslmode=disable" go test -count=1 -run Integration ./internal/api

# Isolated repository tests intentionally leave several queued fixtures. Close
# those fixtures before measuring the deployment concurrency and crash matrix.
compose exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -d paro -c "UPDATE runs SET status='failed',error='integration fixture closed' WHERE status IN ('queued','running','waiting_provider','cancel_requested')" >/dev/null

auth="Authorization: Bearer $RORI_API_TOKEN"
api_base="http://127.0.0.1:${api_port}"

workers_up() {
  compose up -d --wait --scale worker=2 worker
}
workers_crash() {
  compose kill worker >/dev/null
}
expire_attempts() {
  run_id_to_expire=$1
  compose exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -d paro -c "UPDATE generations SET attempt_deadline=now()-interval '1 second' WHERE run_id='${run_id_to_expire}' AND attempt_token IS NOT NULL" >/dev/null
}
create_run() {
  title=$1
  session=$(curl --fail --silent --show-error -H "$auth" -H 'Content-Type: application/json' -d "{\"title\":\"$title\"}" "$api_base/v1/sessions")
  session_id=$(printf '%s' "$session" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
  key="crash-${title}-$(date +%s)-$$"
  submitted=$(curl --fail --silent --show-error -H "$auth" -H 'Content-Type: application/json' -H "Idempotency-Key: $key" -d "{\"session_id\":\"$session_id\",\"message\":\"Investigate durable recovery and return a reviewed result.\"}" "$api_base/v1/runs")
  printf '%s' "$submitted" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])'
}
wait_event_count() {
  event_run_id=$1
  event_type=$2
  expected=$3
  deadline=$(( $(date +%s) + 120 ))
  while :; do
    events=$(curl --fail --silent --show-error -H "$auth" "$api_base/v1/runs/$event_run_id/events?after=0")
    if printf '%s' "$events" | python3 -c "import json,sys; raise SystemExit(0 if sum(e['type'] == '$event_type' for e in json.load(sys.stdin)) >= $expected else 1)"; then return; fi
    test "$(date +%s)" -lt "$deadline" || { echo "timed out waiting for $expected $event_type events on $event_run_id" >&2; exit 1; }
    sleep 0.1
  done
}
# A run also completes when its specialist failed and nothing was reviewed, so
# its final status alone proves little.
assert_reviewed() {
  curl --fail --silent --show-error -H "$auth" "$api_base/v1/jobs?run_id=$1&limit=100" | python3 scripts/check_reviewed_run.py "$1"
}
wait_completed() {
  completed_run_id=$1
  deadline=$(( $(date +%s) + 150 ))
  while :; do
    if run=$(curl --fail --silent --show-error -H "$auth" "$api_base/v1/runs/$completed_run_id" 2>/dev/null); then
      status=$(printf '%s' "$run" | python3 -c 'import json,sys; print(json.load(sys.stdin)["status"])')
      case "$status" in
        completed) printf '%s' "$run" | python3 -c 'import json,sys; assert json.load(sys.stdin)["answer"].strip()'; assert_reviewed "$completed_run_id"; return ;;
        failed|canceled) echo "run ended as $status: $run" >&2; exit 1 ;;
      esac
    fi
    test "$(date +%s)" -lt "$deadline" || { echo "timed out waiting for recovered run $completed_run_id" >&2; exit 1; }
    sleep 0.25
  done
}

# No worker is available when the first run is submitted. Its durable outbox
# remains queued until two workers join the task queue.
compose up -d --wait api
before_first=$(create_run before-first-generation)
sleep 1
queued=$(curl --fail --silent --show-error -H "$auth" "$api_base/v1/runs/$before_first")
printf '%s' "$queued" | python3 -c 'import json,sys; assert json.load(sys.stdin)["status"] == "queued"'
workers_up
wait_completed "$before_first"

# Crash both workers during a provider request. Temporal redelivers the
# unacknowledged activity after its persisted attempt fence expires.
unacknowledged=$(create_run unacknowledged-provider-call)
wait_event_count "$unacknowledged" model.started 1
workers_crash
expire_attempts "$unacknowledged"
workers_up
wait_completed "$unacknowledged"

# A committed provider response is a checkpoint. Restart all durable services
# after the save and ensure another worker reuses it.
saved_response=$(create_run saved-provider-response)
wait_event_count "$saved_response" model.completed 1
compose stop worker api
compose restart postgres temporal
compose up -d --wait postgres temporal api
# The worker can begin the next activity immediately after committing the
# checkpoint. If shutdown interrupts that later request, expire only its stale
# attempt fence; the saved response remains reusable.
expire_attempts "$saved_response"
workers_up
wait_completed "$saved_response"

# Crash after the specialist is durable while the critic is starting. The third
# request is the critic's only if the specialist's job completed first.
critic_boundary=$(create_run specialist-critic-boundary)
wait_event_count "$critic_boundary" job.completed 1
wait_event_count "$critic_boundary" model.started 3
workers_crash
expire_attempts "$critic_boundary"
workers_up
wait_completed "$critic_boundary"

# Crash during final synthesis after specialist and critic outputs are saved.
final_synthesis=$(create_run final-synthesis)
wait_event_count "$final_synthesis" job.completed 2
wait_event_count "$final_synthesis" model.started 4
workers_crash
expire_attempts "$final_synthesis"
workers_up
wait_completed "$final_synthesis"

# Validate the durable invariants across every recovered run. Finalization and
# approval/cancellation races are covered by deterministic workflow and SQL
# integration tests above.
compose exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -d paro >/dev/null <<'SQL'
DO $check$
BEGIN
  IF EXISTS (SELECT 1 FROM generations WHERE attempts > 3) THEN RAISE EXCEPTION 'provider attempt budget exceeded'; END IF;
  IF EXISTS (SELECT job_id FROM results GROUP BY job_id HAVING count(*) > 1) THEN RAISE EXCEPTION 'duplicate result'; END IF;
  IF EXISTS (SELECT run_id,seq FROM events WHERE run_id IS NOT NULL GROUP BY run_id,seq HAVING count(*) > 1) THEN RAISE EXCEPTION 'duplicate event sequence'; END IF;
  IF EXISTS (SELECT 1 FROM runs WHERE organization_id IS NULL) THEN RAISE EXCEPTION 'unscoped run'; END IF;
  IF EXISTS (SELECT 1 FROM runs r JOIN sessions s ON s.id=r.session_id WHERE s.title IN ('before-first-generation','unacknowledged-provider-call','saved-provider-response','specialist-critic-boundary','final-synthesis') AND r.status NOT IN ('completed','failed','canceled')) THEN RAISE EXCEPTION 'non-terminal crash-matrix run'; END IF;
END $check$;
SQL
echo 'Two-worker crash matrix, PostgreSQL, API, Temporal, and full-stack restart checks passed.'
