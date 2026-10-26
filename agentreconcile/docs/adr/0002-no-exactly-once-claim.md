# 0002 — Exactly-once external execution is not claimed

**Status:** accepted

## Context
The journal and an external provider do not share a transaction. Between
"request sent" and "response recorded", any crash or network fault leaves two
indistinguishable worlds: the effect happened, or it did not.

## Decision
The product promises only what it can prove: one logical operation per key, a
durable record of every attempt, no retry without a documented safety reason,
and outcomes labelled by the evidence behind them. When evidence is missing,
the answer is `UNKNOWN` and then `MANUAL_REVIEW`, never a guess.

## Alternatives
- **Claim exactly-once and retry with backoff.** This is what most retry
  wrappers effectively do. It is wrong whenever the provider lacks idempotency.
- **Two-phase commit with providers.** Almost no SaaS API supports it.
- **Always compensate after ambiguity.** Compensation can itself fail or be
  ambiguous, and it is often a high-impact action (refunds, deletions).

## Trade-offs
For providers without idempotency or lookup, some operations need a human. We
accept that cost: an honest "we don't know" is cheaper than a duplicate
payment.
