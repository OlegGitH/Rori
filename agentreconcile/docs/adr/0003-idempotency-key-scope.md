# 0003 — Idempotency keys are tenant-scoped and bound to a request fingerprint

**Status:** accepted

## Context
Agents retry: on timeouts, after restarts, and when an LLM re-plans. Each retry
must map to the same logical operation, while an unrelated request that
happens to reuse a key must not silently attach to an existing operation.

## Decision
- The identity is `(tenant_id, idempotency_key)`, with a unique constraint.
  The tenant always comes from the credential.
- The normalized request (key, workflow, provider, type, payload, policy,
  deadline, correlation ID) is fingerprinted with SHA-256. A second
  registration with the same key must match the fingerprint, or it gets `409`.
- Keys are chosen by the caller from the workflow step (for example
  `run-42-step-3`), not derived from payload text. There is no content-based
  deduplication.

## Alternatives
- **Global keys.** Tenants could collide or probe each other's keys.
- **Content hashing as identity.** Two legitimate identical tickets on
  different days would merge, and an LLM rewording a request would split one
  logical action into two.
- **Last-write-wins on conflict.** This silently changes what an operation
  means after it may have been dispatched.

## Trade-offs
Callers must produce stable keys, which is a small integration cost that the
examples show. Changing any field, including the deadline, under the same key
is a conflict; callers who want a different request need a new key.
