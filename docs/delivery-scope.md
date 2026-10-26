# Delivery scope and release plan

> Historical assessment (2026-09-27). Use the [first deployed release plan](first-deployed-release.md) for current logic, confirmed deployment blockers and release gates. Some foundations listed as missing below have since been implemented; the original full-product roadmap remains useful.

## Current readiness

This assessment describes the repository as of 2026-09-27.

| Target | Readiness | Basis |
| --- | ---: | --- |
| Local personal alpha | 70% | Core workflows, UI, auth, projects, vault, and devices operate on one host |
| Durable-backend v0.2 gate | 85% | Restart recovery passes; some crash points and current-image verification remain |
| Secure small-team beta | 55% | Tenant isolation and WorkOS integration are implemented locally; cloud recovery, external identity, penetration, and coverage gates remain |
| Enterprise production | 35% | Tenant-aware application controls and cloud infrastructure are defined; production evidence, general policy, security operations, and recovery certification remain |
| Full objective-ownership v1.0 | 20–25% | Durable reasoning exists; general tools, memory, evidence verification, and organization are incomplete |

## Implemented foundation

- Durable PostgreSQL domain records and append-only events.
- Persistent Temporal workflows and outbox delivery.
- Checkpointed model calls with bounded retry.
- Executive, research, engineering, and critic roles.
- Project and objective tracking.
- Proposed and explicitly adopted decisions.
- User identities, roles, and revocable personal tokens.
- Organization memberships, forced PostgreSQL RLS, and tenant-scoped authorization.
- WorkOS AuthKit integration, signed webhooks, expiring organization-scoped tokens.
- Redis request limits, provider concurrency leases, and circuit breaking.
- GCP Terraform for Cloud Run, Cloud SQL HA/DR, Memorystore, KMS, and edge controls.
- Encrypted provider credential vault.
- macOS, Linux, and native Windows Service computer-agent provisioning.
- Signed device protocol, capabilities, leases, receipts, and cancellation.
- Exact-payload human approval for `command.run`.
- Next.js control console and test-report generation.

## Missing capability groups

### Project memory

- Document ingestion and extraction
- Artifact/object storage
- `pgvector` and hybrid retrieval
- Project hierarchy and dependency graph
- Context builder with token budgeting
- Source-level provenance and citations
- Retention, deletion, and access policies

### Tool execution

- Generic capability registry and gateway
- Web retrieval
- GitHub reads and patch preparation
- Scoped central filesystem operations
- Sandboxed code execution
- MCP client and trust validation
- External API connectors
- Evidence and receipts for every tool call

### Governance

- Durable versioned policies
- Effective-authority computation
- Generic approvals for any elevated action
- Delegation records and depth enforcement
- Cost, time, token, and risk budgets
- Approval expiry, reduced scope, sandbox, and separation of duties
- Signed audit receipt chain

### Epistemic assurance

- Claim extraction and identities
- Claim/evidence graph
- Contradiction detection
- Independent verification jobs
- Confidence and freshness models
- Real decision certificates
- Certificate signing, export, and verification

### Security operations

- Security event ingestion
- Threat detections and incidents
- Prompt-injection detection
- Memory firewall enforcement
- Quarantine service
- Credential and network anomaly detection
- Tool manifest and vulnerability scanning
- Forensic snapshots
- Alerting and notification delivery

### Observability

- OpenTelemetry export
- Trace/span correlation
- Live SSE or WebSocket updates
- Provider latency and token metrics
- Cost accounting
- Black-box reconstruction
- Counterfactual replay service
- Log aggregation and alert rules

### Coordination

- Versioned agent registry
- Dynamic worker registration
- Agent-to-agent messages
- Delegation and context-transfer records
- Communication and social graphs
- Aggregate swarm detection and limits
- Signed coordination fabric

### Provider support

Implemented runtime adapters now include OpenAI Responses, Anthropic Messages,
Gemini, Perplexity Agent API, and OpenAI-compatible execution for Mistral, Groq,
OpenRouter, and Hugging Face Inference Providers. The credential vault can run a
bounded connection test for each enabled provider.

Remaining work:

- A single model capability, availability, price, and routing registry
- Measured fallback policy with frozen per-run routing decisions
- Provider-specific token, latency, cost, and contract telemetry
- Local-model runtime adapter and deployment contract
- Continuous live-provider compatibility evaluation within explicit spend limits

### Enterprise platform

- Production verification of WorkOS OIDC/SAML, mandatory MFA, and SCIM
- Project membership and fine-grained authorization
- Managed KMS/HSM
- Infrastructure as code
- Managed/HA PostgreSQL and Temporal
- Signed images, SBOMs, SAST, and vulnerability scanning
- Recovery objectives, restore drills, performance tests, and penetration testing

The local application now includes organization isolation and Terraform cloud
definitions. Applying the infrastructure and collecting independent evidence
remain beta gates; see [Private SaaS beta hardening](private-saas-beta-hardening.md).

