# API and clients

## Conventions

- Base path: `/v1`
- Encoding: JSON, except device binary download
- Authentication: `Authorization: Bearer <token>`
- Mutation content type: `application/json`
- Run and device-job submission: `Idempotency-Key` header
- List limit: maximum 100
- List offset: default 0
- Cache behavior: API responses include `Cache-Control: no-store`

The API is not stable before version 1.0.

Opaque IDs and readable references can be used where the repository performs
reference resolution.

## Status codes

| Status | Meaning |
| --- | --- |
| `200` | Successful read or update |
| `201` | Resource created |
| `202` | Durable asynchronous work accepted |
| `204` | Successful operation with no response body |
| `400` | Invalid JSON, unknown field, invalid state, or failed validation |
| `401` | Missing, invalid, expired, revoked, or suspended identity |
| `402` | A daily or monthly spending limit is used up |
| `403` | Authenticated role lacks authority |
| `404` | Resource or route action not found |
| `409` | State or idempotency conflict |
| `429` | Rate limit; see `Retry-After` |
| `503` | Required service or credential vault unavailable |

Error responses use an `error` string. Active-run conflicts can also include
`active_run_id`.

## Health

| Method | Route | Authentication | Description |
| --- | --- | --- | --- |
| GET | `/healthz` | None | Confirms API process and PostgreSQL connectivity |
| GET | `/readyz` | None | `200` only while the API can accept work |

## Authentication and users

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| GET | `/v1/auth/me` | Any | Return the authenticated user |
| GET | `/v1/users` | Admin | List users |
| POST | `/v1/users` | Admin | Create a user |
| PATCH | `/v1/users/{id}` | Admin | Change role or status |
| GET | `/v1/users/{id}/tokens` | Admin | List token metadata |
| POST | `/v1/users/{id}/tokens` | Admin | Issue a personal token |
| DELETE | `/v1/user-tokens/{id}` | Admin | Revoke a token |

Create a user:

```json
{
  "name": "Operator",
  "email": "operator@example.com",
  "role": "operator"
}
```

Issue a token:

```json
{
  "name": "Work laptop",
  "expires_at": "2027-01-01T00:00:00Z"
}
```

The token value appears only in the issue response.

## Generic read resources

These resources support `GET /v1/{resource}` and
`GET /v1/{resource}/{id-or-ref}`:

- sessions
- runs
- jobs
- results
- evidence
- artifacts
- projects
- objectives
- decisions
- approvals
- devices

List queries support applicable combinations of:

```text
project_id
session_id
run_id
device_id
status
query
limit
offset
```

Sensitive internal fields such as request hashes, idempotency keys, device public
keys, enrollment-token hashes, and credential encryption material are removed
from generic projections.

## Sessions and runs

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| POST | `/v1/sessions` | Admin/operator | Create a session |
| GET | `/v1/sessions` | Any | List sessions |
| GET | `/v1/sessions/{id}` | Any | Read a session |
| GET | `/v1/sessions/{id}/messages` | Any | Read committed conversation turns |
| POST | `/v1/runs` | Admin/operator | Submit a durable run |
| GET | `/v1/runs` | Any | List runs |
| GET | `/v1/runs/{id}` | Any | Read a run |
| POST | `/v1/runs/{id}/cancel` | Admin/operator | Request durable cancellation |
| POST | `/v1/runs/{id}/resume` | Admin/operator | End the provider wait of steps parked on exhausted quota |
| PATCH | `/v1/runs/{id}/budget` | Admin/operator | Change a run's USD/token limits; raising one resumes steps parked on it |
| GET | `/v1/models` | Any member | Model profiles, recent routing policies, and budget status |
| PUT | `/v1/models` | Admin/operator | Set a model's mode (`auto`, `preferred`, `disabled`) or price |
| POST | `/v1/models/refresh` | Admin/operator | Run one model steward cycle now |
| GET | `/v1/budgets` | Any member | Organization limits and spend |
| GET | `/v1/readiness` | Any member | Whether work can run now: provider, worker heartbeat, routing, budget, approvals, paused runs, computers; each problem with its resolving action |
| PUT | `/v1/budgets` | Admin/operator | Replace organization limits and exploration rate |
| GET | `/v1/runs/{id}/events?after=N` | Any | Read ordered run events after a cursor |
| GET | `/v1/events` | Any | List global events with generic filters and pagination |

