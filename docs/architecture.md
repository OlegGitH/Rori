# Architecture

Rori has a Go backend, a Next.js console and an optional agent on each computer it
may use. One rule shapes the design:

> An agent may reason freely, but it cannot use authority it was never granted.

## Components

```mermaid
flowchart LR
    Browser -->|session cookie| Console[Next.js console]
    CLI[rori CLI] -->|token| API[Go API]
    Alien[Alien agent] -->|scoped guest token| API
    Console -->|token, server side| API
    API --> DB[(PostgreSQL)]
    API --> Redis[(Redis)]
    API -->|outbox| Temporal
    Temporal --> Worker[Go worker]
    Worker --> DB
    Worker --> Redis
    Worker --> Provider[Model providers]
    Device[Computer agent] -->|signed HTTPS| Console
```

| Component | Responsibility |
| --- | --- |
| Console | User interface, session cookies, server-side proxy to the API |
| API (`rorid api`) | Authentication, roles, validation, transactions, outbox dispatch, background checks |
| Worker (`rorid worker`) | Workflows, model calls, tools, final answers |
| PostgreSQL | Everything the application knows, with encrypted provider keys |
| Temporal | Workflow history, retries, timers, cancellation |
| Redis | Rate limits, provider concurrency leases, circuit-breaker state |
| Computer agent (`rori-device`) | File reads and approved commands on one computer |

The API and the worker can both open the credential vault: the worker to call models,
the API to test a key and to send notifications. Browsers, the CLI and computer agents
never receive a provider key.

## PostgreSQL and Temporal

PostgreSQL is the source of truth for users, runs, jobs, results, approvals and
receipts. Temporal only knows what still has to run.

The **transactional outbox** connects them. The API saves a run and a "start this
workflow" row in one transaction. A dispatcher then delivers the row to Temporal,
with the run's stable workflow ID. If Temporal is down, the row waits. If the row is
delivered twice, Temporal starts only one workflow.

Workflow code is deterministic. Database access, HTTP calls, time and randomness are
in activities or in the API.

## Trust boundaries

- **Browser.** The session is an HTTP-only cookie. The console's server adds the token
  when it calls the API, so page scripts cannot read it.
- **API.** Every route except health checks, device enrollment, signed webhooks and
  the site policy (one flag that says whether a project's website asks for sign-in)
  needs an identity. Input with unknown JSON fields is refused.
- **Organization.** Each transaction sets the current organization. PostgreSQL
  row-level security, forced also for the table owner, filters every private table.
- **Model.** Model output is a request. Tools check it and may refuse it or wait for
  a person.
- **Computer.** The agent holds its own key and its own command allowlist. The server
  cannot extend that list.

## Records

Every record has an opaque ID. Many also have a readable reference:

| Prefix | Record | Prefix | Record |
| --- | --- | --- | --- |
| `PRJ-` | Project | `APR-` | Approval |
| `OBJ-` | Objective | `DEV-` | Computer |
| `JOB-` | Specialist job | `DJB-` | Computer job |
| `ADR-` | Decision | `ENR-` | Enrollment |

```mermaid
erDiagram
    PROJECT ||--o{ OBJECTIVE : contains
    PROJECT ||--o{ RUN : scopes
    SESSION ||--o{ RUN : contains
    RUN ||--o{ JOB : delegates
    JOB ||--o| RESULT : produces
    RESULT ||--o{ EVIDENCE : supports
    DECISION }o--o{ EVIDENCE : cites
    APPROVAL }o--o| DEVICE_JOB : authorizes
    DEVICE ||--o{ DEVICE_JOB : executes
    DEVICE_JOB ||--o| DEVICE_RECEIPT : proves
```

A session is a conversation and has at most one active run.

### States

| Record | States |
| --- | --- |
| Run | `queued`, `running`, `waiting_provider`, `cancel_requested`, then `completed`, `failed` or `canceled` |
| Decision | `proposed`, then `accepted` or `rejected`; an accepted one can become `superseded` |
| Approval | `pending`, then `approved` or `denied` |
| Computer | `pending`, `active`, `suspended`; `revoked` is final |
| Computer job | `queued`, `dispatched`, `running`, `cancel_requested`, then `completed`, `failed` or `canceled` |

### Evidence

| Type | Meaning |
| --- | --- |
| `supplied` | Text that was part of the assignment |
| `unverified_model_knowledge` | A claim made by a model |
| `provider_retrieved_unverified` | A source found by a provider's own search |
| `tool_observed` | A saved tool result, such as a page read or a command receipt |

None of these means that a claim is true.

### Rules the database enforces

- A run and its start command commit together. So do an approval and the computer job
  it creates.
- A proposal and its hash cannot change after they are saved.
- An idempotency key cannot be reused with different content.
- Events cannot be updated or deleted by the application's database role.

## Code layout

```text
cmd/rorid                 API, worker, migrations, health check
cmd/rori                  terminal client
cmd/rori-device           computer agent
cmd/rori-connector        supervisor for signed-in coding CLIs
internal/agents           role instructions, tool and report schemas
internal/api              HTTP API and role checks
internal/device           signed protocol and command executor
internal/durable          workflows, activities, dispatcher
internal/egress           outbound HTTP rules
internal/provider         model provider adapters
internal/state            repositories and migrations
internal/vault            credential encryption
web/src                   console
deploy                    database and Temporal setup, Terraform
```

Migrations are embedded in `rorid` and applied by `rorid migrate`. Requests never
change the schema.

## Deployment

Docker Compose on one host is the supported setup. `deploy/terraform` describes a
managed Google Cloud deployment. It has not been proven in production; treat it as a
starting point.

## Limits of the design

- One fixed command policy, with no general policy engine.
- Three fixed roles, with no permissions per project.
- No OpenTelemetry export. Traces are built from saved events.
- No streaming: the console and the CLI poll.
- Independent checking of evidence is not built.