### Computer-agent distribution

- Windows Service and MSI/MSIX
- macOS signing and notarization
- Signed Linux repositories
- Automatic upgrade and rollback
- Device key rotation
- Remote uninstall
- Device posture and attestation
- OS sandbox profiles

## Delivery phases

### Phase 0 — Releasable baseline

**Goal:** make source, database, images, UI labels, and verification describe one
reproducible release.

Work:

1. Create the first reviewed Git commit and tag.
2. Protect the main branch and require CI.
3. Rebuild the main API, worker, and console images.
4. Apply the approval migration to the running environment.
5. Add and run a real-backend browser approval journey against rebuilt services.
6. Publish a new complete HTML report.
7. Add a machine-readable feature-status registry.
8. Display persistent Demo labels on demonstration modules.
9. Remove false `Live` and `Operational` labels.
10. Add dependency, secret, and image scanning.

Gate:

- A clean checkout can reproduce the tagged release.
- Source, migrations, container digests, documentation, and report match.
- Operators cannot confuse example findings with live findings.

### Phase 1 — v0.3 project memory

Work:

1. Add source, document, chunk, transformation, and artifact-version records.
2. Add object-storage interface and local/GCS implementations.
3. Add ingestion Temporal workflows.
4. Add `pgvector` and hybrid search.
5. Build the bounded context builder.
6. Attach source IDs to generated claims and decisions.
7. Connect Evidence and Provenance pages to real records.

Gate: answer a historical project question with identifiable source records and
transformation history.

### Phase 2 — v0.4 tool gateway

Work:

1. Add a versioned tool and capability registry.
2. Build the pre-execution gateway.
3. Implement web retrieval and source capture.
4. Implement GitHub read and patch workflows.
5. Implement scoped file access and sandboxed execution.
6. Implement MCP client discovery and validation.
7. Persist tool requests, policy decisions, outputs, evidence, and receipts.

Gate: investigate an issue, prepare a patch, run tests, and present the evidence
without bypassing authority.

### Phase 3 — v0.5 trust and governance

Work:

1. Add policy, rule, policy-version, evaluation, and delegation records.
2. Implement deny-precedence effective authority.
3. Generalize approvals to typed action proposals.
4. Add autonomy and cost budgets.
5. Add risk and blast-radius evaluation.
6. Add signed audit receipts and verification.
7. Implement quarantine and credential revocation actions.
8. Connect governance and audit screens to live services.

Gate: every external effect has an identity, authority source, policy evaluation,
exact approval where required, and verifiable receipt.

### Phase 4 — Epistemic and security engines

Work:

1. Extract and normalize claims.
2. Build evidence and contradiction graphs.
3. Schedule independent verification.
4. Calculate confidence and freshness.
5. Generate signed decision certificates.
6. Add injection and anomaly signals.
7. Enforce memory admission rules.
8. Add incidents, investigations, and forensic snapshots.

Gate: reconstruct a decision from its sources, transformations, claims, policy
results, approval, execution, and signed result.

### Phase 5 — v0.6 autonomous operations

Work:

- multi-day objectives;
- Temporal schedules;
- durable approval waits;
- monitoring and follow-up jobs;
- deadlines and escalations;
- notification delivery;
- portfolio attention queue.

Gate: progress an objective across outages, schedules, and delayed approvals
without duplicate work or lost authority state.

### Phase 6 — v0.7 cloud and everywhere

Work:

- GCP infrastructure as code;
- managed PostgreSQL and secrets;
- production Temporal topology;
- OIDC and stronger session management;
- SSE updates and responsive PWA;
- device upgrade channel;
- load, failover, and disaster-recovery testing.

Gate: safely continue the same authenticated session and run across devices
under measured recovery objectives.

### Phase 7 — v0.8 through v1.0

- Chief-of-Staff inbox, priorities, blockers, and briefings
- Dynamic agent registry and capability routing
- Coordination fabric, social graph, and swarm detection
- Multi-provider runtime
- Realtime voice and optional avatar
- Cross-disciplinary objective planning and continuous evaluation
- Evidence-backed final decision packages

Gate: Rori advances a broad objective through authorized planning, execution,
evaluation, and decision packaging.

## Verification still required

The local two-worker crash matrix now covers crashes before generation, during
an unacknowledged provider request, after a response checkpoint, between a
specialist and critic, during final synthesis and finalization, plus concurrent
approval and cancellation races. Remaining certification work is:

- Database and Temporal network partitions
- Backup and full-volume restore drill
- Load and soak tests
- Fuzzing of signed protocols and JSON boundaries
- Cross-browser and accessibility tests
- Real macOS/Linux upgrade tests
- Live ten-problem model evaluation
- Security scanning and penetration test

## Immediate release blockers

1. The Git repository has no committed baseline.
2. The running main containers are older than the latest approval source.
3. The latest complete HTML report predates the approval implementation.
4. Demonstration modules can appear operational.
5. The central agent has no real external tool gateway.
