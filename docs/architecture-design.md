# Rori architecture design overview

## Design intent

Rori is a durable control plane for autonomous work. It separates reasoning
from authority, user intent from execution, workflow scheduling from application
truth, and central orchestration from actions performed on registered computers.

The governing rule is:

> An agent may reason freely, but it cannot exercise authority it was never granted.

This document describes both the operational architecture in the repository and
the planned architecture required for the broader Mission Control product. A
box marked **Operational** has a live backend path. **Demonstration** means the
screen presents representative static data. **Planned** means the component or
service does not yet exist.

## Product mind map

```mermaid
mindmap
  root((Rori))
    Work
      Projects
      Objectives
      Tasks and subtasks
      Missions
      Results and artifacts
    Agent runtime
      Executive
      Research specialist
      Engineering specialist
      Critic
      Bounded memory tools
    Authority
      Users and roles
      Agent identity
      Capabilities
      Policies
      Exact-action approvals
      Delegation
    Trust
      Evidence
      Provenance
      Decisions
      Contradictions
      Decision certificates
    Security
      Credential vault
      Device identity
      Quarantine
      Memory firewall
      Threats and incidents
      Supply chain
    Execution
      Temporal workflows
      Model providers
      Computer agents
      MCP and tools
      External APIs
    Operations
      Audit events
      Traces and replay
      Cost and budgets
      Backups and recovery
      Tests and reports
    Coordination
      Agent network
      Swarm detection
      Social graph
      Trusted coordination fabric
```

## Logical architecture

```mermaid
flowchart TB
  subgraph Channels[Experience and client channels]
    Browser[Browser console]
    CLI[Go CLI]
    Device[Resident computer agent]
  end

  subgraph Edge[Session and protocol boundary]
    Next[Next.js server and authenticated proxy]
    Signed[Signed device protocol]
  end

  subgraph Control[Go control plane]
    API[HTTP API and role authorization]
    Intake[Projects and work intake]
    Governance[Decisions, approvals and capabilities]
    Audit[Events and transactional outboxes]
  end

  subgraph Durable[Durable orchestration]
    Dispatcher[Outbox dispatcher and reconciler]
    Temporal[Temporal server]
    RunWF[JarvisRunV1 compatibility + organization-aware V2]
    DeviceWF[DeviceJob V1 compatibility + organization-aware V2]
  end

  subgraph Runtime[Agent execution plane]
    Worker[Go worker]
    Executive[Executive manager]
    Specialists[Research and engineering specialists]
    Critic[Automatic critic]
    Provider[OpenAI, Anthropic, Gemini and compatible adapters]
  end

  subgraph Data[Persistent data plane]
    PG[(PostgreSQL application database)]
    TDB[(Temporal and visibility databases)]
    Vault[Encrypted provider credential records]
  end

  Browser --> Next --> API
  CLI --> API
  Device --> Signed --> API
  API --> Intake
  API --> Governance
  Intake --> PG
  Governance --> PG
  Audit --> PG
  API --> Audit
  Dispatcher --> PG
  Dispatcher --> Temporal
  Temporal --> RunWF --> Worker
  Temporal --> DeviceWF --> Worker
  Worker --> Executive --> Specialists --> Critic
  Worker --> Provider
  Worker --> PG
  Temporal --> TDB
  Vault --> PG
  Worker --> Vault
```

## Operational components

| Layer | Component | Responsibility | Status |
| --- | --- | --- | --- |
| Experience | Next.js console | Authenticated operator interface and server-side API proxy | Operational |
| Experience | Go CLI | Sessions, submissions, polling, cancellation and record inspection | Operational |
| Control | Go API | Authentication, authorization, validation and transactional repositories | Operational |
| Control | Work intake | Projects, immutable tasks, subtasks and supplied inputs | Operational |
| Control | Credential vault | AES-256-GCM provider-secret storage | Operational |
| Orchestration | Temporal | Durable run and device-job scheduling, retries and cancellation | Operational |
| Runtime | Executive and specialists | Bounded delegation, strict reports and automatic critique | Operational |
| Runtime | OpenAI adapter | Responses API model execution using OpenAI or Codex credentials | Operational |
| Runtime | Provider routing | Anthropic and Gemini specialist execution; OpenRouter-compatible routing | Operational |
| Runtime | Local-model adapter | Self-hosted model execution behind the provider contract | Planned |
| Data | PostgreSQL | Application truth, checkpoints, events, outboxes and encrypted secrets | Operational |
| Devices | Computer agent | Signed outbound polling and bounded local capabilities | Operational |
| Governance | Device command approval | Exact immutable proposal approval for `command.run` | Operational |
| Governance | Generic policy engine | Versioned policy evaluation for every external effect | Planned |
| Trust | Evidence, decisions, provenance and Agent Court | Evidence lineage, decision authority, and human rulings on critic verdicts | Operational |
| Security | Sentinel, incidents, quarantine, memory firewall, egress allowlist | Rule-based detection, enforced containment, and tool-output screening | Operational |
| Testing | Chaos drills, red team, digital twin, simulations | Bounded live fault injection and adversarial runs; invariant checks and what-if replanning | Operational / derived |

