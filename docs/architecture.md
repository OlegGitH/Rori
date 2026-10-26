# Architecture

## Purpose

Rori is an always-on Go backend and Next.js console for durable agent work.
PostgreSQL is the application source of truth. Temporal stores workflow history
and schedules retryable execution. A separate resident computer agent can run a
small set of explicitly granted actions through signed outbound HTTPS requests.

The central authority rule is:

> An agent may reason freely, but it cannot exercise authority it was never granted.

## Full architecture diagram

The diagram below follows a request from a person, service client, or registered
computer through identity, tenant isolation, authority, durable state, Temporal
execution, model providers, evidence, audit, and recovery. Its status badges
separate operational behavior, mixed implementations, and planned gates. Open it
directly to zoom or download the vector image.

[![Full Rori system architecture](/architecture/jarvis-full-architecture.svg)](/architecture/jarvis-full-architecture.svg)

[Download the 3200 × 2200 PNG](/architecture/jarvis-full-architecture.png)

The deployment map shows how the same containers and permanent control domain
can grow from a low-cost single VPS into separated compute and data services,
then into a high-availability private SaaS.

[![Rori scalable deployment path](/architecture/11-scalable-deployment-path.svg)](/architecture/11-scalable-deployment-path.svg)

The [rendered architecture gallery](/architecture) includes this diagram and
the supporting system, execution, authority, persistence, and trust maps.

## Runtime components

| Component | Responsibility | Credentials |
| --- | --- | --- |
| Next.js console | WorkOS session, server-side API proxy, operator interface | AuthKit HTTP-only session |
| Go API | JWT/token authorization, organization-scoped repositories, outbox dispatcher | Application database role, Temporal client, Redis, WorkOS, KMS |
| Go worker | Temporal activities, provider leases, model calls, durable finalization | Application database role, Temporal client, Redis, provider credentials, KMS |
| PostgreSQL | Application records, checkpoints, events, outboxes, encrypted credentials | Private Compose network only |
| Temporal | Workflow history, retry scheduling, cancellation, recovery | Private network; loopback host binding by default |
| Redis | Distributed request limits, provider concurrency leases, circuit state | Private network only |
| Computer agent | Workspace actions and allowlisted command execution | Local Ed25519 private key; no database, Temporal, or model key |
| Browser/CLI | Submit and inspect work | WorkOS session or organization-scoped personal token |

```mermaid
flowchart LR
    Browser[Browser] -->|WorkOS HTTP-only session| Console[Next.js console]
    CLI[Go CLI] -->|Bearer token| API[Go API]
    Console -->|Bearer token, server-side| API
    API --> DB[(PostgreSQL)]
    API --> Redis[(Redis)]
    API -->|outbox dispatcher| Temporal[Temporal]
    Temporal --> Worker[Go worker]
    Worker --> DB
    Worker --> Redis
    Worker --> Provider[Model provider]
    Device[Computer agent] -->|signed outbound HTTPS| Console
    Console -->|bounded device proxy| API
    API --> DB
```

## Deployment topology

The default Compose deployment runs eight long-lived services and three one-shot
initialization services:

- `postgres`
- `redis`
- `temporal`
- `api`
- `worker`
- `console`
- `radar`
- `fly-brain`
- `temporal-schema` initializes Temporal databases.
- `temporal-namespace` creates the `jarvis` namespace.
- `migrate` applies embedded Goose migrations and database grants.

Only the browser applications, API, and Temporal frontend bind host ports. Their default
bindings are loopback:

| Service | Binding |
| --- | --- |
| Console | `127.0.0.1:3000` |
| World Future Radar | `127.0.0.1:3100` |
| API | `127.0.0.1:8080` |
| Temporal frontend | `127.0.0.1:7233` |
| PostgreSQL | No host port |

Remote browser and computer-agent access uses one authenticated HTTPS control
domain through Caddy on the VPS path or a managed load balancer at scale. A VPN
such as Tailscale may additionally restrict a private deployment. The database,
Redis, and Temporal services remain private.

