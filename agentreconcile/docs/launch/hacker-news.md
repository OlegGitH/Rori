# Hacker News draft

**Title:** Show HN: AgentReconcile – verify whether an AI agent's API action actually happened

**Text:**

When an agent's API call times out, the action may or may not have happened.
Most agent loops retry, which is how customers end up with two tickets, or two
refunds.

AgentReconcile is a small Go + PostgreSQL service that agents call instead of
calling the provider directly. It records the intended action durably (one
operation per tenant and idempotency key), commits each dispatch attempt
before sending it, and then verifies the outcome independently with the
provider. It retries only for one of four recorded reasons: the provider
deduplicates; the provider proves the earlier attempts were rejected; the
request provably never left the process; or a human approved it. Otherwise it
reports UNKNOWN, and then MANUAL_REVIEW.

It explicitly does not claim exactly-once. A provider with no idempotency and
no lookup simply cannot be reconciled automatically, and the system says so.

Testing: 22 fault-injection scenarios against real Postgres and an HTTP
provider (lost responses, commit-then-500, eventually consistent reads, stale
or contradictory evidence, duplicate provider records, worker races, cancel
during dispatch), plus tests that kill real worker processes at exact
boundaries and check recovery. All of it is laboratory testing against a
synthetic provider. There is also a GitHub Issues connector, so far tested
only against a fake GitHub API.

No LLM is involved, and none is needed. I'd especially like feedback on the
decision rules (docs/state-machine.md) and on which real providers' guarantees
people have been burned by.
