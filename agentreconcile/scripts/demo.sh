#!/usr/bin/env bash
# Runs the required final demonstration (spec section 23) against the Compose
# stack using real Go processes and PostgreSQL. Requires Docker and python3.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -f .env ]] || scripts/dev-env.sh
set -a; source .env; set +a

compose() { docker compose --progress quiet "$@"; }
cli() { compose run --rm --no-deps -T -e AR_OPERATOR_TOKEN demo "$@"; }
# field PATH prints one value from a JSON line on stdin, e.g. field decisions.-1.action
field() { python3 -c '
import json, sys
v = json.loads(sys.stdin.readline())
for k in sys.argv[1].split("."):
    v = v[int(k)] if k.lstrip("-").isdigit() else v[k]
print(v)' "$1"; }
step() { printf '\n\033[1m== Step %s\033[0m\n' "$*"; }

step "1: start PostgreSQL and AgentReconcile (migrations, API, worker)"
compose up -d --build --wait postgres
compose up -d --wait api
step "2: start the synthetic ticket provider"
compose up -d --wait ticketlab worker

step "3-8: create a ticket; the provider commits it and drops the response"
lost="$(cli demo --scenario=lost_response)"
echo "$lost"
id="$(echo "$lost" | field operation_id)"
echo "attempt transports: $(echo "$lost" | field attempt_transports)   (ambiguous = response lost, outcome uncertain)"
echo "audit trail:        $(echo "$lost" | field audit_trail)"
echo "committed tickets at the provider: $(echo "$lost" | field committed_tickets)   (no duplicate was created)"
before="$(cli operations inspect "$id")"

step "9: restart AgentReconcile and check the durable history"
compose restart api worker
compose up -d --wait api
after="$(cli operations inspect "$id")"
python3 - "$before" "$after" <<'PY'
import json, sys
b, a = (json.loads(x) for x in sys.argv[1:3])
same = b["operation"]["state"] == a["operation"]["state"] and b["operation"]["version"] == a["operation"]["version"] and len(b["events"]) == len(a["events"])
print("state %s, version %d, %d audit events before and after restart: %s" % (a["operation"]["state"], a["operation"]["version"], len(a["events"]), "unchanged" if same else "CHANGED"))
sys.exit(0 if same else 1)
PY

echo "restart while an operation is in flight (provider write not yet visible):"
cli demo --scenario=eventual > /tmp/agentreconcile-eventual.$$ &
waiter=$!
sleep 3
compose restart worker api
wait "$waiter"
cat /tmp/agentreconcile-eventual.$$; rm -f /tmp/agentreconcile-eventual.$$

step "10: provider without idempotency or lookup: UNKNOWN is preserved, never retried"
unknown="$(cli demo --scenario=unknown)"
echo "$unknown"
uid="$(echo "$unknown" | field operation_id)"
echo "dispatch attempts: $(echo "$unknown" | field dispatch_attempts); decisions: $(echo "$unknown" | field decisions.-1.action)"

echo
echo "An operator who confirms the ticket out-of-band can attest it (version-bound, audited):"
version="$(cli operations inspect "$uid" | field operation.version)"
cli operations approve "$uid" --action=attest_completed --version="$version" --reason="ticket seen in provider console" --entity=TICKET-DEMO | field state
echo
echo "Demonstration complete. Stop with: docker compose down   (add -v to delete data)"