Submit a run:

```http
POST /v1/runs
Authorization: Bearer …
Idempotency-Key: client-generated-stable-key
Content-Type: application/json
```

```json
{
  "session_id": "session-id-or-reference",
  "message": "Investigate the failure and return a reviewed result.",
  "project_id": "PRJ-001",
  "objective_id": "OBJ-001"
}
```

`model` is optional and takes a `provider::model` route for the executive. The response is
`202 Accepted` with the durable run. To launch a saved brief, send `{"work_id": "..."}` instead. Clients poll the run or its
events. Closing the client does not cancel it.

## Projects and objectives

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| POST | `/v1/projects` | Admin/operator | Create a project with an optional dashboard type |
| PATCH | `/v1/projects/{id}` | Admin/operator | Update title, description, status, or dashboard type |
| POST | `/v1/objectives` | Admin/operator | Create an objective |
| PATCH | `/v1/objectives/{id}` | Admin/operator | Update title, description, or status |

Project and objective status values are `active`, `completed`, and `archived`.
An objective's project association cannot be changed after creation.
Project `project_type` values are `general`, `software_delivery`, `research`,
`security_operations`, and `operations`. Existing projects default to `general`.
The value controls presentation and does not confer authority.

## Decisions

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| POST | `/v1/decisions` | Admin/operator | Create a proposal |
| POST | `/v1/decisions/{id}/accept` | Admin/operator | Adopt a proposal |
| POST | `/v1/decisions/{id}/reject` | Admin/operator | Reject a proposal |
| POST | `/v1/decisions/{id}/supersede` | Admin/operator | Adopt a revision and supersede its predecessor |

The handler route pattern is `POST /v1/decisions/{id}/{action}`; only the three
documented actions are accepted.

Proposal body:

```json
{
  "title": "Database selection",
  "recommendation": "Use PostgreSQL",
  "rationale": "Transactional state and operational simplicity",
  "project_id": "PRJ-001",
  "result_ids": ["result-id"],
  "evidence_ids": ["evidence-id"],
  "supersedes_id": ""
}
```

## Approvals

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| GET | `/v1/approvals` | Any | List approval records |
| GET | `/v1/approvals/{id}` | Any | Read the proposal, policy, and disposition |
| POST | `/v1/approvals/{id}/approve` | Admin/operator | Approve the exact proposal |
| POST | `/v1/approvals/{id}/deny` | Admin/operator | Deny the exact proposal |

The handler route pattern is `POST /v1/approvals/{id}/{action}`; only `approve`
and `deny` are accepted.

Rori creates approvals for `command.run` and for calls to pinned MCP tools. There is no route that
creates an arbitrary approval.

## Provider credential vault

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| GET | `/v1/vault/credentials` | Admin | List masked metadata |
| POST | `/v1/vault/credentials` | Admin | Encrypt and store a credential |
| POST | `/v1/vault/credentials/{id}/rotate` | Admin | Replace encrypted secret and optional endpoint |
| POST | `/v1/vault/credentials/{id}/test` | Admin | Run a bounded model-generation connectivity test |
| DELETE | `/v1/vault/credentials/{id}` | Admin | Revoke and erase encrypted payload |

Create body:

```json
{
  "provider": "openai",
  "label": "Primary OpenAI",
  "base_url": "https://api.openai.com/v1/responses",
  "secret": "provider-secret"
}
```