## Durable work sequence

```mermaid
sequenceDiagram
  participant U as Operator
  participant N as Next.js console
  participant A as Go API
  participant P as PostgreSQL
  participant D as Outbox dispatcher
  participant T as Temporal
  participant W as Go worker
  participant M as Model provider

  U->>N: Save task brief
  N->>A: POST /v1/work-items
  A->>P: Commit immutable brief and event
  U->>N: Launch task
  N->>A: POST /v1/runs with work_id
  A->>P: Commit session, run, event and start outbox
  A-->>N: 202 durable run ID
  D->>P: Read pending command
  D->>T: Start stable workflow ID
  T->>W: Prepare and execute activity
  W->>P: Save request and attempt checkpoint
  W->>M: Model request
  M-->>W: Response and reasoning items
  W->>P: Save response before acknowledging activity
  T->>W: Specialist and critic activities
  W->>P: Commit results, evidence and artifacts
  T->>W: Finalization activity
  W->>P: Commit answer and terminal event
  N->>A: Poll run and events
  A-->>N: Completed reviewed result
```

## Authority decision path

```mermaid
flowchart LR
  Intent[Requested action] --> Identity[Resolve human, agent or device identity]
  Identity --> Capability[Check assigned capability]
  Capability --> Policy[Evaluate enforced policy]
  Policy -->|allow| Execute[Execute bounded operation]
  Policy -->|approval required| Proposal[Persist exact immutable proposal]
  Policy -->|deny| Denied[Record denial]
  Proposal --> Human[Authenticated human decision]
  Human -->|approve exact payload| Execute
  Human -->|deny| Denied
  Execute --> Receipt[Persist result, evidence, event or signed receipt]
```

The complete generic path is the target. The implementation currently enforces
roles, device capability checks, workspace confinement, executable allowlists,
human decision authority, and the `POL-DEVICE-COMMAND-01` approval policy.

## Persistence architecture

```mermaid
flowchart TB
  subgraph AppDB[Application database — source of truth]
    Identity[Users, token hashes, devices]
    Work[Projects, objectives, work items]
    Conversation[Sessions, runs, messages]
    Execution[Jobs, generations, attempts, results]
    Knowledge[Evidence, artifacts, decisions]
    Reliability[Events and outboxes]
    Secrets[Encrypted provider credentials]
  end
  subgraph TemporalDB[Temporal databases — execution history]
    History[Workflow histories]
    Visibility[Visibility records]
  end
  Master[Vault master key file / future KMS] -. decrypts .-> Secrets
  DeviceKey[Device private key on each computer] -. signs .-> Identity
  Backup[PostgreSQL backup] --> AppDB
```

The vault master key is deliberately outside PostgreSQL. Personal tokens and
device enrollment codes are stored as hashes. Device private keys stay on their
computers; the database stores only public identity material.

## Current deployment

```mermaid
flowchart TB
  subgraph Host[One operator-controlled host]
    subgraph Loopback[Loopback published ports]
      Console[Console :3000]
      API[API :8080]
      Temporal[Temporal :7233]
    end
    subgraph Private[Private Compose network]
      Worker[Worker]
      PG[(PostgreSQL + named volume)]
      Init[Schema, namespace and migration jobs]
    end
    Secret[Local vault key / production KMS envelope]
  end
  Browser --> Console --> API
  API --> PG
  API --> Temporal
  Temporal --> Worker --> PG
  Secret --> API
  Secret --> Worker
  Worker --> OpenAI[OpenAI Responses API]
  Remote[Remote computer agent] -->|Outbound signed HTTPS through private access| Console
```

This topology is designed for a private local alpha or single-organization
pilot. PostgreSQL and Temporal are not exposed publicly.

