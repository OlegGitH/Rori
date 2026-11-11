# Operations

## Processes

| Command | Role | Scaling |
|---|---|---|
| `agentreconcile migrate up` | Apply forward-only migrations (run once per release) | one-shot |
| `agentreconcile serve` | HTTP API | stateless; run several behind a load balancer |
| `agentreconcile worker` | Executes and verifies operations | run several; coordination happens in PostgreSQL |
| `agentreconcile mock-ticket` | Synthetic provider (lab and demo only) | one |

`/readyz` returns `503` until the database is reachable and the schema matches
the binary's embedded migration version.

## Configuration

| Variable | Used by | Default | Notes |
|---|---|---|---|
| `AR_DATABASE_URL` | all server commands | — | PostgreSQL connection URL |
| `AR_LISTEN` | serve | `127.0.0.1:8091` | |
| `AR_CREDENTIALS_JSON` | serve; worker when metrics are enabled | — | scoped credential hashes, see [api.md](api.md) |
| `AR_TICKET_URL`, `AR_TICKET_TOKEN` | serve, worker | — | enables the lab providers `native`, `plain`, `opaque` |
| `AR_GITHUB_REPO`, `AR_GITHUB_TOKEN`, `AR_GITHUB_API` | serve, worker | API `https://api.github.com` | enables `github` |
| `AR_STRIPE_KEY`, `AR_STRIPE_API` | serve, worker | API `https://api.stripe.com` | enables `stripe`; use a restricted key with refund read and write only |
| `AR_PROVIDER_TIMEOUT` | worker | `3s` | 100ms–2m; at most half the lease |
| `AR_WORKER_LEASE` | worker | `15s` | 1s–10m |
| `AR_WORKER_BACKOFF` | worker | `1s` | base for exponential backoff with jitter (capped at 1m) |
| `AR_WORKER_POLL` | worker | `200ms` | idle poll interval |
| `AR_WORKER_CONCURRENCY` | worker | `4` | 1–64 claim loops per process |
| `AR_WORKER_TENANT` | worker | all tenants | restrict a worker to one tenant |
| `AR_METRICS_LISTEN` | worker | disabled | e.g. `127.0.0.1:9091`; `/metrics` needs a metrics-scoped token |
| `AR_MOCK_LISTEN` | mock-ticket | `127.0.0.1:8092` | |
| `AR_ALLOW_FAULTS` | worker | unset | must be `true` to use `--crash-at` |
| `AR_LOG_LEVEL` | all | `info` | `debug`, `info`, `warn`, `error` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | serve, worker | unset | exports traces over OTLP/HTTP when set |
| `AR_API_URL`, `AR_API_TOKEN`, `AR_OPERATOR_TOKEN` | CLI | `http://127.0.0.1:8091` | the operator token is used for `operations approve` |
| `AR_TEST_DATABASE_URL` | tests, `test-failures` | — | the database name must be `agentreconcile_test` |

Invalid values stop the process at startup with a readable message.

## Metrics

The API's `/metrics` exposes gauges derived from the journal, so they survive
restarts and are not double-counted across workers:

| Metric | Type | Labels |
|---|---|---|
| `agentreconcile_operations_total` | counter | — |
| `agentreconcile_unknown_outcomes` | gauge | — |
| `agentreconcile_manual_review_pending` | gauge | — |
| `agentreconcile_duplicates_detected_total` | counter | — |
| `agentreconcile_reconciliation_decisions_total` | counter | `action` (`confirm_completed`, `recheck_later`, `retry_safely`, `manual_review`, …) |

The worker's metrics listener exposes per-process instruments:

| Metric | Type | Labels |
|---|---|---|
| `agentreconcile_provider_requests_total` | counter | `phase` (`execute`/`verify`), `provider`, `outcome` (`ok`, `ambiguous`, `not_sent`, `transient`, `rate_limit`, `authentication`, `invalid_request`, verification categories) |
| `agentreconcile_reconciliation_duration_seconds` | histogram | — |

`recheck_later` and `manual_review` decisions are the cases where an automatic
retry was withheld. `retry_safely` decisions are the retries that were made.

Suggested alerts: `agentreconcile_manual_review_pending > 0` for longer than
your review SLA; a rising rate of `outcome="ambiguous"`; and `/readyz`
failing.

## Traces and logs

Each API request and each worker phase (`execute`, `verify`) is a span. The
W3C trace context from the registering request is stored with the operation
and continued by the worker, so one trace links registration and execution.
The ticket-lab adapter propagates `traceparent` to the provider; the GitHub
connector does not send trace headers to GitHub.

Logs are JSON on stderr. API access logs carry method, route pattern, status,
duration and trace ID. Worker logs carry operation ID, correlation ID,
attempt, transport, HTTP status, failure category and decision.

## Manual review workflow

```sh
agentreconcile operations list --state=MANUAL_REVIEW
agentreconcile operations inspect <id>        # attempts, evidence, decisions, audit trail
```

Investigate at the provider, then record exactly one decision against the
version you inspected:

```sh
export AR_OPERATOR_TOKEN=...                    # needs the approve scope
agentreconcile operations approve <id> --version=<v> --action=attest_completed --entity=<provider id> --reason="seen in console"
agentreconcile operations approve <id> --version=<v> --action=attest_not_applied --reason="provider audit log shows rejection"
agentreconcile operations approve <id> --version=<v> --action=retry --reason="confirmed absent with provider support"
agentreconcile operations approve <id> --version=<v> --action=recheck   # one more read-only check
```

If someone else acted first, the command fails with `409`. Inspect again and
decide on the new state.

## Backups and restarts

All state is in PostgreSQL. Restarting the API or the workers at any time is
safe: in-flight dispatches are recovered by verification after their lease
expires (see [failure-semantics.md](failure-semantics.md)). Restoring a
backup that is older than the provider's state can make completed operations
appear in-flight again; they are then verified, not re-sent blindly.
