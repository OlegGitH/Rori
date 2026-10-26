# State machine

Every operation has exactly one state. A transition only happens inside a
PostgreSQL transaction that holds the operation's row lock. The allowed
transitions are defined once, in
[`internal/domain/domain.go`](../internal/domain/domain.go) (`transitions`), and
the store rejects any transition that is not listed there.

```mermaid
stateDiagram-v2
    [*] --> REGISTERED
    REGISTERED --> READY
    READY --> DISPATCHING: worker claims, records dispatch intent
    READY --> VERIFYING: reconcile requested before dispatch
    READY --> CANCELLED: cancel before any attempt
    READY --> MANUAL_REVIEW: deadline or budget exhausted
    DISPATCHING --> VERIFYING: response recorded, or lease expired
    DISPATCHING --> MANUAL_REVIEW: lease expired and check budget exhausted
    VERIFYING --> COMPLETED
    VERIFYING --> CONFIRMED_NOT_APPLIED
    VERIFYING --> DUPLICATE_DETECTED
    VERIFYING --> UNKNOWN
    VERIFYING --> RETRY_SCHEDULED
    VERIFYING --> MANUAL_REVIEW
    VERIFYING --> CANCELLED
    UNKNOWN --> VERIFYING: recheck (backoff)
    UNKNOWN --> MANUAL_REVIEW
    UNKNOWN --> CANCELLED
    RETRY_SCHEDULED --> DISPATCHING
    RETRY_SCHEDULED --> VERIFYING
    RETRY_SCHEDULED --> MANUAL_REVIEW
    RETRY_SCHEDULED --> CANCELLED
    MANUAL_REVIEW --> VERIFYING: approve recheck
    MANUAL_REVIEW --> RETRY_SCHEDULED: approve retry
    MANUAL_REVIEW --> COMPLETED: attest completed
    MANUAL_REVIEW --> CONFIRMED_NOT_APPLIED: attest not applied
    MANUAL_REVIEW --> CANCELLED
    COMPLETED --> [*]
    CONFIRMED_NOT_APPLIED --> [*]
    DUPLICATE_DETECTED --> [*]
    CANCELLED --> [*]
```

## States

| State | Meaning | Terminal |
|---|---|---|
| `REGISTERED` | The logical operation was accepted. It is recorded in the audit trail and committed together with `READY`. | no |
| `READY` | Accepted and due for a first dispatch. No remote request has been made. | no |
| `DISPATCHING` | A worker committed the intent to dispatch, under a lease and fence, before sending anything. A remote effect may or may not exist. | no |
| `VERIFYING` | Waiting for, or performing, an independent outcome check. | no |
| `UNKNOWN` | Evidence was insufficient. The outcome is not known; it will be rechecked within the budget. | no |
| `RETRY_SCHEDULED` | A retry was judged safe and is waiting for its backoff. | no |
| `COMPLETED` | Evidence confirms the intended effect exists: a provider observation, or an operator attestation recorded as such. | yes |
| `CONFIRMED_NOT_APPLIED` | Evidence shows that no effect occurred. | yes |
| `DUPLICATE_DETECTED` | More than one provider entity matches this logical operation. | yes |
| `MANUAL_REVIEW` | No safe automatic resolution exists. Only an operator decision moves it on. | no |
| `CANCELLED` | No further dispatch. Reached directly only if nothing was ever attempted; otherwise the operation is verified first, because a remote effect may already exist. | yes |

`MANUAL_REVIEW` is deliberately not terminal. It waits for a human, and
`client.Settled` / `domain.Settled` treat it as a point where polling can stop.

## Who moves an operation

| Actor | Transitions |
|---|---|
| Registration (`POST /v1/operations`) | → `REGISTERED` → `READY` (one transaction, two audit events) |
| Worker claim (`Store.Claim`) | `READY`/`RETRY_SCHEDULED` → `DISPATCHING`; expired `DISPATCHING`, `VERIFYING` or `UNKNOWN` → `VERIFYING`; any of these → `MANUAL_REVIEW` when the budget or deadline is exhausted |
| Worker after the provider call (`FinishExecution`) | `DISPATCHING` → `VERIFYING`, only if the claim's fence is still current |
| Worker after verification (`FinishVerification`) | `VERIFYING` → the state chosen by `domain.Decide`, fenced, with the evidence and decision stored in the same transaction |
| `POST …/reconcile` | `READY`, `RETRY_SCHEDULED`, `VERIFYING`, `UNKNOWN` → `VERIFYING` (due now). Refused for `DISPATCHING` and `MANUAL_REVIEW`. |
| `POST …/cancel` | no attempts yet → `CANCELLED`; otherwise → `VERIFYING` with dispatch disabled |
| `POST …/approve` | `MANUAL_REVIEW` → `VERIFYING`, `RETRY_SCHEDULED`, `COMPLETED` or `CONFIRMED_NOT_APPLIED`, only when `expected_version` matches |

## Important properties

- **A timeout is not a failure.** A lost response records the attempt as
  `ambiguous` and moves the operation to `VERIFYING`, never to a failed state.
- **No direct re-execution after a crash.** An expired `DISPATCHING` lease marks
  the attempt `abandoned` (transport `ambiguous`) and verifies. It goes to
  `DISPATCHING` again only if the decision rules make a retry safe.
- **Fencing.** Every claim increments `fence`. Finishing a step requires the same
  fence, the same lease owner and an unexpired lease. Cancellation and
  approvals also increment the fence, so a worker that was mid-call when an
  operator acted cannot overwrite the operator's decision.
- **Cancellation is honest.** Cancelling during or after dispatch does not
  pretend the effect is absent. The operation is verified, and it can end
  `COMPLETED` even though cancellation was requested.
- **Every transition writes an audit event** in the same transaction (see
  [api.md](api.md#audit-events)).

## Decision rules

`domain.Decide` is a pure function of the operation, its attempts, the
provider's declared capabilities, the evidence and the current time. The rules
apply in this order:

1. Evidence is **fresh** only if it was observed within the last 30 seconds (and
   not more than 5 seconds in the future). Stale evidence can never confirm
   anything.
2. Fresh and contradictory → `MANUAL_REVIEW`.
3. Fresh, more than one matching entity → `DUPLICATE_DETECTED`.
4. Fresh, exactly one entity: payload fingerprint differs → `MANUAL_REVIEW`;
   matches and the lookup was complete → `COMPLETED`. A match in an
   incomplete lookup is not enough.
5. Every attempt is **provably not sent** (no connection was ever obtained) and
   no entity is visible → retry, or `CONFIRMED_NOT_APPLIED` / `CANCELLED` when
   no further dispatch is allowed.
6. The provider **proves** that every earlier attempt settled without effect
   (it requires the `final_not_applied_proof` capability, a complete and fresh
   lookup, and no entities) → retry within budget, otherwise
   `CONFIRMED_NOT_APPLIED` (or `CANCELLED`).
7. The provider has **native idempotency** (or nothing was ever attempted), the
   fresh lookup is empty, verification itself did not fail, and no attempt was
   rejected for authentication or validation → retry.
8. Verification budget or deadline exhausted → `MANUAL_REVIEW`.
9. Otherwise `UNKNOWN`: recheck later.

Every retry also requires that cancellation was not requested, that the
operation is not in recheck-only mode, that `attempts < max_attempts`, and that
the deadline has not passed.
