# 0009 — Declared provider capabilities drive recovery policy

**Status:** accepted

## Context
Providers differ in exactly the properties recovery depends on: idempotency
keys, lookup by client reference, read-your-writes, and the ability to prove
that a request was rejected. A single global retry policy is either unsafe or
useless.

## Decision
Each adapter returns a `Capabilities` declaration, and the decision rules read
only that declaration. The lab ships three providers that differ only in their
declarations, so the effect of each capability is directly visible in tests:

| | native | plain | opaque | github |
|---|---|---|---|---|
| Lost response | lookup or safe replay | lookup | `MANUAL_REVIEW` | lookup, else `MANUAL_REVIEW` |
| Crash before dispatch | safe retry | `MANUAL_REVIEW` | `MANUAL_REVIEW` | `MANUAL_REVIEW` |
| Pre-commit 503 | safe retry | retry after provider proof | `MANUAL_REVIEW` | `MANUAL_REVIEW` (absence is not proof) |

## Alternatives
- **Probe capabilities at runtime.** You cannot test idempotency safely
  against a production API.
- **Per-operation flags from callers.** The caller is the least informed party,
  and a wrong flag causes duplicates.

## Trade-offs
Declarations are claims made by the adapter author and must be conservative.
Over-declaring is the most dangerous connector bug, so the connector guide
says to default to false.
