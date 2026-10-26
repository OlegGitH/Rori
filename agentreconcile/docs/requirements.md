# MASTER IMPLEMENTATION PROMPT — AgentReconcile

## 1. Your Role

Act as a Principal Go Engineer, Distributed Systems Architect, Reliability Engineer, and AI Infrastructure Engineer.

You are responsible for architecting, implementing, testing, documenting, and preparing a complete working project called **AgentReconcile**.

Do not stop at architecture diagrams, pseudocode, or project scaffolding.

Implement functional software, write tests, execute them, resolve failures, and deliver a demonstrable end-to-end system.

Follow production-oriented engineering practices while avoiding unnecessary complexity.

Prioritize a small, correct, testable vertical slice over an impressive but incomplete platform.

---

# 2. Product Vision

## AgentReconcile — Verified Business Actions for AI Agents

**Core promise:**

"Know whether your AI agent actually completed an action. Detect ambiguous outcomes, prevent unsafe duplicate execution, and recover from failures without blindly repeating business operations."

AI agents increasingly execute operations such as:

- Creating support tickets.
- Updating customer records.
- Creating orders.
- Sending emails.
- Modifying CRM entities.
- Triggering billing operations.
- Updating infrastructure resources.
- Coordinating actions across multiple services.

These actions often involve external APIs that can partially fail.

### Example problem

An AI agent calls an external API to create a support ticket.

The API successfully creates ticket #7582, but the HTTP response is lost.

The agent observes a timeout.

A naive retry creates a second ticket.

The user sees duplicate records, while the agent may incorrectly report success or failure.

AgentReconcile must preserve the logical operation identity, track execution evidence, reconcile uncertain outcomes, and prevent unsafe automatic retries.

### Fundamental correctness constraint

Do not claim unconditional exactly-once execution.

There is no general way to guarantee exactly-once external side effects across independent systems without cooperation from the external provider.

The platform must explicitly distinguish:

- Operation accepted locally.
- External request attempted.
- External operation confirmed.
- External operation confirmed not applied.
- Outcome still unknown.
- Duplicate effect detected.
- Manual intervention required.

When evidence is insufficient, report uncertainty rather than assuming success or failure.

---

# 3. Product Positioning

AgentReconcile is NOT:

- An LLM framework.
- A replacement for LangGraph.
- A replacement for Temporal.
- A general message broker.
- Another OpenTelemetry dashboard.
- A generic API gateway.
- An MCP security gateway.
- A universal transaction manager.

AgentReconcile IS:

**An outcome-verification and recovery layer for business actions performed by AI agents and automated workflows.**

It should integrate with existing Go, Python, and TypeScript applications through a small HTTP API.

The first version must require no LLM and no external AI provider.

### Competitive differentiation

Focus on five capabilities:

1. **Durable Operation Identity** — track one logical business operation across retries, crashes, and repeated agent calls.
2. **Independent Outcome Verification** — use provider-specific evidence to determine whether the intended state exists.
3. **Explicit Uncertainty** — never confuse timeout, missing evidence, and confirmed failure.
4. **Safe Reconciliation** — retry only when the operation is demonstrably safe to repeat.
5. **Fault Injection and Recovery Testing** — prove expected behavior under realistic distributed-systems failures.

The long-term differentiation is not simply idempotency. It is combining execution records, independent evidence, recovery decisions, and reproducible fault-injection testing in a developer-friendly product.

---

# 4. Mandatory Technology Stack

Use Go for the entire initial implementation.

### Backend

- Latest stable Go version compatible with chosen dependencies.
- `net/http` for the HTTP server.
- PostgreSQL for durable state.
- `pgx` or `pgxpool` for PostgreSQL access.
- SQL migrations using goose.
- `log/slog` for structured logging.
- OpenTelemetry for metrics and traces.
- `context.Context` propagation.
- Standard Go testing tools.
- Testcontainers for integration testing, if practical.
- Docker Compose for local development.

### Architecture

Start with a modular Go application, not a microservice architecture.

Use one API process and a separately runnable worker mode, sharing the same core modules.

Avoid Kafka, Redis, Kubernetes, vector databases, and event buses in the first version unless genuinely necessary.

Use PostgreSQL-backed work scheduling initially.

