# Test report — v0.2.0, 2026-10-25

Everything below was executed in this environment. Nothing was run in CI yet:
the workflow in `.github/workflows/ci.yml` is written but has not run on
GitHub.

> **Changes after this report (unreleased):** the Stripe refunds connector, the
> `refund.create` operation type and operation type routing were verified on
> 2026-11-10 with `gofmt`, `go vet` and the unit suite only (CGO off, no
> database). The database-backed suites below, the race detector and the
> Compose demonstration have **not** been re-run with these changes.

## Environment

- Host: macOS (darwin/amd64), Go 1.27.3, Docker Desktop with Compose v5.0.0.
- PostgreSQL 16.10 (alpine) in a dedicated container, database
  `agentreconcile_test` for tests.
- Race-detector runs: `golang:1.27.3-bookworm` (linux/amd64) sharing the test
  database container's network namespace. Local cgo linking fails on this
  macOS SDK with Go 1.27 (`_SecTrustCopyCertificateChain` undefined), so
  `-race` cannot run natively here.
- All providers are synthetic: the ticket lab, plus a fake GitHub API for the
  GitHub connector.

## Results

| Check | Command | Result |
|---|---|---|
| Formatting | `gofmt -l .` | clean |
| Static checks | `go vet ./...` | clean |
| Full suite, local (CGO off) | `go test -count=1 ./...` with `AR_TEST_DATABASE_URL` | **91 tests and subtests passed, 0 failed, 1 skipped** (`TestGitHubLive`, needs sandbox credentials) |
| Full suite, race detector | `go test -race -count=1 ./...` (Linux container) | **all packages ok, 0 data races** |
| Fault matrix | `TestPostgreSQLFaultMatrix` | **22/22 scenarios passed** (see [failure-semantics.md](failure-semantics.md)) |
| Process crash recovery | `TestWorkerProcessCrashRecovery` (4 boundaries), `TestAPIProcessRestartPreservesHistory` | passed |
| Vulnerability scan | `govulncheck@v1.9.0 -show verbose ./...` | **No vulnerabilities found**, after upgrading `x/net` 0.60.0, `x/text` 0.42.0, `grpc` 1.83.2 and OpenTelemetry 1.45.0 (the first scan reported 10 reachable vulnerabilities in the earlier versions) |
| Compose demonstration | `scripts/demo.sh` from a clean volume | **all 10 steps passed** |
| Go example agent | `go run ./examples/go-agent -case {success,lost_response,unknown}` | expected outcome for all three |
| Python example agent | `python3 examples/python-agent/agent.py --case …` (Python 3.7) | expected outcome for all three; re-running with the same `--run` returned the same operation |
| Quick-start manual steps | the commands in [quickstart.md](quickstart.md) | as documented: `ambiguous` attempt, `confirm_completed`, 1 committed ticket, resubmit `202` with the same ID, changed payload `409` |
| Least privilege (live stack) | curl | agent token: approve `401`, metrics `401`; operator token: register `401`; anonymous: `401` |
| Secrets in logs (live stack) | grep every container log for each token and the DB password | 0 matches |

Log files from these runs are kept alongside the project in
`artifacts/agentreconcile-20261024/` (`go-tests.log`, `race-tests.log`,
`fault-results.json`, `govulncheck.log`, `compose-demo.log`, `examples.log`).

## Demonstration excerpt (clean run)

```text
PASS lost_response provider=plain  state=COMPLETED     dispatches=1 checks=1 committed_tickets=1
attempt transports: ['ambiguous']
audit trail: ['operation_registered', 'operation_ready', 'execution_claimed', 'attempt_started',
              'attempt_became_ambiguous', 'execution_claimed', 'verification_performed', 'operation_reconciled']
state COMPLETED, version 5, 8 audit events before and after restart: unchanged
PASS eventual      provider=plain  state=COMPLETED     dispatches=1 checks=5 committed_tickets=1   (API and worker restarted mid-flight)
PASS unknown       provider=opaque state=MANUAL_REVIEW dispatches=1 checks=2 committed_tickets=1
operator attest_completed → COMPLETED
```

## Not executed

- `TestGitHubLive`: no sandbox repository or token was available. The GitHub
  connector has **not** been run against the real GitHub API.
- GitHub Actions CI: not run.
- Load, soak and long-duration tests: none performed. No throughput or latency
  figures are claimed.

## Defects found and fixed during this round

- The worker process exited on any step error, including expected fencing
  conflicts. It now logs, backs off and continues.
- Approving a retry left the verification budget exhausted, so the new attempt
  went back to review without ever being verified. A retry approval now grants
  a fresh, bounded check budget.
- Worker-side metrics (`provider_requests_total`, `reconciliation_duration`)
  were recorded but never exported. The worker now has an optional,
  credential-protected metrics listener, and journal gauges are exported only
  by the API, so nothing is double-counted.
- GitHub listings decode `"pull_request": null` as non-empty raw JSON, so
  every issue was skipped as a pull request. Fixed and covered by a test.
- An outcome settled by "request never sent" was labelled `provider_verified`.
  It now uses its own category, `transport_not_sent`.
- A data race in the fake GitHub server used by tests (caught by `-race`).
- Ten reachable dependency vulnerabilities (see above).
