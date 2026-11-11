# How AgentReconcile compares

AgentReconcile answers one question: **did the action my agent took actually
happen?** Most tools near it answer a different question. This page says what
each one covers, what it leaves open, and when you do not need AgentReconcile.

## The gap

An agent calls an API and the response is lost. Three things can be true: the
action happened, it did not happen, or nobody can tell yet. Closing that gap
needs four pieces:

1. a durable identity for the intended action, so that repeats are recognised;
2. a record of each attempt, committed before the request is sent;
3. an independent check of what exists at the provider;
4. a rule for when a retry is safe, and an honest `UNKNOWN` when it is not.

## Compared with other approaches

| Approach | What it gives you | What it leaves open |
|---|---|---|
| Retry on timeout (the default in HTTP clients and agent tool loops) | Progress when the first request never arrived | A duplicate whenever the first request did arrive |
| Provider idempotency keys (Stripe and others) | Safe retries for that provider, while the key is retained | Providers without keys; proof that the effect exists; key expiry; an audit trail of what was decided and why |
| Durable execution engines (Temporal, Restate, Inngest, DBOS, AWS Step Functions) | Workflow code that survives crashes and resumes | Activities and steps still run at least once. Whether repeating an external call is safe remains your code's problem |
| Agent frameworks (LangGraph, CrewAI, AutoGen and similar) | Planning, tool calling, state and checkpoints | A tool call that times out is retried or reported as failed; the outcome at the provider is not checked |
| Outbox pattern and reconciliation jobs written in-house | Exactly what AgentReconcile does, shaped for one system | You build and test the crash windows, fencing, evidence rules and review flow yourself, for each integration |
| Agent observability and tracing tools | A record of what the agent asked for | They record the request, not whether the effect exists at the provider |

AgentReconcile complements these tools. It is called over HTTP from any
runtime, including a Temporal activity or a LangGraph node (see
[ADR 0008](adr/0008-not-a-temporal-replacement.md)). Where a provider has
idempotency keys, AgentReconcile uses them: the Stripe connector retries under
the same key, and the GitHub connector, which has none, never retries after
ambiguity (see [connectors](connectors.md)).

## When you do not need it

- Your agent only reads data, or its actions are harmless to repeat.
- Every provider you call deduplicates by key, the keys outlive your retries,
  and you do not need an audit trail or a review queue.
- You already run a reconciliation job for the system in question and trust it.

## When it earns its place

- A duplicate costs money or trust: refunds, payouts, orders, tickets, emails
  to customers.
- You call providers with different guarantees and want one recovery policy
  that follows from what each provider declares.
- Someone must be able to see why an action was retried, confirmed or sent to
  a human, with the evidence that decision used.

## What AgentReconcile does not do

It does not provide exactly-once execution, schedule workflows, run your code
or compensate for effects that already happened. The full list is in
[guarantees and limitations](guarantees-and-limitations.md).
