# 0004 — UNKNOWN is a first-class state

**Status:** accepted

## Context
A timeout, a lost response, a lagging search index and a verification outage
all mean "we do not know". Systems that model only success and failure are
forced to pick one, and both picks are sometimes wrong.

## Decision
`UNKNOWN` is a stored, queryable, non-terminal state with its own metric
(`agentreconcile_unknown_outcomes`). It is rechecked with exponential backoff
within a finite budget (`max_checks`, the deadline), and escalates to
`MANUAL_REVIEW` when the budget runs out. Dispatch can never happen directly
from `UNKNOWN`; only a new verification can lead to a retry.

## Alternatives
- **Treat timeouts as failures and retry.** This creates duplicates.
- **Treat timeouts as success.** This reports work that never happened.
- **Keep uncertainty only in logs.** Then nobody can query, alert on or resolve it.

## Trade-offs
Callers must handle a third outcome. The Go client's `Settled` and the
examples show the pattern: stop polling at `COMPLETED`, `MANUAL_REVIEW` and the
other settled states, and never retry an operation that is under review.
