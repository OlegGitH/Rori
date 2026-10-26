# Domain and data model

## Identifier model

Every record has an opaque internal ID. Operator-facing records also receive a
generated reference where useful:

| Prefix | Record |
| --- | --- |
| `PRJ-` | Project |
| `OBJ-` | Objective |
| `JOB-` | Specialist job |
| `ADR-` | Decision |
| `DEV-` | Computer identity |
| `DJB-` | Device job |
| `ENR-` | Device enrollment |
| `APR-` | Approval |

APIs accept an opaque ID or readable reference for supported resources. Internal
relationships always store the opaque ID.

Device receipts currently use opaque IDs only.

## Record groups

### Identity and ownership

- `users`: local identities and role/status metadata.
- `user_tokens`: hashed personal tokens, expiration, revocation, and last use.
- `projects`: durable work containers owned by a user, with a persisted dashboard
  type used to select a general, software-delivery, research, security-operations,
  or operations command-center template.
- `objectives`: measurable outcomes optionally associated with a project.

Every customer-owned record is scoped to one organization and protected by
forced PostgreSQL RLS. `owner_id` records actor provenance inside that boundary;
organization membership and role determine access.

### Conversation

- `sessions`: durable conversation containers.
- `runs`: one submitted user request and its frozen execution configuration.
- `messages`: successful user and assistant turns.

A session can have only one active run. A partial unique index covers `queued`,
`running`, and `cancel_requested` runs. Failed and canceled work remains in the
run history but is not committed as a successful conversation turn.

### Execution

- `jobs`: bounded research, engineering, or critic assignments.
- `generations`: stable model steps and their full request/response checkpoints.
- `job_attempts`: individual provider-call attempts and token usage.
- `tool_outputs`: compact replayable outputs returned to the executive.
- `results`: validated specialist reports.
- `evidence`: supplied context or unverified model knowledge.
- `artifacts`: generated reports and final answers.

### Knowledge and authority

- `decisions`: recommendations with explicit adoption status.
- `decision_results` and `decision_evidence`: supporting record links.
- `approvals`: immutable elevated-action proposals and explicit dispositions.

### Reliability and audit

- `events`: append-only audit and execution events.
- `outbox`: pending Temporal start/cancel commands for conversational runs.
- `device_outbox`: pending Temporal start/cancel commands for device jobs.

### Devices

- `devices`: registered Ed25519 identities, capabilities, health, and transfer counters.
- `device_enrollments`: single-use, expiring provisioning grants.
- `device_auth_nonces`: replay protection for signed requests.
- `device_jobs`: durable actions assigned to one computer.
- `device_receipts`: signed action outcomes.

### Provider vault

- `provider_credentials`: encrypted provider secrets and non-secret metadata.

The secret, encryption nonce, and ciphertext are excluded from list/read
projections.

## Repository boundaries

Mutations use domain-specific contracts. Projects and objectives have separate
create/update inputs; work, decisions, approvals, runs, generations, jobs,
tools, and device jobs expose typed operations for their allowed transitions.
There is no table-name-based write method.

Temporal activities receive an interface containing only the execution and
knowledge operations they use. They cannot select a table dynamically. The
resource-style `GET` and list implementation remains behind the compatible
`/v1` read routes, where the resource allowlist and forced RLS still apply.
Every repository transaction sets `jarvis.organization_id` from the
authenticated principal or the organization carried in a V2 workflow input.

## Core relationships

```mermaid
erDiagram
    USER ||--o{ SESSION : owns
    USER ||--o{ PROJECT : owns
    PROJECT ||--o{ OBJECTIVE : contains
    SESSION ||--o{ RUN : contains
    PROJECT ||--o{ RUN : scopes
    OBJECTIVE ||--o{ RUN : scopes
    RUN ||--o{ MESSAGE : commits
    RUN ||--o{ JOB : delegates
    JOB ||--o| RESULT : produces
    RESULT ||--o{ EVIDENCE : supports
    RUN ||--o{ ARTIFACT : generates
    DECISION }o--o{ EVIDENCE : cites
    DECISION }o--o{ RESULT : cites
    DEVICE ||--o{ DEVICE_JOB : executes
    DEVICE_JOB ||--o| DEVICE_RECEIPT : proves
    APPROVAL }o--o| DEVICE_JOB : authorizes
```

## State machines

### Run

```text
queued → running → completed
              ├→ failed
              └→ cancel_requested → canceled
queued ───────────────────────────→ canceled
```

Terminal states are `completed`, `failed`, and `canceled`.

### Job

```text
queued → running → completed
              ├→ failed
              └→ canceled
```

### Generation

```text
pending → completed
       └→ failed
```

A pending generation can contain interrupted or failed attempts. A successful
response is immutable and reused during activity retry.

### Decision

```text
proposed → accepted
         ├→ rejected
         └→ superseded
```

Only an authenticated user operation can accept, reject, or supersede a
decision. Accepted content cannot be edited. A revision is a new proposal linked
through `supersedes_id`.

### Approval

```text
pending → approved
        └→ denied
```

The proposal fields, proposal hash, operation key, resource, and policy are
immutable. An approved command proposal is linked to the device job created from
that exact payload.

### Device identity

```text
pending → active ↔ suspended
   └──────────────→ revoked
```

`revoked` is terminal.

### Device job

```text
queued → dispatched → running → completed
                    │       ├→ failed
                    │       └→ cancel_requested → canceled
                    └────────────────────────────→ canceled
```

## Transactional invariants

- Run creation and its start outbox command commit together.
- Run cancellation and its cancel outbox command commit together.
- State transitions and their events commit together.
- A job cannot appear completed without its result, evidence, artifact, and
  completion event.
- A final answer artifact and successful messages are written during durable
  finalization.
- Device completion requires a valid signed receipt.
- Approval and approved device-job creation commit in one transaction.
- Idempotency keys reject reuse with changed content.
- Events are protected by a database trigger and application-role grants.

## Evidence meaning

The current evidence types are deliberately narrow:

- `supplied`: material included in the assignment context.
- `unverified_model_knowledge`: claims emitted by a model.

The current release has no live web retrieval, document ingestion, or independent
source verification. `unverified_model_knowledge` must not be presented as
verified evidence.

## Schema ownership

Goose migrations are embedded under `internal/state/migrations`. The dedicated
`jarvisd migrate` command applies them. API requests and workers never modify
schema implicitly.
