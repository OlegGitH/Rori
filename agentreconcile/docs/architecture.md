# Architecture

AgentReconcile is a modular monolith: one Go binary that runs as an API process
and as one or more worker processes, all sharing one PostgreSQL database.
There is no message broker, cache or service mesh; PostgreSQL is both the
journal and the work queue.

```
AI agent / automation
   │  POST /v1/operations (scoped bearer credential)
   ▼
HTTP API (internal/httpapi) ──────────────┐
   │ Register: one transaction             │ GET state, attempts, observations,
   ▼                                       │ decisions, audit events
Operation journal (internal/postgres) ◀────┘
   │ Claim: FOR UPDATE SKIP LOCKED, lease, fence, dispatch intent, audit
   ▼
Worker (internal/engine) ── no transaction is open during provider I/O ──┐
   │ execute phase                            verify phase              │
   ▼                                          ▼                         │
Provider adapter (internal/provider) ── Execute / Verify / Capabilities  │
   │                                          │                         │
   ▼                                          ▼                         │
External provider                       Outcome evidence                │
                                              │                         │
                              domain.Decide (pure, deterministic) ◀─────┘
                                              │
              FinishVerification: observation + decision + state + audit in one transaction
```

## Packages

| Package | Responsibility |
|---|---|
| `internal/domain` | States, transitions, input normalization, fingerprints, and the pure decision function `Decide` |
| `internal/postgres` | The journal: registration, claims with leases and fencing, fenced step completion, operator controls and approvals, tenant-scoped reads |
| `internal/engine` | Worker loops: claim, call the adapter, persist; bounded concurrency, backoff, graceful drain |
| `internal/provider` | Adapter interface, the synthetic ticket provider (lab server plus client adapter), the GitHub Issues connector |
| `internal/httpapi` | Versioned REST API, scoped credentials, strict JSON decoding, access logs |
| `internal/telemetry` | OpenTelemetry metrics (Prometheus exporter) and tracing (OTLP when configured) |
| `internal/lab` | The fault-injection harness used by tests and `agentreconcile test-failures` |
| `migrations` | Forward-only goose migrations, embedded in the binary |
| `pkg/client` | Public Go client |
| `cmd/agentreconcile` | CLI: serve, worker, migrate, mock-ticket, demo, operations, test-failures, probe |

## The two-transaction step

The database and the provider never share a transaction, and no PostgreSQL
transaction stays open while an HTTP request is in flight.

1. **Claim** (transaction 1). Lock one due row with `FOR UPDATE SKIP LOCKED`.
   Increment `fence`, set `lease_owner` and `lease_until`, choose the phase,
   and for `execute` insert an `execution_attempts` row in state `started`.
   Commit. *The dispatch intent is now durable.*
2. **Provider call** with a timeout of at most half the lease.
3. **Finish** (transaction 2). Re-lock the row, but only if the fence, owner and
   lease still match. Record the attempt result or the evidence and decision,
   advance the state, and write audit events. Commit.

If the fence no longer matches, because the lease expired and another worker
took over or an operator cancelled or approved, the finish step fails with
`ErrStale` and the result is discarded. The provider effect it may have caused
is found later by verification.

## Crash windows

Each window below is covered by a deterministic test that injects the crash at
that exact boundary, both in-process (`internal/lab`) and with a real process
exit (`tests/integration/restart_test.go`).

| Crash point | What is durable | Recovery | Outcome |
|---|---|---|---|
| Before claim commits | nothing new | another claim | normal |
| After claim, before the HTTP request (`before_execute`) | dispatch intent, attempt `started` | lease expires → attempt `abandoned`/`ambiguous` → verify | `plain`: nothing visible and no provider proof for an attempt it never received, so `UNKNOWN` → `MANUAL_REVIEW`, 0 effects. `native`: safe retry, 1 effect. |
| After the provider commits, before the response is persisted (`after_execute`) | dispatch intent | lease expires → verify | verification finds the ticket → `COMPLETED`, 1 effect, no second dispatch |
| After verification, before the decision is persisted (`after_verify`) | previous state | lease expires → verify again | the same decision is reached again from fresh evidence |
| During the finish transaction | either everything or nothing (atomic) | as above | — |

The window that matters most is the one between recording intent and sending
the request. From the journal alone, "crashed just before sending" and
"crashed just after the provider committed" look identical. That is why an
interrupted dispatch is **never** re-executed directly: the worker must first
obtain evidence, and a retry happens only if the decision rules allow it.

## Concurrency model

- Workers claim with `FOR UPDATE SKIP LOCKED`, so different workers never wait
  on the same row, and two of them cannot claim the same operation while a
  lease is live.
- A worker process runs `AR_WORKER_CONCURRENCY` independent claim loops
  (default 4, at most 64).
- Leases expire (`AR_WORKER_LEASE`, default 15s). The provider timeout must be
  at most half the lease, so a slow call ends long before another worker could
  take over.
- On `SIGTERM` a worker stops claiming. A step already in progress finishes,
  bounded by its lease, and the process exits with status 0.
- Registration under contention: concurrent submissions of one key race on
  `INSERT … ON CONFLICT DO NOTHING`, then read the winner under a row lock. 100
  concurrent submissions produce one operation (fault scenario
  `100_concurrent_submissions`).

## Deployment assumptions (v0.2)

These are recorded in [ADR 0010](adr/0010-deployment-and-concurrency-assumptions.md):
a single PostgreSQL primary, hosts with roughly synchronized clocks (lease
expiry uses the database clock, while evidence freshness compares provider
timestamps with the worker clock), and provider adapters compiled into the
binary and configured by the operator.