### External integrations

The initial MVP must support:

1. A synthetic ticket-service API under our control.
2. One realistic adapter interface for future providers.
3. A reference Go HTTP client for AI agents.
4. A minimal Python integration example.

TypeScript integration may be added after the core Go functionality is proven.

No Next.js dashboard in Phase 1.

---

# 5. Initial System Architecture

Implement the following structure:

AI Agent / Automation
→ AgentReconcile HTTP API
→ Operation Journal (PostgreSQL)
→ Execution Coordinator
→ External Service Adapter
→ Outcome Verifier
→ Reconciliation Engine
→ Verified Outcome / Unknown / Manual Review

The external service adapter is responsible for:

- Sending the business operation.
- Passing provider-supported idempotency keys.
- Correlating provider requests and response identifiers.
- Looking up the resulting business entity.
- Returning structured evidence.

The operation journal stores the logical operation independently of worker execution.

The reconciliation engine decides whether the operation can be confirmed, retried, or escalated.

All key state transitions must be durable.

---

# 6. Domain Model

Implement the following concepts.

## Logical Operation

Represents one intended business action.

Fields:

- Operation ID (UUID).
- Tenant ID.
- Agent/workflow ID.
- Logical idempotency key.
- Provider identifier.
- Operation type.
- Canonical request payload or reference.
- Request fingerprint.
- Current state.
- Created timestamp.
- Updated timestamp.
- Deadline.
- Correlation ID.
- Verification policy.
- Schema version.

Use a database uniqueness constraint on the appropriate tenant-scoped logical operation identity.

If a caller reuses an idempotency key with a different canonical request fingerprint, reject it as a conflict.

Do not deduplicate solely because two requests happen to contain similar JSON.

## Execution Attempt

Represents an attempt to execute the external action.

Fields:

- Attempt ID.
- Operation ID.
- Attempt number.
- Attempt lifecycle state.
- Started timestamp.
- Completed timestamp.
- Provider request ID.
- Transport result.
- HTTP status when available.
- Structured failure category.
- Lease or fencing information where appropriate.

## Outcome Observation

Represents independently collected information about the external system.

Fields:

- Observation ID.
- Operation ID.
- Provider entity ID.
- Observed state.
- Evidence source.
- Evidence timestamp.
- Collection timestamp.
- Evidence digest.
- Verification result.
- Confidence category based on documented evidence rules.

Do not invent numerical confidence percentages.

## Reconciliation Decision

Represents the decision made after examining current state and evidence.

Examples:

- Confirm completed.
- Confirm not applied.
- Recheck later.
- Retry safely.
- Potential duplicate detected.
- Escalate for manual review.
- Require explicit approval.

## Audit Event

Record important transitions:

- Operation registered.
- Execution claimed.
- Attempt started.
- Provider response received.
- Attempt outcome became ambiguous.
- Verification performed.
- Duplicate detected.
- Retry authorized.
- Manual approval received.
- Operation reconciled.

Store immutable append-only audit records at the application level, with timestamps and correlation IDs.

Do not describe an ordinary append-only database table as tamper-proof.

---

# 7. State Machine

Implement an explicit, validated state machine.

Suggested states:

- REGISTERED
- READY
- DISPATCHING
- VERIFYING
- UNKNOWN
- RETRY_SCHEDULED
- COMPLETED
- CONFIRMED_NOT_APPLIED
- DUPLICATE_DETECTED
- MANUAL_REVIEW
- CANCELLED

Clearly document terminal states and allowed transitions.

Important considerations:

- COMPLETED requires sufficient provider evidence.
- A timeout does not mean the operation failed.
- UNKNOWN is a first-class state.
- A canceled operation may already have caused a remote effect.
- Worker crashes must not silently lose work.
- A restart must preserve all committed operation records.
- Duplicate inbound requests must not create duplicate logical operations.
- Concurrent workers must not independently dispatch the same logical operation without coordination.

Use transactional state transitions and PostgreSQL constraints wherever appropriate.

For leases, implement expiry and fencing or equivalent ownership checks to prevent stale workers from changing state after losing ownership.

Distinguish between a durable decision to dispatch and an actual remote side effect.

The database and external provider do not share a transaction. The design must account for crashes between any two steps.

