# Connectors

A connector (provider adapter) implements
[`provider.Adapter`](../internal/provider/provider.go):

```go
type Adapter interface {
	Capabilities() domain.Capabilities
	Execute(ctx context.Context, op domain.Operation, attemptID string) domain.Execution
	Verify(ctx context.Context, op domain.Operation, attempts []domain.Attempt) domain.Evidence
}
```

- **Execute** sends the business operation exactly once per call and reports
  what the transport observed: `response` (with HTTP status and a failure
  category), `ambiguous` (the request may have been delivered), or `not_sent`
  (no connection was ever obtained). It must never retry internally. Adapters
  disable `net/http` replays by setting `Request.GetBody = nil`.
- **Verify** looks the effect up independently and returns structured evidence:
  the matching entities with payload fingerprints, whether the lookup was
  complete, whether the provider proves that all the given attempts settled
  without effect, an observation timestamp, and a category when verification
  itself failed.
- **Capabilities** declares what the provider guarantees. The decision rules
  trust only declared capabilities.

| Capability (JSON) | Meaning | Used for |
|---|---|---|
| `native_idempotency` | The provider deduplicates repeated requests for the same operation | retrying after ambiguity |
| `lookup_by_reference` | Effects can be found by the operation's reference | confirming outcomes |
| `final_not_applied_proof` | The provider can prove that specific attempts did not and will not apply | `CONFIRMED_NOT_APPLIED` and proof-based retries |
| `eventual_consistency` | Reads may lag writes | documentation; absence is never proof unless the provider proves it |
| `compensation` | The provider supports compensating actions | not used; nothing is compensated automatically |

Rules every connector must follow:

1. Destinations come from operator configuration (`AR_*` variables), never
   from API requests. Plain HTTP is allowed only for loopback lab hosts.
2. Credentials are sent only in headers and are never written to evidence,
   errors or logs.
3. Evidence must not include business payloads, only identifiers and
   fingerprints.
4. A lookup that could not read everything (paging cap, lagging index,
   partial failure) must report `complete: false`.

## Synthetic ticket lab

`agentreconcile mock-ticket` runs an independent HTTP provider. It commits its
records in its own transactions (schema `ticketlab`) and authenticates with a
bearer token (`AR_TICKET_TOKEN`). It serves three providers that differ only
in their guarantees:

| Mode | Native idempotency | Lookup | Proof of non-application |
|---|---|---|---|
| `native` | yes, by operation reference | yes | yes |
| `plain` | no | yes | yes, from the provider's request ledger |
| `opaque` | no | no (`403`) | no |

The provider's request ledger records each `attempt_id` that was rejected
before commit. The proof of non-application is given only if every attempt
the journal knows about is in that ledger as rejected, and no writes are
pending visibility.

Provider endpoints, for each `{mode}`:

| Endpoint | Purpose |
|---|---|
| `POST /{mode}/tickets` | Create a ticket (`external_reference`, `attempt_id`, `correlation_id`, `payload`) |
| `GET /{mode}/tickets?external_reference=UUID` | Search visible tickets by reference |
| `GET /{mode}/tickets/{id}` | Retrieve one ticket |
| `GET /{mode}/verify?reference=…&attempts=…` | The evidence endpoint used by the adapter |

Lab-only endpoints, which real providers do not have:

| Endpoint | Purpose |
|---|---|
| `POST /__faults` | Arm a fault for a `(provider, correlation_id)` pair, `remaining` times |
| `POST /__visible` | Make delayed writes visible now |
| `GET /__entities?external_reference=UUID` | Ground truth: committed and visible ticket counts, used by tests and the demo to count real effects |

Fault modes: `lost_response` (commit, then close the connection without a
response), `commit_error` (commit, then `500`), `reject_before_commit` and
`unavailable` (`503`, recorded as not applied), `rate_limit` (`429` with
`Retry-After: 1`, recorded as not applied), `delay_visibility` (commit, visible
after `delay_ms`), `duplicates` (two commits; not allowed for `native`),
`verify_stale` (evidence timestamped one hour ago), `verify_contradictory`,
and `verify_unavailable` (`503` from verify). See
[examples/mock-ticket-service](../examples/mock-ticket-service/README.md).

## GitHub Issues connector

`provider: "github"` creates a GitHub issue for `ticket.create`. It is enabled
with `AR_GITHUB_REPO=owner/name` and `AR_GITHUB_TOKEN` (a fine-grained token
with *Issues: read and write* on that repository only). `AR_GITHUB_API`
defaults to `https://api.github.com`.

