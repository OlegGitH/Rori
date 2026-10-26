# Testing Rori

The suite is split by failure boundary. The default unit suites do not require credentials, PostgreSQL, Temporal, or internet access.

| Layer | Command | Covers |
|---|---|---|
| Go unit and race | `make unit` | Domain rules, authority boundaries, strict decoding, vault encryption, device signatures, filesystem confinement, orchestration, and provider adapters |
| Web unit | `make web-unit` | Backend-to-UI mapping, mock isolation, typed browser adapters, URL encoding, error propagation, and secret transport |
| Smoke | `make smoke` | API health/auth, both web-app logins and HTTP-only cookies, product telemetry, and persisted radar lineage |
| Integration | `make integration` | PostgreSQL repositories, API contracts, Temporal workflow execution, idempotency, races, and a two-worker crash matrix with a mock model provider |
| Browser E2E | `make e2e` | Independent Mission Control and Radar authentication, route protection, cross-app status, radar evidence journeys, core workspaces, and hydration regressions |

The current source also tests the command-approval boundary: an exact proposal
is idempotent, changed content under the same operation key conflicts,
unauthenticated approval is rejected, approval atomically creates one device
job, denial creates none, and direct repository submission cannot bypass the
approval requirement.

The server lifecycle suite covers every startup mode, invalid configuration,
constructor and dependency failures, readiness transitions, pre-start
cancellation, graceful API/worker shutdown, and shutdown timeouts. The
integration runner also executes the `jarvisd` migration lifecycle against the
real disposable PostgreSQL database before repository and API contracts run.

Temporal compatibility is checked two ways. Workflow tests exercise V1 and V2
manager, delegation, review, budget, cancellation, and finalization paths. The
Temporal replayer also loads recorded `JarvisRunV1` and `JarvisRunV2` histories
from `internal/durable/testdata`; changing the order or identity of historical
commands fails the suite.

The crash matrix runs two Temporal workers and verifies recovery when no worker
is initially available, while a provider call is unacknowledged, after a model
response is saved, at the specialist/critic boundary, and during final
synthesis. A deterministic activity-boundary test injects retryable failure
during finalization. PostgreSQL race tests prove that concurrent approval
decisions create at most one device job and cancellation/finalization produces
one terminal event. The outbox test also covers process loss after Temporal
accepts a stable workflow ID but before PostgreSQL records delivery.

Repository integration tests also exercise the typed project and objective
create/update contracts through both Go and `/v1`. They verify strict payload
decoding, stable response shapes, immutable objective parent association, and
RLS-backed `404` behavior for cross-organization updates and associations.

Frontend behavior is split at testable boundaries: dashboard project scoping,
project-board normalization, and device status/expiry formatting have pure unit
coverage, while device and work-intake hooks own asynchronous mutations and
dirty-form state. Playwright verifies keyboard focus and discard protection in
the work dialog, accessible provisioning and board controls, and 390-pixel
mobile containment for the dialog, device page, and project status board.

The 2026-10-01 integration-enabled coverage run records 68.5% for
`cmd/jarvisd`, 77.5% for `internal/durable`, and 55.9% overall Go statements.
The first two Phase 1 package gates pass; the overall 65% gate remains open for
the later quality-gate step.

The 2026-10-23 complete PostgreSQL-backed profile records **67.98% overall**,
**61.30% for `cmd/jarvisd`**, and **73.95% for `internal/durable`**. All Go
coverage gates pass. The runner isolates each package in a disposable
`rori_restore_coverage_*` database, allowing the recovery inspector to enforce
its target-name guard. It instruments cross-package calls and merges coverage
by statement block. Retain a frozen runner copy/hash; do not edit a shell
runner while it is executing.

The console coverage gate passes locally as of 25 October: **82.50% statements
/76.93% branches /80.83% functions** across 728 tests, required 75/75/70 with
unchanged scope. The exact-revision report must still confirm it. Mobile App Studio and IncomeManager have
separate unit/E2E suites and successful local0.1.2 builds; their tests do not
inflate console coverage. See [P0 release hardening](/docs/p0-release-hardening)
for the conditional P1 gate and per-run evidence.

Every complete run publishes a self-contained report under `artifacts/test-reports/<run-id>/report.html`. The stable `artifacts/test-reports/latest.html` points to the most recent result, while `artifacts/test-reports/index.html` lists the run history. Each stage includes its status, command, duration, exit code, and expandable console output.

GitHub Actions uploads the complete report history as a `jarvis-test-report-<run-number>` artifact for every full CI run, including failed runs.

## Quick validation

```sh
make unit
make web-unit
```

## Running-stack validation

Start the application first, then run the read-only smoke and browser suites:

```sh
make start
make smoke
cd web && npx playwright install chromium && cd .. # first run only
make e2e
```

The E2E runner uses `JARVIS_API_TOKEN` from `.env` by default. Override the console URL or token when needed:

```sh
JARVIS_E2E_BASE_URL=https://jarvis.example \
RADAR_E2E_BASE_URL=https://radar.example \
JARVIS_E2E_TOKEN='personal-access-token' \
make e2e
```

Browser tests intentionally avoid mutating durable application records.

## Integration and crash recovery

```sh
make integration
```

The integration runner creates an isolated Compose project named `paro-integration`, uses ports `15432`, `17233`, and `18080`, and removes only its own containers and volumes. It can run beside the normal development stack. The model provider is a local deterministic mock, so no provider key is needed. Recovery runs use two workers and finish by querying PostgreSQL for exceeded attempt budgets, duplicate results, duplicate event sequences, missing organization scope, and non-terminal crash-matrix runs.

Port and project overrides are available for concurrent test runs:

```sh
JARVIS_TEST_PROJECT=paro-integration-2 \
TEST_POSTGRES_PORT=25432 \
TEST_TEMPORAL_PORT=27233 \
TEST_API_PORT=28080 \
make integration
```

## Full suite

With the normal stack running, this includes race tests, vet, web unit tests, type checking, linting, a production build, smoke checks, integration recovery, and browser E2E:

```sh
make test-all
```

`make test-all` generates the full HTML report even when a stage fails. For a faster local report covering unit, static analysis, both browser applications, smoke checks, and browser E2E, run:

```sh
make test-report-quick
```

The ten-problem live model evaluation remains separate because it consumes provider credentials and produces nondeterministic results.

Before treating a report as release evidence, confirm its run timestamp is later
than the source and container images being promoted. A healthy older container
does not validate newer source code.

## Coverage reports

```sh
make coverage
```

The Go coverage runner starts a disposable PostgreSQL container on an automatically selected loopback port. This ensures repository and API integration tests contribute to the measured production coverage. It removes the container and its data when the run finishes, writes `coverage.out`, and enforces a 40% statement-coverage floor. Docker must be running.

Vitest writes its report to `web/coverage/`. Coverage is used to find untested security and recovery branches; a passing percentage is not treated as a substitute for the restart, authority, and browser assertions above. The Phase 1 server-startup gate is at least 60% statement coverage for `cmd/jarvisd`; the lifecycle extraction reached 67.0% in its focused unit run.
