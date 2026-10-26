# 0006 — Replay safety and retry safety are different properties

**Status:** accepted

## Context
"Retry" is used loosely for two very different things.

- **Replay**: re-sending a request whose fate is unknown. It is safe only if the
  provider deduplicates it (native idempotency).
- **Retry**: sending a new attempt after establishing that the previous ones did
  not take effect. It is safe if that fact is established, whatever the
  provider's idempotency.

## Decision
The decision rules distinguish four justifications, each recorded in the
decision's reason:

1. **Native idempotency** makes a replay safe.
2. **Provider proof** that every earlier attempt settled without effect makes a
   retry safe.
3. **No connection ever made** for every earlier attempt (`not_sent`, observed
   with `httptrace.GotConn`) makes a retry safe. This is our own evidence, so
   its confidence category is `transport_not_sent`, not `provider_verified`.
4. **Operator approval** makes a retry authorized. The responsibility is
   recorded, and verification still runs afterwards, so a mistaken approval
   surfaces as `DUPLICATE_DETECTED`.

The HTTP client must also never replay on its own: adapters set
`Request.GetBody = nil`, which disables `net/http`'s transparent retry of
requests on broken keep-alive connections.

## Alternatives
- **Retry everything that returned 5xx.** A `500` after commit (fault scenario
  `commit_then_error`) would duplicate the effect.
- **Treat "connection reset" as not sent.** Bytes may already have reached the
  provider. Only a request that never obtained a connection qualifies.

## Trade-offs
Some genuinely safe retries are withheld, for example a request that failed
while being written. We prefer a manual review to a duplicate.
