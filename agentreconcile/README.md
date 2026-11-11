# AgentReconcile

**Verified business actions for AI agents.** Know whether an action your agent
took actually happened. Detect ambiguous outcomes, avoid unsafe duplicate
execution, and recover from failures without blindly repeating business
operations.

An agent asks a ticket API to create ticket #7582. The ticket is created, but
the HTTP response is lost. The agent sees a timeout; a naive retry creates a
second ticket. AgentReconcile keeps the logical operation's identity, records
what was attempted, independently checks what exists at the provider, and only
retries when the evidence or the provider's guarantees make a retry safe.

```
agent ──POST /v1/operations──▶ journal (PostgreSQL) ──▶ worker ──▶ provider adapter
                                    ▲                    │           │ execute / verify
                                    └── evidence + decision (one transaction) ◀┘
                              COMPLETED · CONFIRMED_NOT_APPLIED · DUPLICATE_DETECTED
                              UNKNOWN (recheck) · MANUAL_REVIEW (human decides)
```

## What it guarantees — and what it does not

AgentReconcile does **not** provide exactly-once execution of external side
effects. No system can do that without cooperation from the provider. It
provides:

| Guarantee | Mechanism |
|---|---|
| One logical operation per `(tenant, idempotency_key)`, however many times it is submitted | PostgreSQL unique constraint; a different payload under the same key is rejected with `409` |
| At most one worker dispatches an operation at a time | `FOR UPDATE SKIP LOCKED` claims, leases, and a fencing counter checked on every write |
| An interrupted dispatch is never blindly re-sent | An expired dispatch lease always leads to *verification*, never straight to re-execution |
| `COMPLETED` is backed by evidence | Stored provider observation of a matching entity (or an explicit, audited operator attestation) |
| Uncertainty is reported as uncertainty | `UNKNOWN` and `MANUAL_REVIEW` are first-class states; a timeout is never treated as failure |
| Retries happen only when demonstrably safe | Native provider idempotency, provider proof that earlier attempts did not apply, or proof that no connection was ever made |
| Bounded work | Per-operation attempt budget (≤ 3), verification budget (≤ 20 checks), deadline, exponential backoff with jitter |

The full list of guarantees, assumptions and known limitations is in
[docs/guarantees-and-limitations.md](docs/guarantees-and-limitations.md).

## Quick start (Docker Compose)

Requirements: Docker with Compose v2 and `python3` (used by the demo script to
read JSON).

```sh
make env     # writes .env with random local credentials (mode 600, git-ignored)
make demo    # builds, starts the stack and runs the full demonstration
```

`make demo` runs [scripts/demo.sh](scripts/demo.sh) with real processes and
PostgreSQL. Here is an excerpt from a real run (IDs shortened):

```text
== Step 3-8: create a ticket; the provider commits it and drops the response
PASS lost_response provider=plain  state=COMPLETED     dispatches=1 checks=1 committed_tickets=1
attempt transports: ['ambiguous']   (ambiguous = response lost, outcome uncertain)
audit trail:        ['operation_registered', 'operation_ready', 'execution_claimed', 'attempt_started',
                     'attempt_became_ambiguous', 'execution_claimed', 'verification_performed', 'operation_reconciled']
committed tickets at the provider: 1   (no duplicate was created)

== Step 9: restart AgentReconcile and check the durable history
state COMPLETED, version 5, 8 audit events before and after restart: unchanged
PASS eventual      provider=plain  state=COMPLETED     dispatches=1 checks=4 committed_tickets=1

== Step 10: provider without idempotency or lookup: UNKNOWN is preserved, never retried
PASS unknown       provider=opaque state=MANUAL_REVIEW dispatches=1 checks=2 committed_tickets=1
```

The stack listens on loopback only: API `127.0.0.1:8091`, synthetic ticket
provider `127.0.0.1:8092`, worker metrics `127.0.0.1:9091`. Stop it with
`docker compose down` (add `-v` to delete the data).

## Use it from an agent

Register the intended action, then poll for a settled state. Registering is
**not** execution; the response is `202 Accepted`.

```sh
curl -s -X POST http://127.0.0.1:8091/v1/operations \
  -H "Authorization: Bearer $AR_API_TOKEN" -H 'Content-Type: application/json' \
  -d '{"workflow_id":"support-agent","idempotency_key":"run-42-step-3","provider":"plain",
       "operation_type":"ticket.create","correlation_id":"run-42",
       "payload":{"customer_reference":"104","title":"Failed payment","body":"Card declined."},
       "verification_policy":{}}'
```

