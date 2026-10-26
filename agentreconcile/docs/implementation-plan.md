# Implementation plan and status

AgentReconcile is a separate Go module and deployment inside this workspace.
No LLM is used. No real customer action and no paid or cloud integration is
authorized. A real third-party connector run is an access-dependent release
gate, and synthetic evidence must not be described as production
certification.

| Slice | Status |
|---|---|
| 1. Domain contracts, deterministic decision table, tenant-scoped canonical identity | done |
| 2. PostgreSQL journal, goose migrations, transactional events, fenced claims | done |
| 3. HTTP ticket lab with separately committed provider records and controlled faults | done (search, ground-truth inspection) |
| 4. Bounded worker execution and independent verification; recovered dispatches verify first | done (bounded concurrency, graceful drain, error resilience, `not_sent` proof) |
| 5. Scoped HTTP API, version-bound approvals (recheck, retry, attestations), cancellation, clients and CLI | done |
| 6. PostgreSQL fault matrix, race tests, real process-restart tests | done (22 scenarios; 4 crash boundaries; race detector in Linux container) |
| 7. Compose, telemetry, security/ADR/operator documentation, test report | done |
| 8. Real provider connector (GitHub Issues) | implemented and tested against a fake API; **live run blocked on sandbox credentials** |

Remaining gates before a public release: run `TestGitHubLive` against a
sandbox repository, run CI on GitHub, choose a license (Apache-2.0
recommended), and publish a security contact.
