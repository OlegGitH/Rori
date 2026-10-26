# 0001 — PostgreSQL is the journal and the work queue

**Status:** accepted

## Context
The system must durably record intent before any external effect, make state
transitions atomic with their evidence and audit records, and coordinate
several workers without dispatching one operation twice.

## Decision
Use PostgreSQL for everything stateful: operations, attempts, observations,
decisions, audit events and work scheduling. Workers claim due rows with
`SELECT … FOR UPDATE SKIP LOCKED` and hold a lease column instead of a
separate lock service. Each step is two short transactions around the provider
call, never one long transaction.

## Alternatives
- **Kafka or a message queue plus a database.** Delivery is at-least-once, so
  we would still need the database for idempotency and evidence, and keeping
  the two consistent becomes the hard problem.
- **Redis locks.** Fast, but not durable in the same transaction as the
  journal. A lock without fencing does not stop a paused process from writing
  after it expires.
- **An embedded store (SQLite/bolt).** Simpler to run, but it cannot be shared
  by several worker processes on different hosts.

## Trade-offs
One dependency that operators already know, constraints and transactions where
correctness needs them, and `SKIP LOCKED` queueing that is well understood up
to moderate throughput. Throughput is bounded by one primary; very high
volumes would need partitioning or a dedicated queue later. The metrics gauges
query the journal, which is fine at MVP scale.