Re-sending the same request with the same key returns the same operation. That
is the safe way for an agent to retry. Reference clients:

- Go: [`pkg/client`](pkg/client/client.go) (typed client with `Wait`), example in
  [examples/go-agent](examples/go-agent/main.go)
- Python (standard library only): [examples/python-agent](examples/python-agent/agent.py)

```sh
set -a; source .env; set +a
go run ./examples/go-agent -case lost_response
python3 examples/python-agent/agent.py --case unknown
```

## Providers

A provider adapter executes the action and independently verifies its outcome.
Each adapter **declares** what its provider guarantees, and recovery policy
follows from that declaration.

| Provider | Native idempotency | Lookup | Proof of non-application | Notes |
|---|---|---|---|---|
| `native` (lab) | yes | yes | yes | retries after ambiguity are protected by the provider |
| `plain` (lab) | no | yes | yes, via the provider's request ledger | lost responses are resolved by lookup |
| `opaque` (lab) | no | no | no | ambiguity can only end in `MANUAL_REVIEW` |
| `github` | no | yes (issue listing) | no | real connector; tested against a fake GitHub API only, see below |
| `stripe` | yes (`Idempotency-Key`) | yes (refund listing) | no | real connector for `refund.create`; tested against a fake Stripe API only |

The lab providers live in the synthetic ticket service (`agentreconcile
mock-ticket`), which supports controlled faults: lost responses, commit-then-error,
pre-commit rejection, `503`, `429` with `Retry-After`, delayed write visibility,
pre-existing duplicates, and stale, contradictory or unavailable verification.
See [docs/connectors.md](docs/connectors.md).

The two real connectors show both recovery paths. GitHub cannot deduplicate, so
a lost response is resolved only by finding the issue, or by a human. Stripe
deduplicates by idempotency key, so a lost refund response is retried under the
same key and the customer is refunded once:

```sh
curl -s -X POST http://127.0.0.1:8091/v1/operations \
  -H "Authorization: Bearer $AR_API_TOKEN" -H 'Content-Type: application/json' \
  -d '{"workflow_id":"support-agent","idempotency_key":"run-42-refund","provider":"stripe",
       "operation_type":"refund.create",
       "payload":{"payment_intent":"pi_3Example","amount":2500,"reason":"requested_by_customer"},
       "verification_policy":{}}'
```

## Testing

```sh
make test                                   # unit tests, no database
AR_TEST_DATABASE_URL=postgres://…/agentreconcile_test make test-integration
AR_TEST_DATABASE_URL=… make test-race       # race detector in a Linux container
```

The integration suite runs a 22-scenario fault-injection matrix against real
PostgreSQL and a real HTTP provider. It also kills real worker processes at
exact boundaries (before dispatch, after the provider commits, after
verification) and checks the recovered state and the provider's actual
side-effect count. The results of each scenario are documented in
[docs/failure-semantics.md](docs/failure-semantics.md), and the latest
executed results are recorded in [docs/test-report.md](docs/test-report.md).

These are **laboratory** results against a synthetic provider. They show the
designed behaviour, not production reliability.

## Documentation

- [Quick start](docs/quickstart.md) — reproduce a lost response by hand
- [Architecture](docs/architecture.md) — components, crash windows, transactions
- [State machine](docs/state-machine.md) — states, transitions, terminal states
- [Failure semantics](docs/failure-semantics.md) — every fault scenario and its outcome
- [Guarantees and limitations](docs/guarantees-and-limitations.md)
- [HTTP API](docs/api.md) — endpoints, schemas, error codes, idempotency
- [Connectors](docs/connectors.md) — adapter interface and capability declarations
- [Security model](docs/security.md)
- [Operations](docs/operations.md) — configuration, metrics, manual review
- [Architecture decision records](docs/adr/)
- [How it compares](docs/comparison.md) — workflow engines, idempotency keys, agent frameworks
- [Roadmap](docs/roadmap.md) · [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md)

## License

Apache License 2.0; see [LICENSE](LICENSE) and the [reasoning](docs/license.md).

## Status

Version 0.2.0, an MVP. The core runs as one API process and one or more worker
processes sharing a PostgreSQL database. There is no dashboard, and no LLM is
used or needed. AI assistance may later *explain* evidence, but it is never the
source of truth for whether an action happened.
