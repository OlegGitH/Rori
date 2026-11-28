# Rori architecture atlas

Reviewed **24 November 2026**, against repository revision **`f811e40`** and the
working tree at the time of the scan. The scan covered runtime entry points,
workflow and activity implementation, repositories, device and external-action
protocols, authentication, browser adapters, application boundaries, Compose and
Terraform. It did not inspect local secret files or establish live deployment
state.

[Open the full vector infographic](../assets/architecture/rori-architecture-infographic.svg)
· [PNG](../assets/architecture/rori-architecture-infographic.png)
· [Poster PDF](../assets/architecture/rori-architecture-infographic.pdf)
· [Eight-page A3 review packet](../assets/architecture/rori-architecture-review.pdf)

![Rori architecture atlas](../assets/architecture/rori-architecture-infographic-preview.png)

For the projects already created on the platform, see the
[eleven-project overview](../projects/README.md).

## Diagram approach

The atlas separates abstraction levels: a C4 system context, a container view,
the run's dynamic behavior, authority boundaries, conceptual data lineage,
collaborators and satellite products, and deployment configurations. Components
inside one process are identified as components rather than invented services.
Nodes identify responsibility and technology; relationships identify direction
and protocol. This follows the [C4 diagram hierarchy](https://c4model.com/diagrams),
[container guidance](https://c4model.com/diagrams/container) and
[notation guidance](https://c4model.com/diagrams/notation).

The outbox is described as an atomic state-and-intent commit followed by
retryable dispatch to an idempotent consumer. It is not a distributed transaction
and does not confer a universal exactly-once guarantee; see the
[AWS transactional outbox guidance](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html).

Green denotes implemented core behavior, grey external systems, blue durable
stores, and copper authority. Dashed boxes identify the defined cloud target;
they do not certify deployment. Dotted outlines group system/deployment
boundaries. Dashed arrows identify durable dispatch or polling. Color is paired
with type labels and line styles.

| View | Scope |
| --- | --- |
| [01 — System context](../assets/architecture/01-system-context.svg) | People, Rori, computers, Alien assistants and outside systems |
| [02 — Runtime containers](../assets/architecture/02-runtime-containers.svg) | Browser, CLI, console, Go API, Temporal, worker, PostgreSQL and Redis |
| [03 — Durable execution](../assets/architecture/03-durable-execution.svg) | Atomic intake, outbox dispatch, V3 delegations, specialist turns and finalization |
| [04 — Authority and tools](../assets/architecture/04-authority-and-tools.svg) | Identity, scope, grants, approvals, device execution, external actions and credentials |
| [05 — Data and components](../assets/architecture/05-data-and-components.svg) | Record lineage, application versus execution truth, and background components |
| [06 — Collaborators and applications](../assets/architecture/06-collaborators-and-applications.svg) | Scoped Alien protocol, reviewed handoffs and the nine satellite applications |
| [07 — Deployment](../assets/architecture/07-deployment.svg) | Root Compose topology and the separately defined GCP Terraform target |
| [08 — Architecture review](../assets/architecture/08-architecture-review.svg) | Invariants to preserve and engineering priorities inferred from the scan |

## Architectural assessment

Rori is a self-hosted control plane with a modular Go backend and separately
deployed API and worker processes. Both use the `rorid` executable. The Next.js
console is an authenticated experience and API-proxy boundary. Temporal
coordinates durable execution; workflow and activity code executes in workers.
PostgreSQL owns application facts; Redis coordinates transient admission and
concurrency. Resident agents and Alien assistants are independently scoped
execution clients.

This is not a collection of independent microservices for every feature.
Dispatcher, maintenance, scheduled admission and notification delivery run
inside the API process. Model Steward, run orchestration and device workflows
are registered with the Temporal worker. The vault is a server-side library
with local encryption or a KMS dependency, not a separate deployed vault server.

### Runtime responsibilities

| Element | Responsibility and boundary | Sources |
| --- | --- | --- |
| Console | Next.js 16 / React 19. Browser and `/mobile` UI; bearer credentials forwarded server-side. Local token-cookie and configured WorkOS AuthKit paths exist. | S02 |
| CLI / automation | `cmd/rori` and HTTP service clients submit and inspect durable work with bearer identity. | S01, S03 |
| API | Authentication, permission checks, organization context, request validation and typed repositories. Hosts the outbox dispatcher and maintenance loops. | S03, S07, S12 |
| Temporal | Execution history, task queues, durable waits, retries and cancellation. Workflow code runs in workers. | S04 |
| Worker | Deterministic workflow execution and I/O activities for model generation, specialist tools, review and finalization. | S04–S05 |
| PostgreSQL | Runs, jobs, outputs, evidence, approvals, action journal, checkpoints, attempts, audit and encrypted credentials. Forced RLS applies to private tenant tables; global identity/reference exceptions exist. | S06–S08 |
| Redis | Request rate limits, provider concurrency leases and circuit state. It is not the domain-record source of truth or the run outbox. | S01, S05, S12 |
| Credential service | Local AES-GCM or Cloud KMS envelope operations in trusted server processes. Clients receive metadata; trusted API operations can decrypt as well as the worker. | S08 |
| Resident computer | `cmd/rori-device`; local Ed25519 identity, signed pull/heartbeat/receipt protocol, grants, workspace checks and executable allowlist. | S09 |
| Alien assistants | Guest-scoped project tasks, runtime claims, leases, heartbeat, checkpoints, context versions, successor handover and reviewed handoffs. | S13 |
| External tools | Guarded web/GitHub reads; pinned MCP calls; optional AgentReconcile execution and verification of tickets/refunds. | S10–S11 |
| Operations | Model Steward, sentinel, quarantine, project scans, execution batches, notification and webhook delivery. These are components of the existing API/worker processes. | S12 |

### Run and recovery semantics

1. The API authenticates the caller, resolves the organization and validates the
   request and `Idempotency-Key`. The state layer freezes the run configuration
   and commits the run, event and pending start command in one transaction.
2. The API's dispatcher delivers the command to Temporal using a stable workflow
   ID, then acknowledges delivery in PostgreSQL. A delivery can be repeated;
   workflow identity makes repeating the start safe.
3. New resumable runs select `JarvisRunV3` when their frozen configuration has a
   specialist turn budget. V1 and V2 remain registered for compatibility; the
   legacy-specialist configuration can retain V2 for new runs.
4. `PrepareRunV2` prepares the run. `ManagerV3` generates executive steps.
   Delegations in one executive round execute concurrently; research and
   engineering delegations receive a separate critic job.
5. Specialists rebuild context from their assignment, latest checkpoint and
   later saved turns/tool outputs. Tool calls and provider generations have
   deterministic step identities; persisted results support redelivery and
   continuation. `submit_report` ends a specialist job.
6. Provider admission considers budgets, routes, concurrency and circuit state
   before requests. Exhaustion can park a step; a budget change or operator
   resume can allow it to continue. A failed specialist can be continued with
   `resume_job` without discarding saved progress.
7. Finalization persists the terminal run and answer. Clients poll saved run and
   ordered-event APIs; this diagram does not claim an SSE transport.

The important guarantee is durable, checkpointed progress with explicit effect
semantics. Activities may retry. A network response can be lost after an outside
system applied an action, so there is no blanket promise that every effect
executes or that all model calls are exactly once.

### Authority and external effects

| Path | Admission | Outcome |
| --- | --- | --- |
| Model generation | Frozen role/route and limits; persisted budget admission; provider concurrency/circuit checks | Saved generation/usage or failure/park |
| Saved records | Typed, organization-scoped repository operations | Bounded records; no arbitrary SQL tool |
| Web / GitHub | Read-only requests, bounded outputs, configured host policy and connection-time egress checks | Untrusted observations screened before model context |
| Device reads | Registered active device and explicit capability; workspace checks for files | Device job and signed receipt; normally no separate human approval |
| Device command | Exact immutable proposal and human approval; device capability and executable allowlist | Approved job or denial; command executor uses argument arrays rather than a shell |
| MCP tool | Enabled server, pinned contract and policy checks; default exact approval, unless an administrator explicitly configures that tool as `auto` | Journalled call; server response is `completed`, ambiguous execution is `unknown` |
| Ticket / refund | Optional AgentReconcile connector and exact approval | Reconciliation evidence can establish `verified`, `not_applied`, or unresolved outcome |
| Durable decision | Model can propose; authenticated authorized human adopts, rejects or supersedes | Accepted content is protected against mutation |

An external request is journalled before dispatch. The runtime refuses to
blindly repeat an ambiguous MCP effect. Reconcile operations use stable
operation identity and may be observed/reconciled again without creating a new
logical action. `completed` means a provider responded; `verified` means
provider evidence confirmed the effect. `unknown` needs operator investigation
and must not be reported as successful work.

Resident-agent commands run with the OS rights of the agent's user. Workspace
confinement and an executable allowlist are useful controls; they do not establish
a VM or container sandbox around every allowed program.

### Identity, tenancy and secrets

API authentication supports human sessions/tokens, narrowed service identity,
guest tokens and a separate signed device protocol. Permissions and scopes do
not widen a caller's organization role. Platform administration is separate from
organization administration. Device identity is possession of a registered key,
not remote runtime attestation.

Tenant-private repositories bind organization context and database RLS. Global
users, organizations and memberships, selected platform/authentication records,
and shared Radar reference data are deliberate exceptions. Cross-organization
project sharing returns a restricted read-only projection, not unrestricted
access to source rows or tasks. Production strict-tenancy mode rejects missing
organization context.

The older architecture text says only the worker can decrypt provider secrets.
The current API is also passed the vault service and decrypts for credential
tests and specific integrations; maintenance can use it too. The correct
boundary is trusted server-side purpose, not exclusive worker possession.
The atlas deliberately reflects this wider trust boundary. Installation-level
environment provider credentials also exist alongside organization vault
records, so organization-scoped encrypted storage is not the only deployment
credential path.

Audit events are append-only for the application role and protected by database
triggers. Device receipts have independent signatures. This is not a
cryptographically chained, signed application event log and does not establish
immunity to a privileged database administrator.

### Satellite applications

The repository has nine project applications in addition to the main console.
They use project-specific API namespaces and records; their existence is not
evidence that every application is provisioned or that every planned integration
is connected.

| Application | Source | Runtime / root Compose |
| --- | --- | --- |
| World Future Radar | `web/radar` | Next.js; included in root Compose |
| Fly-Brain NeuroAI | `web/fly-brain` | Node HTTP application; included in root Compose |
| CyberGuard | `web/cyberguard` | Node HTTP application; included in root Compose |
| Investment Lab | `web/investment-lab` | Next.js; separate deployment |
| Agent Plugin Studio | `web/plugin-studio` | React UI and Node server; separate deployment |
| IncomeManager | `web/income-manager` | Next.js; separate deployment |
| Citizen Scientist Lab | `web/scientist-lab` | Next.js; separate deployment/Compose file |
| Mobile App Studio | `web/mobile-studio` | Next.js; separate deployment |
| Telegram Inbox | `web/inbox` | Node HTTP application; separate deployment |

The phone workspace at `/mobile` is part of the main console. It is distinct
from the separate Mobile App Studio project.

### Deployment truth

Root `compose.yaml` defines **nine steady services**: console, Radar, CyberGuard,
Fly-Brain, PostgreSQL, Redis, Temporal, API and worker. The three initialization
services are Temporal schema, Temporal namespace and application migration.
PostgreSQL and Redis have no host port; console/project UIs, API and Temporal
default to loopback host bindings. TLS/reverse-proxy ingress is configured
outside this root Compose definition. Application and Temporal databases share
the local PostgreSQL server but have separate schemas/databases and ownership
responsibilities. The optional AgentReconcile project has its own deployment
definition and is not a default Rori Compose service.

The GCP Terraform target defines managed application services, continuous worker
pools, private networking, a load balancer with Cloud Armor, Cloud SQL HA/PITR and
cross-region recovery resources, Memorystore, KMS, Secret Manager and runtime
identities. Its Temporal endpoint and secret versions are configuration inputs.
Source definitions and local validation are not evidence of successful cloud
provisioning, WorkOS setup, recovery or failover.

## Recommendations from the scan

These are review recommendations, not newly implemented changes or measured
production incidents.

| Priority | Recommendation | Reason / verification |
| --- | --- | --- |
| 1 | Reconcile older architecture prose, artwork and module truth labels with V3, MCP calls, external actions, provider support and notifications. | The repository contains conflicting descriptions; documentation should share a maintained capability inventory. |
| 1 | Document API, worker and maintenance decrypt purposes and review permissions against those purposes. | The real secret trust boundary includes multiple server-side operations; exercise denied access for identities without each required purpose. |
| 1 | Make `completed`, `verified`, `not_applied`, `unknown` and denial visible through UI, events and operator recovery procedures. | An accepted response and a confirmed external effect have different evidence. Test a crash after dispatch but before result persistence. |
| 1 | Exercise restore and failover with recorded recovery objectives and evidence. | PostgreSQL application state and Temporal execution state must recover coherently; infrastructure configuration alone is insufficient. |
| 2 | Instrument outbox age, queue latency, activity retry rate, parked-step age and approval-wait age. | These reveal durable-work stalls more directly than process liveness. Define thresholds from measured workloads. |
| 2 | Keep privilege-bearing mutable policy checks distinct from frozen agent configuration. | New context must not silently rewrite work in flight; revocation/quarantine still needs to stop unsafe pending dispatch. |
| 2 | Assess OS isolation for broader command capabilities. | Resident-user rights and workspace checks do not constrain every side effect of an allowlisted executable. |
| 2 | Refresh the atlas when workflow, authority or deployment contracts change. | The generator and evidence map provide a reproducible, reviewable maintenance path. |

## Editable architecture definitions

These Mermaid definitions are complementary source views. The poster and its
individual SVGs are generated from explicit layout code to keep labels readable
and abstraction levels separate.

### Container relationships

```mermaid
flowchart LR
    B["Browser / mobile workspace"] -->|"HTTPS; HTTP-only session"| N
    C["CLI / service client"] -->|"Bearer identity"| A
    I["WorkOS"]
    P["LLM providers"]
    D["Resident computer"]
    E["Pinned MCP / optional AgentReconcile"]
    subgraph R["Rori software system"]
        N["Console: Next.js / React"] -->|"Server-side HTTP JSON /v1"| A
        A["API: Go; dispatcher + maintenance"] -->|"Start / cancel via outbox; gRPC"| T
        T["Temporal service: history and task queues"]
        W["Worker: Go workflows + I/O activities"] -->|"Poll / complete; gRPC"| T
        A -->|"SQL; domain transaction + outbox"| DB
        W -->|"SQL; checkpoints / results / journal"| DB
        T -->|"SQL; workflow history / visibility"| TD
        DB[("PostgreSQL: application database")]
        TD[("PostgreSQL: separate Temporal databases")]
        A -->|"Redis protocol; request limits"| Q
        W -->|"Redis protocol; leases and circuits"| Q
        Q[("Redis coordination state")]
    end
    N -->|"HTTPS; AuthKit"| I
    A -->|"HTTPS; identity verification / JWKS"| I
    W -->|"HTTPS; bounded provider request"| P
    W -->|"HTTPS; journalled action"| E
    D -->|"Signed outbound HTTPS; bounded console proxy to API"| N
```

### Run transaction and recovery

```mermaid
sequenceDiagram
    participant C as Client
    participant A as Go API
    participant DB as PostgreSQL
    participant O as Dispatcher inside API
    participant T as Temporal
    participant W as Go worker
    participant P as Model / tool provider
    C->>A: Submit objective + Idempotency-Key
    A->>DB: Atomic run + frozen config + event + start outbox
    DB-->>A: Commit
    A-->>C: 202 Accepted; durable run reference
    O->>DB: Read pending command
    O->>T: Start stable JarvisRunV3 workflow ID
    O->>DB: Acknowledge command delivery
    W->>T: Poll workflow / activity task queues
    W->>DB: Load frozen run; persist/fence step
    W->>DB: Admit model budget / reserve usage
    W->>P: Guarded request inside activity
    P-->>W: Result or ambiguous transport outcome
    W->>DB: Persist checkpoint, evidence and outcome
    W->>T: Complete activity; schedule next step or wait
    Note over W,DB: Specialist turns resume from saved state; effects follow their own journal semantics
    W->>DB: Finalize terminal run and answer
    C->>A: Poll run / ordered events
    A->>DB: Read organization-scoped state
    A-->>C: Persisted result
```

### External action state model

```mermaid
stateDiagram-v2
    [*] --> requested: Journal exact immutable request
    requested --> requested: Human approval pending
    requested --> denied: Deny or expire approval
    requested --> dispatching: Approval or allowed MCP auto policy; atomic claim
    dispatching --> completed: MCP returned a response
    dispatching --> verified: Reconcile verified provider effect
    dispatching --> not_applied: Reconcile established effect absent
    dispatching --> failed: Proven pre-send failure or explicit refusal
    dispatching --> unknown: Outcome cannot be established
    unknown --> [*]: Operator investigation; no blind retry
    completed --> [*]
    verified --> [*]
    not_applied --> [*]
    failed --> [*]
    denied --> [*]
```

## Evidence map

Identifiers in each infographic view point here. Links identify inspected
implementation locations; the atlas does not infer deployment state from them.

| ID | Implementation evidence |
| --- | --- |
| S01 | [Root Compose](../../compose.yaml), [Dockerfile](../../Dockerfile), [database initialization](../../deploy/init-db.sh) |
| S02 | [Console dependencies](../../web/package.json), [server API adapter](../../web/src/services/server-api.ts), [auth types](../../web/src/lib/auth.ts), [login handler](../../web/src/app/api/auth/login/route.ts), [console proxy](../../web/src/proxy.ts) |
| S03 | [Service assembly](../../cmd/rorid/service.go), [API routes and credential test](../../internal/api/server.go), [transactional run submission](../../internal/state/store.go), [CLI](../../cmd/rori) |
| S04 | [Workflow registration and dispatcher](../../internal/durable/dispatcher.go), [V3 workflow](../../internal/durable/workflow_v3.go), [workflow config](../../internal/durable/config.go), [activity interface](../../internal/durable/activities.go) |
| S05 | [Generation](../../internal/durable/generation.go), [specialist activities](../../internal/durable/specialist.go), [external effects](../../internal/durable/external.go), [Redis provider control](../../internal/providercontrol/redis.go) |
| S06 | [Run transactions](../../internal/state/store.go), [specialist persistence](../../internal/state/specialists.go), [action journal](../../internal/state/external_actions.go), [budgets](../../internal/state/budget.go), [migrations](../../internal/state/migrations) |
| S07 | [Organization context](../../internal/state/tenancy.go), [authentication](../../internal/state/auth.go), [platform APIs](../../internal/api/platform_tenancy.go), [tenant behavior](../tenancy.md) |
| S08 | [Local encryption](../../internal/vault/cipher.go), [KMS](../../internal/vault/kms.go), [provider factory](../../cmd/rorid/provider_factory.go), [API vault access](../../internal/api/server.go), [notification secret access](../../internal/api/notification_channels.go) |
| S09 | [Device entry point](../../cmd/rori-device/main.go), [executor](../../internal/device/executor.go), [protocol](../../internal/device/protocol.go), [signature authentication](../../internal/device/httpauth.go), [device workflows](../../internal/durable/device_workflow.go) |
| S10 | [Specialist tool contracts](../../internal/agents/specialist_tools.go), [worker external-tool setup](../../cmd/rorid/external_tools.go), [MCP](../../internal/mcp), [egress](../../internal/egress), [web reads](../../internal/webread), [GitHub reads](../../internal/githubread) |
| S11 | [Reconcile connector](../../internal/reconcile/reconcile.go), [external-action dispatch](../../internal/durable/external.go), [AgentReconcile deployment](../../agentreconcile/compose.yaml), [AgentReconcile project](../../agentreconcile/README.md) |
| S12 | [Model Steward](../../internal/steward), [steward workflow](../../internal/durable/steward.go), [sentinel](../../internal/sentinel), [maintenance](../../internal/maintenance/maintenance.go), [notification sender](../../internal/notify), [execution admission](../../internal/api/execution_batches.go) |
| S13 | [Alien runtime repository](../../internal/state/alien_runtime.go), [fallbacks](../../internal/state/alien_runtime_fallback.go), [project context](../../internal/state/alien_project_context.go), [Alien APIs](../../internal/api/alien_agents.go), [Alien protocol documentation](../alien-agents.md) |
| S14 | [Web applications](../../web), [module truth registry](../../web/src/config/module-status.ts), [portfolio campaign](../portfolio-production-readiness.md) |
| S15 | [Terraform topology](../../deploy/terraform/main.tf), [hardening and DR](../../deploy/terraform/hardening.tf), [ingress](../../deploy/terraform/load_balancer.tf), [deployment scope](../../deploy/terraform/README.md) |

## Regeneration and verification

```sh
python3 scripts/generate_rori_architecture_infographic.py
node scripts/render_rori_architecture_infographic.mjs
```

The generator uses only Python's standard library. Raster/PDF export uses the
repository's existing `web/node_modules` Playwright and Sharp installations and
a Playwright Chromium browser. No network assets or fonts are needed.

The renderer checks SVG text against the canvas and each node before exporting,
then generates the full-resolution PNG, preview, vector poster PDF and focused
A3 review packet. [The manifest](../assets/architecture/manifest.json) records
view dimensions and source revision;
[validation.json](../assets/architecture/validation.json) records geometry
checks. Visual inspection complements these checks for connector direction,
label placement and semantic boundaries.

When updating the architecture, review the evidence first, update the source
revision/date and affected views, regenerate, inspect the rendered output and
recheck the PDF page count. These checks validate the deliverables; application
integration, security, load and disaster-recovery tests are separate work.