---

# 8. Connector Interface

Design a Go adapter interface that supports execution and independent verification.

Conceptually:

- Execute(context, operation) → execution result
- Verify(context, operation) → outcome evidence
- Capabilities() → provider capability description

Define capabilities such as:

- Supports native idempotency keys.
- Supports lookup by idempotency key.
- Supports lookup by external reference.
- Supports reliable entity retrieval.
- Has eventual consistency.
- Supports compensating actions.

Do not assume that every API provides idempotency or reliable lookup.

The connector must explicitly declare what guarantees its provider supports.

### Example adapter: Ticket API

Implement a mock ticket service supporting:

- Create ticket.
- Retrieve ticket.
- Search by client-generated external reference.
- Optional idempotency key behavior.
- List matching tickets.
- Simulated failures.
- Delayed visibility of writes.

Build two execution modes:

**Mode A:** Provider supports server-side idempotency.

**Mode B:** Provider does not support idempotency.

This distinction is essential to demonstrate how the recovery policy changes.

In Mode B, a lost response after a possible commit must not cause an automatic retry unless additional evidence proves retry safety.

---

# 9. Reconciliation Engine

This is the most important part of the project.

Implement a deterministic reconciliation algorithm.

When an operation's execution result is ambiguous:

1. Read the persisted operation and attempt history.
2. Read provider capabilities.
3. Collect external outcome evidence.
4. Evaluate evidence freshness and completeness.
5. Classify the observed result.
6. Determine whether additional observation is necessary.
7. Decide if retry is safe.
8. Persist the decision and evidence atomically.
9. Schedule additional work or request manual review.
10. Return a structured result to the caller.

### Possible results

**CONFIRMED_COMPLETED**

Independent evidence confirms the expected business effect.

**CONFIRMED_NOT_APPLIED**

Reliable evidence demonstrates that no effect occurred, according to the provider's documented guarantees.

**UNKNOWN**

There is insufficient evidence to establish the outcome.

**DUPLICATE_DETECTED**

More than one business effect appears to match the logical operation.

**MANUAL_REVIEW_REQUIRED**

Safe automatic resolution is not possible.

### Retry policy

Automatically retry only when:

- Native provider idempotency provides the necessary guarantee; or
- Reliable evidence establishes that the previous attempt did not apply; or
- The operation is independently known to be repeat-safe.

Never treat a temporary absence from an eventually consistent search index as proof that an operation did not occur.

Implement bounded exponential backoff with jitter.

Implement timeouts and retry budgets.

Never retry indefinitely.

---

# 10. HTTP API

Implement a versioned REST API.

Required endpoints:

- `POST /v1/operations` — register a new logical operation.
- `GET /v1/operations/{id}` — get operation state.
- `GET /v1/operations/{id}/attempts` — execution history.
- `GET /v1/operations/{id}/observations` — verification evidence.
- `POST /v1/operations/{id}/reconcile` — request reconciliation.
- `POST /v1/operations/{id}/approve` — approve a pending recovery action.
- `GET /healthz` — liveness.
- `GET /readyz` — readiness.
- `GET /metrics` — Prometheus-compatible metrics.

Use structured JSON request and response schemas.

Registering an operation should not imply that the remote action already occurred.

For asynchronous execution, return an appropriate accepted response and an operation ID.

Clearly document API error codes, idempotency behavior, retries, and state transitions.

### Security requirements

- Authenticate requests using scoped service credentials in the MVP.
- Enforce tenant ownership on every operation lookup or modification.
- Keep credentials out of logs and evidence records.
- Protect approval endpoints.
- Reject unexpected or malformed payloads.
- Enforce request body limits.
- Avoid exposing unrestricted SSRF-capable provider URLs.
- Do not allow user-submitted arbitrary shell commands.

Use explicit provider configurations instead of accepting arbitrary execution destinations.

---

# 11. PostgreSQL Design

Create migrations for:

- operations
- execution_attempts
- outcome_observations
- reconciliation_decisions
- audit_events
- worker_leases or equivalent durable work-state tables

Include:

- Unique constraints for logical idempotency.
- Appropriate foreign keys.
- Required indexes.
- Consistent timestamps.
- Tenant-scoped queries.
- Transactional state transitions.
- Work-claiming with safe concurrent access.