The rendered [scalable deployment path](/architecture/11-scalable-deployment-path.svg)
defines four extension stages and measurable triggers while preserving the
public control domain, organization identifiers, device keys, container images,
and external backups.

## Target cloud architecture

```mermaid
flowchart TB
  Users[Operators and administrators] --> Edge[HTTPS load balancer + WAF]
  Devices[Registered computer agents] --> Edge
  Edge --> OIDC[OIDC identity and MFA]
  Edge --> Console[Stateless Next.js console]
  Console --> API[Replicated Go API]
  API --> Policy[Versioned policy and authority service]
  API --> SQL[(Managed PostgreSQL HA)]
  API --> Temporal[Temporal Cloud or HA cluster]
  Temporal --> Workers[Autoscaled capability workers]
  Workers --> Models[Provider routing layer]
  Workers --> Tools[Sandboxed tool gateway]
  Workers --> Objects[(Encrypted object storage)]
  Workers --> Vector[(Hybrid vector retrieval)]
  Secrets[KMS + Secret Manager] --> API
  Secrets --> Workers
  API --> Telemetry[OpenTelemetry, logs and alerts]
  Workers --> Telemetry
  SQL --> Backup[Automated backups and cross-region recovery]
  Audit[Signed audit receipt chain] --> Objects
  API --> Audit
```

Required controls before this target is production-ready include tenant
isolation, enterprise identity, managed keys, generic deny-precedence policy,
rate limiting, signed images, supply-chain scanning, measured recovery
objectives, penetration testing, and live security detection services.

## Trust boundaries

1. **Browser boundary:** the bearer token is held in an HTTP-only,
   SameSite=Strict cookie and forwarded only by server-side Next.js routes.
2. **API boundary:** every non-device operation is authenticated, role checked,
   size limited and strictly decoded.
3. **Workflow boundary:** Temporal workflow code is deterministic; database,
   provider, randomness and network effects run in activities.
4. **Provider boundary:** only the worker can decrypt provider credentials. Model
   output does not grant authority.
5. **Computer boundary:** a computer agent owns its Ed25519 private key and uses
   outbound signed requests. It receives no database, Temporal or provider key.
6. **Data boundary:** PostgreSQL is application truth; Temporal is execution
   history; logs are diagnostics.
7. **Human authority boundary:** models may propose decisions. Only authenticated
   user operations may adopt them or approve elevated actions.

## Failure and recovery model

- API submission and its Temporal outbox command commit in one transaction.
- Stable workflow and operation identifiers make repeated delivery idempotent.
- Successful model responses are checkpointed before activity acknowledgement.
- Worker, API, Temporal and PostgreSQL restarts preserve active work.
- Closing a browser detaches from a run; it never implies cancellation.
- Explicit cancellation is itself a durable outbox operation.
- Finite executive, job, tool and attempt budgets bound active execution.

## Repository map

| Area | Location |
| --- | --- |
| API and authorization | `internal/api` |
| PostgreSQL state and migrations | `internal/state` |
| Temporal workflows and activities | `internal/durable` |
| Agent prompts and schemas | `internal/agents` |
| Model provider adapter | `internal/provider/openai` |
| Credential encryption | `internal/vault` |
| Computer-agent protocol and execution | `internal/device`, `cmd/jarvis-device` |
| Web control plane | `web/src/app`, `web/src/features` |
| Typed client adapters | `web/src/services` |
| Deployment | `compose.yaml`, `deploy` |
| Verification and reports | `scripts`, `web/tests`, `artifacts/test-reports` |

## Architecture evolution

1. **Current durable foundation:** work intake, PostgreSQL, Temporal, encrypted
   vault, users, device agents, decisions and one exact command approval.
2. **Project memory:** ingestion, object storage, hybrid retrieval and source
   provenance.
3. **Tool gateway:** web, GitHub, MCP, sandboxed code and typed external APIs.
4. **Trust and governance:** versioned policies, effective authority, generic
   approvals, budgets and signed receipts.
5. **Epistemic and security engines:** claim graph, verification, memory firewall,
   incidents and forensics.
6. **Cloud and organization:** managed services, OIDC, tenant isolation,
   dynamic workers and trusted coordination.
7. **Objective ownership:** multi-day planning, monitoring, briefings and
   evidence-backed decision packages.

The detailed implementation status and release gates are maintained in
`docs/delivery-scope.md`.