Declared capabilities: `lookup_by_reference` and `eventual_consistency` only.

- GitHub has no idempotency key for issue creation, so ambiguity is never
  resolved by retrying.
- GitHub does not document read-your-writes for issue listings, so absence is
  never treated as proof. An ambiguous create that stays unseen ends in
  `MANUAL_REVIEW`.
- Correlation: the issue body ends with a hidden HTML comment
  `<!-- agentreconcile:operation=<id> customer=<escaped reference> -->`, and the
  issue gets the label `agentreconcile`.
- Verification lists issues with that label in all states, updated since five
  minutes before registration, 100 per page and at most 10 pages. It matches
  the marker and fingerprints title, body and customer. If the listing is
  truncated, the lookup is incomplete. If a human edits the issue, the
  fingerprint no longer matches and the operation goes to `MANUAL_REVIEW`.
- Failure classification: `429`, and `403` with rate-limit headers, are
  `rate_limit`; other `401/403/404` are `authentication`; `400/410/422` are
  `invalid_request`; `5xx` is `transient`.

**Test status:** the connector is tested against a fake GitHub API covering
success, a lost create response with a lagging listing, pagination and
truncation, an edited issue, failure classification, and an unsent request.
`TestGitHubLive` creates one real issue in a sandbox repository you name
(`AR_GITHUB_LIVE_REPO`, `AR_GITHUB_LIVE_TOKEN`). It is skipped by default and
**has not been run** for this release, because no sandbox credentials were
available.

## Stripe refunds connector

`provider: "stripe"` creates a Stripe refund for `refund.create`. It is enabled
with `AR_STRIPE_KEY` (a secret or, preferably, a restricted key that can only
read and write refunds). `AR_STRIPE_API` defaults to `https://api.stripe.com`.
It accepts no other operation type, and the other providers do not accept
`refund.create`.

Declared capabilities: `native_idempotency`, `lookup_by_reference` and
`eventual_consistency`.

- Every create carries `Idempotency-Key: agentreconcile-<operation id>`. Stripe
  returns the stored result for a repeated key, so an ambiguous create is
  retried under the same key instead of going to manual review. This is the
  opposite recovery path from GitHub (ADR 0009).
- Stripe may prune idempotency keys after 24 hours. The connector sends nothing
  for an operation older than 23 hours and records the attempt as `not_sent`
  with category `idempotency_window_expired`.
- Correlation: the refund's metadata holds `agentreconcile_operation=<id>`.
- Verification lists the refunds of the payment intent, 100 per page and at
  most 10 pages, and matches that metadata. It fingerprints the payment intent,
  amount and reason. A truncated listing is incomplete. Absence is never
  treated as proof, because the listing is not documented as read-your-writes.
- A matching refund whose status is `failed` or `canceled` is reported as
  contradictory evidence and ends in `MANUAL_REVIEW`. It is neither confirmed
  nor repeated automatically.
- Failure classification: `429` is `rate_limit`; `401/403` are
  `authentication`; `400/402/404` are `invalid_request`; `409` (a request with
  the same key is still in flight) and `5xx` are `transient`.

**Test status:** the connector is tested against a fake Stripe API covering
success among unrelated refunds, a lost create response with a lagging listing
followed by a deduplicated retry, pagination and truncation, an amount
mismatch, a failed refund, failure classification, the idempotency window and
an unsent request. `TestStripeLive` refunds one unit of a test-mode payment
intent you name (`AR_STRIPE_LIVE_KEY`, `AR_STRIPE_LIVE_PAYMENT_INTENT`) and
refuses live-mode keys. It is skipped by default and **has not been run** for
this release, because no sandbox credentials were available.

## Writing a new connector

1. Implement `Adapter`. Use `provider.WatchConnection` around the request so
   that refused connections are reported as `not_sent`.
2. Choose a stable correlation the provider stores: a client reference, an
   idempotency key, or a marker.
3. Declare capabilities conservatively. If in doubt, leave
   `final_not_applied_proof` and `native_idempotency` false; the cost is more
   manual reviews, never a duplicate.
4. Add contract tests against a fake that can lose responses and lag reads,
   mirroring `internal/provider/github_test.go`.
5. If it handles an operation type other than `ticket.create`, implement
   `provider.Typed` so the API rejects types it does not accept.
6. Register it in `registry()` in `cmd/agentreconcile/main.go` behind explicit
   configuration.
