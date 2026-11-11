# Guarantees and limitations

## What AgentReconcile guarantees

These hold as long as PostgreSQL provides its documented transactional
guarantees and the assumptions below are true.

1. **Logical identity.** For each tenant, at most one operation exists per
   `idempotency_key`. Resubmitting the same canonical request returns that
   operation; a different request under the same key is rejected with `409`.
2. **Durable intent before effect.** A dispatch attempt is committed to the
   journal before the provider is contacted.
3. **No unfenced writes.** A worker can only record a step's result while it
   still owns the lease and fence it claimed. Late results from stale workers
   are discarded.
4. **No blind re-execution.** An attempt whose outcome is unknown is never
   repeated unless one of the following holds: the provider declares native
   idempotency; the provider proves that every earlier attempt settled without
   effect; no connection was ever obtained for any earlier attempt; or an
   operator explicitly authorizes a retry, recorded with their reason.
5. **Evidence-backed outcomes.** `COMPLETED`, `CONFIRMED_NOT_APPLIED` and
   `DUPLICATE_DETECTED` are each stored together with the observation that
   justified them, in the same transaction, along with the observation's
   SHA-256 digest and its confidence category (`provider_verified`,
   `multiple_observed`, `transport_not_sent`, `operator_attested`).
6. **Bounded work.** At most 3 dispatch attempts (`max_attempts`), at most 20
   automatic verification checks (`max_checks`, default 6), a deadline of at
   most 24 hours (default 30 minutes), and exponential backoff with jitter
   capped at one minute. Operator approvals are the only way to extend the
   checks.
7. **Tenant isolation.** Every read and write is scoped to the authenticated
   credential's tenant, and resources of other tenants respond `404`.
8. **Append-only audit.** The application only inserts audit events, and a
   trigger rejects `UPDATE` and `DELETE` on `audit_events`. This is an
   application-level control, **not** tamper-proofing: a database
   superuser can disable the trigger.

## What it does not guarantee

- **Exactly-once external effects.** If a provider has neither idempotency nor
  reliable lookup, an ambiguous attempt stays ambiguous. AgentReconcile
  reports that honestly instead of resolving it.
- **Correctness of provider evidence.** Verification is only as trustworthy as
  the provider's read API and the adapter's interpretation of it. Capability
  declarations are claims made by the adapter author.
- **Detection of effects made outside the system.** If something else creates
  a matching entity, verification may count it (it appears as a duplicate).
- **Compensation.** No adapter performs compensating actions. Duplicates are
  detected and escalated, never deleted automatically.
- **Production-grade throughput.** No load testing has been done. Each
  verification lists the provider's entities for the operation, and the
  metric gauges scan the operations table on every scrape.

## Assumptions

- A single PostgreSQL primary. Lease expiry uses the database clock
  (`clock_timestamp()`).
- Evidence freshness compares the provider's `observed_at` with the worker's
  clock (fresh means within the last 30s and at most 5s ahead). Clock skew
  beyond that makes evidence "stale", which delays confirmation but never
  causes a wrong one.
- The provider timeout is at most half the lease, so a provider call ends
  before another worker can claim the operation.
- `net/http` must not replay requests on its own. Adapters set
  `Request.GetBody = nil`, so a lost response is never re-sent silently.
- "Not sent" relies on Go's `httptrace.GotConn` never firing for the request.
  When it fires, the attempt is treated as possibly sent.

## Laboratory evidence versus production evidence

Every test result in this repository comes from synthetic providers: the
ticket lab, a fake GitHub API and a fake Stripe API. They demonstrate that the decision logic and
the persistence protocol behave as designed under injected faults. They are
**not** measurements of production reliability, and the GitHub connector has
**not** been run against the real GitHub API, nor the Stripe connector against
the Stripe sandbox (see [test-report.md](test-report.md)).

## Known limitations of v0.2

- Two operation types, `ticket.create` and `refund.create`, each with a fixed
  payload shape. Adapter-defined payload schemas are on the roadmap.
- The Stripe connector relies on Stripe keeping idempotency keys for at least
  24 hours. It sends nothing for an operation older than 23 hours, and
  deadlines are capped at 24 hours.
- Provider adapters are compiled in; there is no plugin interface.
- The approval workflow is API/CLI only (no inbox UI), and approvals are
  authorized by credential scope, not by individual user identity.
- The synthetic ticket lab stores its records in the same PostgreSQL database,
  in a separate `ticketlab` schema with separate connections and transactions.
  Production deployments carry this inert schema, because migrations are
  shared.
- The worker's metrics are per-process counters and are lost on restart; the
  API's journal gauges are derived from the database and survive restarts.