The SaaS target under `deploy/terraform` deploys API, console, Radar, and
Fly-Brain to Cloud Run, two continuous workers to a Cloud Run worker pool,
PostgreSQL to Cloud SQL HA with PITR and a cross-region replica, and Redis to HA
Memorystore. A global HTTPS load balancer and Cloud Armor are the only public
ingress. Primary services run in `europe-west1`; standby revisions are
pre-provisioned in `europe-west4`.

## Trust boundaries

### Browser boundary

The browser never receives a long-lived personal token through JavaScript.
AuthKit keeps the WorkOS session in an HTTP-only cookie. Each Next.js route
handler obtains a short-lived access token server-side and forwards it to the Go
API.

### API boundary

All non-health and non-device-protocol routes require a bearer identity. The API
performs role authorization, strict JSON decoding, size checks, reference
resolution, and transactional writes.

### Workflow boundary

Temporal workflow code performs deterministic orchestration only. HTTP calls,
database operations, time-sensitive decisions, randomness, and provider calls
run in activities or the API process.

### Provider boundary

Only the worker can decrypt or receive model-provider credentials. The browser,
CLI, API responses, and computer agents receive credential metadata only.

### Computer boundary

Each computer agent owns an Ed25519 key generated on that computer. It opens an
outbound connection, signs requests and receipts, and accepts only its granted
capabilities. File operations are confined to its configured workspace.

## Application truth and workflow truth

PostgreSQL and Temporal have different responsibilities:

- PostgreSQL answers what the application knows: users, sessions, runs, jobs,
  results, events, decisions, approvals, and device receipts.
- Temporal answers what execution remains scheduled or retryable.
- JSON logs are diagnostics and are not authoritative.

The outbox bridges these systems. Application state and a pending Temporal
command are committed together. A dispatcher retries delivery using stable
workflow IDs, preventing duplicate workflows.

## Repository layout

```text
cmd/jarvis/                 Terminal API client
cmd/jarvisd/                API, worker, migration, and health process
cmd/jarvis-device/          Resident computer agent
internal/agents/            Prompts and strict model schemas
internal/api/               HTTP API and role authorization
internal/device/            Signed protocol, executor, and resident worker
internal/durable/           Temporal workflows, activities, and dispatchers
internal/state/             PostgreSQL repositories and migrations
internal/provider/openai/   Responses API adapter
internal/providercontrol/   Redis concurrency leases and circuit breaker
internal/ratelimit/         Distributed identity-aware request limits
internal/vault/             Local AES-GCM and production Cloud KMS envelopes
web/src/app/                Next.js App Router routes
web/src/features/           Console modules
web/src/services/           Typed browser/server adapters
deploy/                     PostgreSQL and Temporal initialization
scripts/                    Setup, diagnostics, backup, testing, and reports
```

`internal/orchestration` retains the original process-local agent runtime for
compatibility and credential-free delegation tests. Production API submissions
use `internal/durable` and `JarvisRunV2`. V1 remains registered for executions
created before the organization migration.

## Organization isolation

The application now has organization memberships, organization-bound personal
and service tokens, tenant-aware repositories, composite tenant relationships,
and forced PostgreSQL row-level security for private records. New Temporal run
and device workflows carry the organization ID in immutable v2 inputs. A
bootstrap organization owns records created before tenant migration.

The database and authentication controls have local integration tests, including
a two-organization isolation check. The GCP deployment and WorkOS tenant have
not been provisioned here, so external identity behavior, Cloud SQL recovery,
and regional isolation still need staging evidence.

## Current architectural limits

- One enforced action policy for `command.run`.
- No general web, GitHub, MCP, or code-execution gateway for central agents.
- No live OpenTelemetry export, SSE stream, or generic notification service.
- Overall Go, durable-execution, and server-startup coverage remain below the
  private beta targets.
- The GCP/WorkOS/Temporal Cloud design still needs staging deployment, recovery,
  load, soak, and independent penetration-test evidence before beta certification.