Use `FOR UPDATE SKIP LOCKED` or an equivalent proven pattern for worker scheduling where appropriate.

Do not hold a PostgreSQL transaction open during an external HTTP request.

Handle stale leases, abandoned execution attempts, and process restarts.

Explain the crash window between recording intent and sending the external request.

The worker must not blindly repeat uncertain in-flight operations.

---

# 12. Fault Injection Engine

Create a reusable fault-injection test harness.

This is a mandatory deliverable.

Simulate at least these scenarios:

1. External API returns success normally.
2. Request fails before reaching the external system.
3. External API commits, but the response is lost.
4. External API commits, then returns an unexpected error.
5. Worker crashes immediately before dispatch.
6. Worker crashes after external commit but before local persistence.
7. Duplicate inbound operation requests.
8. Two workers race to execute the same operation.
9. External API is temporarily unavailable.
10. Provider applies writes but exposes them through eventually consistent reads.
11. Reconciliation receives stale or contradictory evidence.
12. Same idempotency key is submitted with a different payload.
13. Provider already contains duplicate entities.
14. Agent cancels an operation after dispatch begins.
15. Reconciliation is interrupted and resumes after restart.
16. Provider returns rate limiting or transient 5xx errors.

Use controlled failure injection at explicit boundaries, not random sleeps alone.

Where timing matters, use deterministic synchronization points or controllable clocks.

For each scenario, assert the allowed state transitions and actual external side-effect count.

### Critical acceptance tests

Test A:

One logical create-ticket request is submitted 100 times concurrently.

Expected:

- One logical operation is registered.
- At most one external effect occurs when the provider supplies effective idempotency.
- All callers can retrieve the consistent recorded operation state.

Test B:

The provider commits the ticket but the HTTP response is lost.

Expected:

- AgentReconcile preserves the ambiguity.
- Verification discovers the existing ticket.
- No unsafe second ticket is created.
- The final state is supported by stored evidence.

Test C:

The provider has no idempotency support and no reliable lookup capability.

Expected:

- Ambiguous execution is classified UNKNOWN.
- No automatic retry is performed.
- The operation can be escalated for manual review.

Test D:

The service is restarted while operations are in progress.

Expected:

- Durable history survives.
- Leases recover safely.
- No unresolved operation disappears.
- The system does not blindly replay a potentially committed non-idempotent action.

---

# 13. Observability

Use OpenTelemetry and structured logging.

Implement:

- Operation-level correlation IDs.
- Trace propagation.
- Execution and verification spans.
- Retry counters.
- Unknown-outcome counters.
- Duplicate-effect counters.
- Reconciliation latency.
- Provider error classifications.
- Outstanding manual-review count.

Example metrics:

- `agentreconcile_operations_total`
- `agentreconcile_unknown_outcomes`
- `agentreconcile_duplicates_detected_total`
- `agentreconcile_reconciliation_duration_seconds`
- `agentreconcile_manual_review_pending`
- `agentreconcile_provider_requests_total`

Use bounded labels. Never use operation IDs, customer IDs, or other high-cardinality identifiers as metric labels.

Ensure logs do not expose API tokens, personally identifiable information, or sensitive business payloads.

---

# 14. Optional AI Assistance

The core platform must work entirely without an LLM.

Later, an AI assistant may:

- Explain uncertain failures.
- Summarize incident evidence.
- Propose recovery strategies.
- Generate integration tests.
- Recommend connector improvements.
- Help operators investigate duplicates.

AI must never be the authoritative source for determining whether an external operation completed.

Verification must rely on deterministic rules and trustworthy provider evidence.

AI may recommend actions, but execution must still pass authorization, policy, and approval checks.

---

# 15. Reference Agent Integration

Build a demonstration agent workflow:

User request:

"Create a support ticket for customer 104 about a failed payment."

The agent calls AgentReconcile with:

- Tenant ID.
- Workflow ID.
- Logical operation ID.
- Provider.
- Action type.
- External customer reference.
- Ticket details.
- Business correlation reference.

AgentReconcile manages the execution lifecycle.

The agent polls or retrieves the resulting state.

Demonstrate three cases:

**Success:** Ticket created and verified.

