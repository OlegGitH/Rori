# Testing

Unit tests need no credentials, database or network. Other layers need Docker or a running stack.

| Layer | Command | Needs |
| --- | --- | --- |
| Go unit tests with the race detector | `make test` | Go |
| `go vet` | `make vet` | Go |
| Console: docs check, unit tests, types, lint, build | `make web-check` | Node.js, `make web-install` |
| Integration and crash recovery | `make integration` | Docker, `.env`, 20 GiB free disk space |
| Smoke | `make smoke` | A running stack |
| Browser | `make e2e` | A running stack and Playwright's Chromium |
| Coverage | `make coverage` | Docker, Go, Node.js |
| Everything with an HTML report | `make test-all` | All of the above |

Start with `make test` and `make web-check`. Most changes need no more.

## What the unit tests cover

Role and approval rules, strict decoding, credential encryption, device signatures, workspace and
command rules, provider adapters, workflows and server startup.

The tests also replay recorded Temporal histories from `internal/durable/testdata`. If your change
to workflow code alters the order of commands, that test fails, because it would break runs that are
in progress. Register a new workflow name for such a change.

## Integration

```sh
make configure      # once, creates .env
make integration
```

This starts a separate Compose project named `paro-integration` on ports `15432`, `17233` and
`18080`, and deletes only its own containers and volumes. The model is a local simulator, so no key
is needed. It covers repositories, tenant isolation, the API and workflows. Then it stops workers at
several points and checks that the runs recover. See
[what the recovery test covers](execution-and-recovery.md#what-the-recovery-test-covers).

To run it beside another copy:

```sh
RORI_TEST_PROJECT=paro-integration-2 \
TEST_POSTGRES_PORT=25432 TEST_TEMPORAL_PORT=27233 TEST_API_PORT=28080 \
make integration
```

You can also run the database tests alone against a disposable database:

```sh
TEST_DATABASE_URL="postgres://..." \
go test -p 1 -count=1 -run Integration ./internal/state ./internal/api ./internal/durable ./cmd/rorid
```

The database must be named `paro` for the test that checks access as the restricted role. Never point
these tests at data you want to keep.

## Browser tests

```sh
make start
cd web && npx playwright install chromium && cd ..
make e2e
```

They use `RORI_API_TOKEN` from `.env`. Set `RORI_E2E_BASE_URL` and `RORI_E2E_TOKEN` to test another
address. Some tests create projects and archive them afterwards. `make e2e-clean` removes leftovers.

## Coverage and reports

`make coverage` runs the Go tests against a temporary PostgreSQL container and checks minimum values.
`make test-all` writes a report under `artifacts/test-reports/`, also when a stage fails. CI uploads
the same report.

A passing suite does not prove that a real provider works, that a cloud deployment recovers or that
the system is secure.
