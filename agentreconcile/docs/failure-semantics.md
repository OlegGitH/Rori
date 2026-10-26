# Failure semantics

Each row below is an executable scenario in
[`internal/lab/harness.go`](../internal/lab/harness.go). It runs against real
PostgreSQL and a real HTTP provider (the synthetic ticket lab), with faults
injected at explicit boundaries: provider-side fault rules, worker hooks at
named stages, and lease expiry. It does not rely on random sleeps. Every
scenario asserts the final state, the provider's **actual** number of
committed tickets, the number of dispatch attempts, and that evidence was
stored.

Run it with `go test ./tests/integration -run TestPostgreSQLFaultMatrix` or
`agentreconcile test-failures`. Results below are from the run recorded in
[test-report.md](test-report.md).

"Effects" is the provider's own count of committed tickets for the operation,
including writes not yet visible to reads.

| # | Spec scenario | Lab scenario | Provider | Final state | Effects | Dispatches | Why |
|---|---|---|---|---|---|---|---|
| 1 | Normal success | `normal_success` | plain | `COMPLETED` | 1 | 1 | Response received; independent lookup finds a matching ticket |
| 2 | Fails before reaching the provider | `before_reaching_provider` | plain | `COMPLETED` | 1 | 2 | Connection refused, so no connection was ever obtained and the attempt is recorded `not_sent`. A retry is safe whatever the provider's capabilities. |
| 3 | Commit, response lost | `commit_lost_response` | plain | `COMPLETED` | 1 | 1 | Attempt `ambiguous`; lookup finds the ticket; no second dispatch |
| 4 | Commit, then unexpected error | `commit_then_error` | plain | `COMPLETED` | 1 | 1 | A `500` after commit is not treated as failure; lookup finds the ticket |
| 5 | Worker crash before dispatch | `crash_before_dispatch` | plain | `MANUAL_REVIEW` | 0 | 1 | Dispatch intent is durable, but the provider has no record of the attempt and cannot prove a negative for it. No blind replay, so it escalates. |
| 5b | Same, with native idempotency | `native_crash_before_dispatch` | native | `COMPLETED` | 1 | 2 | Provider idempotency makes the retry safe |
| 6 | Crash after commit, before persistence | `crash_after_commit` | plain | `COMPLETED` | 1 | 1 | Expired lease → attempt `abandoned` → verify → found |
| 7 | Duplicate inbound requests (Test A) | `100_concurrent_submissions` | native | `COMPLETED` | 1 | 1 | 100 concurrent submissions → 1 operation; all 100 callers read the same final state |
| 8 | Two workers race | `two_workers_race` | plain | `COMPLETED` | 1 | 1 | The second worker finds no claimable row while the first holds the lease |
| 9 | Provider temporarily unavailable | `temporary_unavailable` | plain | `COMPLETED` | 1 | 2 | A pre-commit `503` is recorded by the provider's request ledger, which proves non-application, so the retry is safe |
| 10 | Eventually consistent reads | `eventual_visibility` | plain | `COMPLETED` | 1 | 1 | While the write is invisible, the lookup reports itself incomplete → `UNKNOWN`, no retry; confirmed once visible |
| 11a | Stale evidence | `stale_evidence` | plain | `COMPLETED` | 1 | 1 | Evidence an hour old cannot confirm (`UNKNOWN`); fresh evidence later confirms |
| 11b | Contradictory evidence | `contradictory_evidence` | plain | `MANUAL_REVIEW` | 1 | 1 | Contradiction always escalates |
| 12 | Same key, different payload | `payload_conflict` | plain | `COMPLETED` | 1 | 1 | The second request is rejected with `409`; the first proceeds unchanged |
| 13 | Provider already has duplicates | `preexisting_duplicates` | plain | `DUPLICATE_DETECTED` | 2 | 0 | Reconcile before dispatch finds two matching tickets; nothing is dispatched |
| 14 | Cancel after dispatch began | `cancel_after_dispatch` | plain | `COMPLETED` | 1 | 1 | Cancel fences the in-flight result, then verification finds the effect, so the outcome is reported truthfully |
| 15 | Reconciliation interrupted, resumes | `interrupted_reconciliation` | plain | `COMPLETED` | 1 | 1 | Crash after verify, before the decision is persisted; verification repeats from fresh evidence |
| 16 | Rate limiting / transient 5xx | `rate_limit` | native | `COMPLETED` | 1 | 2 | `429` with `Retry-After` delays the retry; idempotency protects it |
| C | No idempotency, no lookup (Test C) | `opaque_unknown` | opaque | `MANUAL_REVIEW` | 1 | 1 | `UNKNOWN` for the whole budget, never retried, then escalated |
| — | Stale worker after losing its lease | `stale_worker_fenced` | plain | `MANUAL_REVIEW` | 0 | 1 | The old owner's write is rejected by the fence; the new owner cannot prove a negative for the unsent attempt |
| D | Restart preserves history (Test D) | `restart_history` | plain | `COMPLETED` | 1 | 1 | A reopened connection pool reads the same committed journal |
| — | Operator resolution of an opaque operation | `opaque_operator_resolution` | opaque | `COMPLETED` | 1 | 2 | Escalated after a rejection; an approval without a reason is refused; an approved retry dispatches once and returns to review; the operator's attestation is stored as `operator_attested` evidence |

## Process-level crash tests (Test D)

[`tests/integration/restart_test.go`](../tests/integration/restart_test.go)
builds the real binary, runs `agentreconcile worker --crash-at=STAGE`, which
exits the process with status 86 at that boundary without any cleanup, then
starts a fresh worker process and waits for the outcome:

| Case | Crash at | Final state | Effects | Dispatches |
|---|---|---|---|---|
| `plain_after_commit` | `after_execute` | `COMPLETED` | 1 | 1 |
| `plain_before_dispatch` | `before_execute` | `MANUAL_REVIEW` | 0 | 1 |
| `native_before_dispatch` | `before_execute` | `COMPLETED` | 1 | 2 |
| `plain_after_verify` | `after_verify` | `COMPLETED` | 1 | 1 |

It also checks that the interrupted attempt is preserved as `abandoned` /
`ambiguous`, and that the recovering worker shuts down gracefully on `SIGTERM`.
A second test kills and restarts the real API process and compares the
operation version and the audit-event count across restarts.

## Reading the outcomes

- **`MANUAL_REVIEW` with 0 effects is the correct answer** for a provider that
  cannot prove a negative. The system cannot distinguish "crashed just before
  sending" from "crashed just after the provider committed", so it refuses to
  guess.
- Retries happen in exactly four situations: native idempotency, provider
  proof of non-application, a provably unsent request, or an explicit operator
  approval. Each is recorded as a decision with its reason.
- The opaque provider *did* create a ticket in the lost-response case (effects
  = 1). AgentReconcile did not see it, so it did not claim success, and it did
  not create a second one.
