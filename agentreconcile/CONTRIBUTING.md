# Contributing

Thanks for helping make agent actions verifiable.

## Ground rules
1. **Never trade safety for convenience.** A change must not cause an
   uncertain external action to be repeated without one of the documented
   justifications (ADR 0006). If in doubt, escalate to `MANUAL_REVIEW`.
2. **Every behaviour change needs an executable test.** Decision-rule changes
   go in `internal/domain/domain_test.go`; persistence and recovery changes need
   a scenario in `internal/lab/harness.go` that asserts the final state *and*
   the provider's real side-effect count.
3. **No fabricated results.** Do not claim a test passed unless you ran it.
   Live-provider tests must be marked as not run when credentials are missing.
4. **Synthetic data only.** Tests must never send email, charge money or touch
   production systems.

## Development
```sh
make test                                     # unit tests
docker run -d --name ar-test -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=agentreconcile_test -p 127.0.0.1:55499:5432 postgres:16.10-alpine
export AR_TEST_DATABASE_URL=postgres://postgres:dev@127.0.0.1:55499/agentreconcile_test?sslmode=disable
make test-integration                         # fault matrix, process restarts, security
make test-race                                # race detector in a Linux container
make vet
```

## Code style
- Idiomatic Go, `gofmt`, standard library first.
- No PostgreSQL transaction may stay open across provider I/O.
- Keep metric labels bounded; never log tokens, headers or payloads.
- Prefer small explicit code over abstractions; add an ADR for decisions that
  change guarantees.

## Adding a connector
See [docs/connectors.md](docs/connectors.md#writing-a-new-connector). Declare
capabilities conservatively and test lost responses and lagging reads against
a fake.
