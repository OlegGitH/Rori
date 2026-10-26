# Architecture decision records

| # | Decision |
|---|---|
| [0001](0001-postgresql-for-durable-state.md) | PostgreSQL is the journal and the work queue |
| [0002](0002-no-exactly-once-claim.md) | Exactly-once external execution is not claimed |
| [0003](0003-idempotency-key-scope.md) | Idempotency keys are tenant-scoped and bound to a request fingerprint |
| [0004](0004-unknown-is-a-state.md) | UNKNOWN is a first-class state |
| [0005](0005-lease-recovery-and-fencing.md) | Leases with fencing; recovered dispatches verify first |
| [0006](0006-replay-safety-vs-retry-safety.md) | Replay safety and retry safety are different properties |
| [0007](0007-evidence-evaluation.md) | Evidence is evaluated by a pure, ordered rule set |
| [0008](0008-not-a-temporal-replacement.md) | AgentReconcile does not replace Temporal |
| [0009](0009-capabilities-drive-recovery.md) | Declared provider capabilities drive recovery policy |
| [0010](0010-deployment-and-concurrency-assumptions.md) | Deployment and concurrency assumptions for v0.x |