**Lost response:** Ticket created, response lost, then recovered through reconciliation.

**Unknown:** External state cannot be confirmed and manual review is required.

Provide a Go example and a Python example.

Do not require LangGraph, LangChain, OpenAI SDK, or any specific AI provider.

---

# 16. Repository Structure

Use a modular monolith initially.

Suggested layout:

agentreconcile/
- cmd/agentreconcile/
- internal/api/
- internal/domain/
- internal/operations/
- internal/execution/
- internal/reconciliation/
- internal/providers/
- internal/providers/mockticket/
- internal/persistence/postgres/
- internal/workers/
- internal/observability/
- internal/security/
- pkg/client/
- migrations/
- examples/go-agent/
- examples/python-agent/
- examples/mock-ticket-service/
- tests/integration/
- tests/fault-injection/
- deployments/
- docs/
- Dockerfile
- compose.yaml
- Makefile
- go.mod
- README.md

Do not create unnecessary packages if a simpler design is clearer.

Apply dependency inversion where it adds testability.

Avoid excessive abstractions, reflection, and overengineering.

---

# 17. CLI and Developer Experience

Provide commands:

`agentreconcile serve`

`agentreconcile worker`

`agentreconcile migrate up`

`agentreconcile demo`

`agentreconcile operations list`

`agentreconcile operations inspect <id>`

`agentreconcile operations reconcile <id>`

`agentreconcile test-failures`

The CLI must support environment configuration, readable errors, and machine-readable output where applicable.

An operator should be able to start the system using Docker Compose and reproduce the lost-response scenario without manually constructing database records.

---

# 18. Implementation Phases

## Phase 1 — Working Core

Implement:

1. Go project.
2. PostgreSQL schema and migrations.
3. Operation domain model.
4. Durable idempotency records.
5. HTTP API.
6. Mock ticket service.
7. Basic adapter interface.
8. Worker execution.
9. Structured operation status responses.
10. Unit and integration tests.

Acceptance:

The system can register an operation, execute it through the mock service, persist its history, and retrieve the verified result.

## Phase 2 — Ambiguous Outcomes

Implement:

1. Timeout classification.
2. UNKNOWN state.
3. Verification adapter.
4. Reconciliation engine.
5. Provider idempotency capability detection.
6. Safe retry decisions.
7. Durable retry scheduling.
8. Process restart recovery.
9. Concurrent worker coordination.

Acceptance:

A provider-side commit followed by a lost response does not automatically create a duplicate ticket.

## Phase 3 — Reliability Testing

Implement:

1. Fault injection controls.
2. Deterministic crash-point tests.
3. Delayed-consistency simulation.
4. Duplicate-request concurrency tests.
5. Reconciliation interruption tests.
6. Verification evidence reports.
7. OpenTelemetry instrumentation.

Acceptance:

Every required failure scenario has an executable test and an explicitly documented outcome.

## Phase 4 — Real Integration

Implement:

1. One real provider connector chosen for reliable sandbox access.
2. Provider-specific outcome lookup.
3. Provider capability documentation.
4. Go client SDK.
5. Python example.
6. Docker Compose demonstration.
7. Integration documentation.

Do not bypass access limitations or claim real-provider tests passed when credentials or sandbox access are unavailable.

## Phase 5 — Developer Release

Prepare:

- Professional README.
- Quick-start guide.
- Architecture documentation.
- State-machine documentation.
- Failure semantics.
- Limitations and supported guarantees.
- Security model.
- Example API calls.
- Executable demo scenarios.
- GitHub Actions CI.
- Contribution guidelines.
- Open-source license recommendation.
- Roadmap.
- Launch article.
- Hacker News and Reddit launch drafts.

---

# 19. Commercial Roadmap

Do not build the SaaS dashboard during the first MVP unless the backend is complete.

Future paid capabilities may include:

- Multi-organization management.
- Hosted reconciliation workers.
- Workflow reliability analytics.
- Multiple provider integrations.
- Human approval inbox.
- Recovery policy templates.
- Compliance and audit exports.
- SLA reports.
- Managed alerting.
- Enterprise SSO.
- Self-hosted enterprise deployment.
- Historical outcome analytics.

The open-source core should remain useful independently.

