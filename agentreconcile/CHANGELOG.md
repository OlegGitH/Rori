# Changelog

## Unreleased

### Added
- A Stripe refunds connector (`provider: "stripe"`, operation type
  `refund.create`) that retries ambiguous creates under the same Stripe
  idempotency key and verifies refunds by metadata. Tested against a fake
  Stripe API only.
- Operation type routing: each provider accepts only its declared operation
  types, and a payload field that belongs to another type is rejected.
- An Apache 2.0 `LICENSE`, a security policy and a comparison with workflow
  engines, idempotency keys and agent frameworks.

## 0.2.0 — 2026-10-25

### Added
- Version-bound operator approvals for `MANUAL_REVIEW`: `recheck`, `retry`
  (with a fresh, bounded verification budget), `attest_completed` and
  `attest_not_applied`, stored as `operator_attested` evidence and audited
  (`manual_approval_received`, `retry_authorized`, `operation_reconciled`).
- Audit events `duplicate_detected`, `retry_authorized` and
  `operation_reconciled`.
- A `not_sent` attempt transport, recorded when no connection was ever
  obtained (`httptrace.GotConn`). Retrying such an attempt is safe for any
  provider; its confidence category is `transport_not_sent`.
- A GitHub Issues connector (lookup only; absence is never proof), tested
  against a fake GitHub API.
- Lab endpoints: search tickets by external reference, and ground-truth
  effect counts.
- A typed Go SDK (`pkg/client`) with `Wait`, typed errors and a contract test
  against the server JSON. Go and Python (standard library) example agents.
- CLI: `operations list --state`, `inspect` (full evidence bundle), `cancel`,
  `approve`; `probe`; `demo --scenario`; `test-failures --scenario`.
- Worker: bounded concurrency, graceful drain on `SIGTERM`, resilience to
  fenced and transient errors, environment configuration, tenant filter, and
  a credential-protected metrics listener. `--crash-at` now exits the process.
- The metric `agentreconcile_reconciliation_decisions_total{action}`, and an
  `outcome` label on provider requests.
- Real process crash and restart tests, two new fault scenarios (22 in total),
  and race-detector runs in a Linux container.
- Dockerfile, Compose stack, `make env`, `scripts/demo.sh` (all 10
  demonstration steps), Makefile, CI workflow, documentation, ADRs and launch
  drafts.
- Migration `00004`: tenant listing indexes. Readiness now derives the
  expected schema version from the embedded migrations.

### Changed
- `reconcile` and `cancel` take an empty JSON body. `approve` takes the full
  approval object.
- Journal gauges are exported only by the API, so worker scrapes do not
  double-count them.
- Dependencies upgraded to fix vulnerabilities reported by govulncheck:
  `golang.org/x/net` 0.60.0, `golang.org/x/text` 0.42.0,
  `google.golang.org/grpc` 1.83.2, OpenTelemetry 1.45.0.

### Fixed
- The worker no longer exits on expected fencing conflicts or transient
  database errors.
- `"pull_request": null` in GitHub listings no longer hides every issue.

## 0.1.0 — 2026-10-24
- First vertical slice: journal, fenced claims, ticket lab, worker, scoped API,
  and a 20-scenario PostgreSQL fault matrix.