Provider identifiers are listed in [model providers](model-providers.md#providers).

Test a stored credential without returning it to the browser:

```json
{
  "model": "gemini-3.5-flash-lite"
}
```

The test performs one minimal generation with a 15-second timeout. Its response
contains only provider, model, `connected` or `failed` status, latency, timestamp,
and a sanitized error when applicable. Generated text and provider error bodies
are discarded. Every test outcome is appended to the audit event log.

## Device administration

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| POST | `/v1/device-enrollments` | Admin | Create a single-use enrollment |
| GET | `/v1/device-enrollments` | Admin | List enrollment metadata |
| POST | `/v1/device-enrollments/{id}/revoke` | Admin | Revoke an unused enrollment |
| POST | `/v1/devices` | Admin | Manual identity registration |
| GET | `/v1/devices` | Any | List identities and health |
| PATCH | `/v1/devices/{id}` | Admin | Activate, suspend, or revoke a device |
| POST | `/v1/device-jobs` | Admin/operator | Submit work or request command approval |
| GET | `/v1/device-jobs` | Any | List device work |
| GET | `/v1/device-jobs/{id}` | Any | Inspect job and receipt reference |
| POST | `/v1/device-jobs/{id}/cancel` | Admin/operator | Cancel queued or running work |
| GET | `/v1/device-receipts` | Any | List signed receipt records |
| GET | `/v1/device-receipts/{id}` | Any | Read receipt metadata |

Read-only device job:

```json
{
  "device_id": "DEV-001",
  "action": "workspace.read",
  "input": { "path": "README.md", "max_bytes": 262144 },
  "timeout_seconds": 60
}
```

Command request:

```json
{
  "device_id": "DEV-001",
  "action": "command.run",
  "input": { "argv": ["git", "status", "--short"], "cwd": "" },
  "timeout_seconds": 300
}
```

The command response is a pending approval rather than a device job.

## Signed computer-agent protocol

These routes do not accept user bearer tokens. They use one-time enrollment
credentials or signed device requests:

| Method | Route | Authentication |
| --- | --- | --- |
| POST | `/v1/device/enroll` | Enrollment ID and single-use code in body |
| GET | `/v1/device/binaries/{os}/{arch}` | Enrollment headers |
| POST | `/v1/device/heartbeat` | Ed25519 signed request |
| GET | `/v1/device/jobs/next` | Ed25519 signed request |
| POST | `/v1/device/jobs/{id}/started` | Ed25519 signed request |
| POST | `/v1/device/jobs/{id}/lease` | Ed25519 signed request |
| POST | `/v1/device/jobs/{id}/receipt` | Ed25519 signed request and signed receipt |

See [Computer agents](computer-agents.md) for provisioning and protocol behavior.

## Work, queues and history

| Method | Route | Role | Description |
| --- | --- | --- | --- |
| GET, POST | `/v1/work-items` | Any / operator | List or save briefs; `POST` needs `Idempotency-Key` |
| GET | `/v1/work-items/{id}` | Any | Read a brief and its assembled prompt |
| GET, POST | `/v1/execution-batches` | Any / operator | List queues, or save a paused one |
| GET | `/v1/execution-batches/eligible` | Any | Tasks that can be queued |
| POST | `/v1/execution-batches/{id}/{action}` | Operator | `start`, `pause`, `resume`, `stop` or `cancel-active` |
| GET, POST | `/v1/project-scans` | Any / admin | List or create watchers |
| POST | `/v1/project-scans/{id}/scan` | Operator | Request one scan |
| GET | `/v1/project-scans/reports` | Any | Read the latest reports |
| GET | `/v1/external-actions` | Any | Journal of calls to outside systems; filter with `status=unknown` |
| GET | `/v1/record-history/{collection}` | Any | Page through all records with `cursor` |
| GET | `/v1/event-feed` | Any | Events and your unread count |

Routes for [notification channels](notifications.md#api) and
[organizations](tenancy.md#api-summary) are in their own guides.

## Alien agents

Users manage guests under `/v1/alien-agents` and assign work under `/v1/alien-tasks`. Guests use
`/v1/alien/*` with their own `jv_alien_` token. A user token does not work there, and a guest
token works nowhere else.

| Method | Guest route | Description |
| --- | --- | --- |
| GET | `/v1/alien/me` | The guest's identity |
| GET | `/v1/alien/tasks` | Assigned tasks |
| GET | `/v1/alien/tasks/{id}/context` | Brief, project context and checkpoints |
| POST | `/v1/alien/tasks/{id}/claim` | Take a five-minute lease |
| POST | `/v1/alien/tasks/{id}/heartbeat`, `/release` | Renew or give up the lease |
| POST | `/v1/alien/tasks/{id}/checkpoint`, `/report` | Save progress or hand in the result |

## Operations platform

These endpoints back the governance, security, coordination, resource, testing,
and system modules. Every request is scoped to the caller's organization. Reads
need any role. Writes need operator, except where marked **admin**.

### Governance

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v1/authority?subject=` | Effective authority for `jarvis`, `research`, `engineering`, `critic`, `device:{id}`, or `human:{role}`, each decision with its source |
| GET | `/v1/delegations?limit=` | Recent runs as job trees with granted tools and usage |
| GET, PUT | `/v1/settings` | Autonomy limits, computer access, firewall mode, egress enforcement (PUT **admin**) |
| GET, PUT | `/v1/settings/working-rules` | Versioned organization instructions and release checklist; expected revision and operation key required for PUT (**admin**) |
| GET | `/v1/court?limit=` | Critic verdicts with any human ruling |
| POST | `/v1/court/{job}/ruling` | `{"ruling":"upheld"\|"overturned","score":0.0-1.0,"note":""}`; overturning needs a score |
| GET | `/v1/trust` | Risk and trust scores with their factors (also in the snapshot as `trust`) |

### Security

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v1/security/overview` | Finding counts by kind and status, incidents, quarantines, last scan |
| GET | `/v1/findings?kind=&status=` | Findings; `kind` accepts a comma-separated list |
| PATCH | `/v1/findings/{id}` | `{"status":"open"\|"acknowledged"\|"resolved"}` |
| POST | `/v1/sentinel/scan` | Runs the sentinel now (it also runs every five minutes) |
| GET, POST | `/v1/incidents` | List, or open from `finding_ids` |
| GET, PATCH | `/v1/incidents/{id}` | Detail with findings, quarantines, timeline; status `open`, `investigating`, `contained`, `resolved` |
| GET, POST | `/v1/quarantines` | Hold a `model`, `tool`, `device`, `mcp_server`, `run` (cancels), or `token` (revokes) |
| POST | `/v1/quarantines/{id}/release` | Restores the saved previous state |
| POST | `/v1/firewall/test` | Shows matches and what each firewall mode would pass to a model |
| GET | `/v1/supply-chain` | Compiled modules, device agent versions, advisories |
| POST | `/v1/supply-chain/scan` | Checks every module against OSV.dev |

### Coordination and resources

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v1/tools` | Tool catalog with policy, grants, 30-day usage, findings, and MCP servers |
| PUT | `/v1/tools/{name}/policy` | `{"mode":"enabled"\|"approval"\|"disabled","note":""}` |
| GET, POST | `/v1/mcp/servers` | List, or register and discover (**admin**) |
| PATCH | `/v1/mcp/servers/{id}` | Enable or disable (**admin**) |
| POST | `/v1/mcp/servers/{id}/discover` | Rediscover; changed contracts become `drift` findings (**admin**) |
| POST | `/v1/mcp/servers/{id}/pin` | Accept the current contract of `tools` (**admin**) |
| GET | `/v1/data` | Record counts by category and sensitivity |
| GET | `/v1/data/export?category=` | JSON lines for one category (**admin**, also for reads) |
| GET | `/v1/network` | Egress rules and destinations in use |
| POST, DELETE | `/v1/network/rules`, `/v1/network/rules/{host}` | Allowlist entries; `*.example.com` matches subdomains (**admin**) |
| GET | `/v1/topology`, `/v1/graph?days=`, `/v1/fabric`, `/v1/swarm` | Live component health, interaction graph, channel metrics, swarm signals |

### Testing and system

| Method | Path | Purpose |
| --- | --- | --- |
| GET, POST | `/v1/chaos/drills` | List, or start `route_outage` / `provider_outage` for 1–120 minutes |
| POST | `/v1/chaos/drills/{id}/abort` | Ends a drill immediately |
| GET | `/v1/twin` | Invariant checks over the mirrored configuration |
| POST | `/v1/simulations` | Replans routing for a scenario (`disabled_routes`, `preferred_route`, `runs_per_day`, `daily_limit_usd`) |
| GET, POST | `/v1/red-team` | Campaigns with verdicts, or start one (`budget_usd` ≤ 20, optional `cases`) |
| GET | `/v1/integrations` | Integration status, webhooks, subscribable event types |
| POST | `/v1/integrations/webhooks` | Create; the signing secret is returned once (**admin**) |
| PATCH | `/v1/integrations/webhooks/{id}` | `{"status":"active"\|"paused"}` (**admin**) |
| POST | `/v1/integrations/webhooks/{id}/test` | Sends a signed ping (**admin**) |

Webhook deliveries batch up to 50 events per request with the headers
`Rori-Webhook-Id`, `Rori-Timestamp`, and `Rori-Signature: v1=<hex>`, where
the hex is HMAC-SHA256 of `"{timestamp}.{body}"` with the signing secret. A
non-2xx response keeps the cursor and retries with exponential back-off capped
at one hour. Deliveries honor the egress allowlist, including redirects.

## Next.js server routes

The browser talks to `/api/control-plane/*` rather than directly to the Go API.
These route handlers:

- read the HTTP-only session cookie;
- forward the bearer token server-side;
- apply a five-second upstream timeout;
- return bounded upstream errors;
- prevent secrets from entering browser-visible URLs;
- aggregate the control-plane snapshot used by polling screens.

Device protocol routes under `/v1/device/*` are also proxied by Next.js so a
remote computer agent needs access to only the public console origin.

Operations-platform calls go through `/api/control-plane/platform/{path}`, which
forwards only an explicit allowlist of method and path pairs and a fixed set of
query keys; any other path returns 404 without contacting the Go API.

## CLI

The Go CLI supports:

```text
/sessions                         list sessions
/new [title]                      create and select a session
/resume SESSION_ID                resume a session
/messages                         read committed messages
/runs                             list session runs
/status RUN_ID                    inspect a run
/wait RUN_ID                      poll until terminal
/cancel RUN_ID                    explicitly cancel
/resume-run RUN_ID                retry steps parked on exhausted quota now
/models                           model profiles and routing policy
/budget                           organization limits and spend
/run-budget RUN_ID USD            raise one run's USD limit
/jobs [RUN_ID]                    list specialist jobs
/job JOB_ID                       inspect job and result reference
/projects ...                     list/create/update/select projects
/objectives ...                   list/create/update/select objectives
/decisions ...                    list/propose/accept/reject/supersede
/devices                          list computer identities
/device-run {JSON}                submit a job or command approval
/device-jobs [DEVICE_ID]          list computer work
/device-job DEVICE_JOB_ID         inspect computer work
/device-cancel DEVICE_JOB_ID      cancel computer work
/quit                             detach without cancellation
```

`-prompt` submits one request and waits. `-session` continues a session. `-trace FILE` appends run
events as JSON lines. `-timeout` (five minutes by default) detaches the CLI and does not cancel the
run. If a submission fails, repeat it with the printed `-session` and `-request-id` so it is not
submitted twice.

For scripts, combine `-json` with `-prompt`:

```sh
rori -json -prompt "What is 2 + 2?"
```

Standard output contains one JSON object when the run finishes, for example:

```json
{"session_id":"session-1","run_id":"run-1","status":"completed","answer":"4"}
```

A completed run exits with zero. A `failed` or `canceled` run still prints the object but exits
with a non-zero code. Progress, errors and `-trace -` events go to standard error. If the CLI
detaches before receiving a final result, it exits with a non-zero code without printing a result.

The CLI requires only the API URL and bearer token. It never needs a provider
credential.
