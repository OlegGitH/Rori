# Your agent said it created the ticket. Did it?

An AI agent calls a ticket API: *create a ticket for customer 104 about a
failed payment.* The API creates ticket #7582. On the way back, the response
is lost: a load balancer resets the connection, or the process is redeployed.
The agent sees a timeout.

What now? If it retries, customer 104 may get two tickets. If it reports
failure, it is wrong. If it reports success, it is guessing. Most agent
frameworks quietly do the first, because "retry on timeout" is the default in
nearly every HTTP client and tool-calling loop.

This is not a new problem. Payment systems have handled it for decades, with
idempotency keys, reconciliation jobs and humans looking at the edge cases.
What is new is how many actions agents now take against APIs that were never
designed for an unreliable, retry-happy caller.

## What we built

AgentReconcile is a small Go service that sits between an agent and the
systems it acts on. It does four things.

1. **Gives each intended action a durable identity.** The agent registers
   `(tenant, idempotency_key, request)` before anything happens. Submitting it
   100 times concurrently still produces one operation; reusing the key with a
   different request is rejected.
2. **Records intent before effect.** A worker commits "I am about to dispatch
   attempt 1" to PostgreSQL before it sends the request, under a lease and a
   fencing token, so a paused or crashed worker cannot write stale results.
3. **Checks the outcome independently.** After every attempt, including ones
   that timed out, the worker asks the provider what actually exists and
   compares it with the intended payload.
4. **Retries only when it can explain why it is safe.** There are exactly four
   reasons: the provider deduplicates (native idempotency); the provider proves
   that the earlier attempts were rejected; the request provably never left the
   process (no connection was ever obtained); or a human authorized it. If none
   applies, the answer is `UNKNOWN`, and after a bounded number of checks,
   `MANUAL_REVIEW`.

We do not claim exactly-once execution. Without the provider's cooperation it
is impossible, and pretending otherwise is how duplicates happen.

## The interesting part: capabilities decide recovery

The same failure gets different, correct answers depending on what the
provider can guarantee. We built a synthetic ticket service with three modes
that differ only in their guarantees, and we inject faults at exact
boundaries:

| Failure | idempotent provider | lookup-only provider | no idempotency, no lookup |
|---|---|---|---|
| Ticket committed, response lost | confirmed by lookup | confirmed by lookup | `MANUAL_REVIEW`, never retried |
| Worker killed after sending, before recording | confirmed by lookup | confirmed by lookup | `MANUAL_REVIEW` |
| Worker killed after recording intent, before sending | safe retry | `MANUAL_REVIEW` | `MANUAL_REVIEW` |
| Connection refused | safe retry | safe retry | safe retry |

The third row is the subtle one. From the journal, "crashed just before
sending" and "crashed just after the provider committed" look identical. A
provider without idempotency cannot tell us which happened, so the system
refuses to guess, even though, in that test, guessing "retry" would have
been right. Being right by luck is not a recovery policy.

## How we test it

There are 22 fault scenarios, run against real PostgreSQL and a real HTTP
provider. Each one asserts the final state and the provider's actual
side-effect count, read from the provider's own records, not from our journal.
Separately, we build the real binary, kill worker processes at precise
boundaries with `os.Exit`, start fresh ones, and check what they recover.
Everything also runs under Go's race detector.

These are laboratory results against a synthetic provider. They show that the
protocol does what it is designed to do. They do not measure production
reliability, and we have not load-tested it yet.

## What it is not

It is not an agent framework, a workflow engine or an API gateway. If you use
Temporal, AgentReconcile is what your activity calls when the activity's side
effect must not repeat. It needs no LLM. AI may one day help explain an
investigation, but it will never decide whether something happened.

## Try it

```sh
git clone … && cd agentreconcile
make env && make demo
```

The demo creates a ticket whose response is lost, shows the ambiguity being
recorded and resolved, restarts everything mid-flight, and then shows a
provider with no lookup being escalated instead of retried. We would love to
hear which providers you would want connectors for, and which failure modes
we missed.