Commercial differentiation should focus on reducing unresolved business operations and operational investigation effort, not merely counting tool calls.

---

# 20. Quality and Security Standards

Required:

- Idiomatic Go.
- Explicit error handling.
- Context cancellation.
- Bounded concurrency.
- Race detector testing.
- Transaction-safe state updates.
- Prepared/parameterized SQL.
- Durable retries.
- Lease recovery.
- Reproducible builds.
- Safe configuration defaults.
- HTTP connection and request timeouts.
- Graceful shutdown.
- Secret redaction.
- Tenant isolation.
- Audit history.
- Integration tests.
- No fabricated test results.

Do not send real emails, issue real payments, or modify production systems during automated tests.

Use disposable test environments and synthetic data.

Do not automatically perform high-impact compensating actions unless a documented provider capability and explicit authorization make them safe.

---

# 21. Engineering Decisions to Document

Create architecture decision records explaining:

1. Why PostgreSQL is used for durable state.
2. Why exactly-once external execution is not universally guaranteed.
3. How idempotency keys are scoped.
4. Why UNKNOWN is a required operation state.
5. How worker lease recovery works.
6. How replay safety differs from retry safety.
7. How reconciliation evidence is evaluated.
8. Why the project does not replace Temporal.
9. How provider capabilities influence recovery.
10. Which deployment and concurrency assumptions the first version makes.

For each decision, explain the alternatives and trade-offs.

---

# 22. Success Metrics

Measure:

- Logical operations accepted.
- Confirmed operations.
- Uncertain outcomes.
- Duplicates detected.
- Unsafe retries prevented.
- Reconciliation success rate.
- Average reconciliation latency.
- Manual-review rate.
- Integration effort.
- Worker crash recovery behavior.

Avoid marketing guarantees based on simulations alone.

Clearly distinguish laboratory performance from production measurements.

---

# 23. Required Final Demonstration

The final demonstration must show the following workflow:

**Step 1:** Start AgentReconcile and PostgreSQL.

**Step 2:** Start the mock external ticket service.

**Step 3:** Submit an operation to create a ticket.

**Step 4:** Configure the mock API to persist the ticket and then drop the response.

**Step 5:** Observe AgentReconcile classifying the result as uncertain.

**Step 6:** Trigger or await reconciliation.

**Step 7:** Verify that AgentReconcile discovers the previously created ticket.

**Step 8:** Confirm that no duplicate ticket was created.

**Step 9:** Restart AgentReconcile and verify durable operation history remains correct.

**Step 10:** Repeat the experiment against a mock provider without idempotency or reliable lookup and demonstrate that the system safely preserves UNKNOWN instead of blindly retrying.

These scenarios must run using real Go code and PostgreSQL, not mocked business logic inside a presentation.

---

# 24. Execution Instructions

Start implementation now.

First inspect the existing repository and environment. If no repository exists, create the project from scratch.

Produce a concise implementation plan, then begin coding.

Work in small, runnable vertical slices.

For each slice:

1. Implement real code.
2. Add appropriate tests.
3. Execute available tests.
4. Fix failures.
5. Document important design decisions.
6. Continue to the next slice.

Do not stop to ask routine architecture questions. Choose reasonable defaults and document them.

Prioritize deterministic correctness and testability.

If a requested feature cannot be implemented in the available environment, state what is blocked and continue with the independent parts.

Do not claim production readiness without actual evidence.

Do not claim tests passed unless they were executed.

Do not build an elaborate frontend while the reconciliation engine remains incomplete.

## Definition of Done

The MVP is complete when:

- The Go application compiles.
- PostgreSQL migrations work.
- The API is operational.
- Operations persist across restarts.
- Concurrent duplicate requests are handled correctly.
- The mock provider supports controlled failures.
- Lost responses after successful writes are reconciled.
- Unsafe automatic retries are prevented.
- All critical fault-injection tests pass.
- A Go and Python client can use the API.
- The full demonstration can run locally using documented commands.
- Test results and remaining limitations are reported truthfully.

**The most important principle: AgentReconcile must never turn an uncertain external action into an unsafe repeated business operation merely because a retry seems convenient.**

Begin with the minimum end-to-end implementation and continue through the verified fault-injection demonstration.