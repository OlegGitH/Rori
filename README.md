# Paro / Rori v0.2

Rori is an always-on personal Chief of Staff backend written in Go. PostgreSQL
stores conversations and work records; Temporal resumes unfinished work after
process or machine restarts.

Previously named **JARVIS**, the product is now **Rori** (release **0.2.3**).
The console, mobile app, agent display names and new executive prompts use Rori.
Existing `JARVIS_*` environment variables, `jarvis` CLI commands, token prefixes,
browser cookies, device signatures and Temporal workflow identifiers remain
compatible. Saved conversation and audit history retain their original content.

Complete technical documentation starts at the
[documentation index](docs/README.md). It covers architecture, domain records,
durable workflows, authority boundaries, API contracts, the live/demo status of
every console module, operations, tests, computer agents, and the delivery plan.

For external collaborators, see the [Alien Agent guide](docs/alien-agents.md):
connect Codex, Claude Code, Gemini CLI or another client; save project rules and
checkpoints; transfer a task to a successor; and review the resulting handoff.

For deployment readiness, see the [first deployed release plan](docs/first-deployed-release.md): current logic, confirmed launch blockers, ordered implementation work and the gates before private hosting and beta invitations.

The deployment uses the persistent `temporalio/server` plus separately managed
PostgreSQL schemas described in Temporal's
[self-hosting guide](https://docs.temporal.io/self-hosted-guide/deployment); it
does not use the ephemeral Temporal development server.

```text
CLI → localhost API → PostgreSQL outbox → Temporal workflow → Go worker
                                      Executive
                                   ↙      ↓       ↘
                             Research  Engineering  Critic
                                   ↘      ↓       ↙
                                durable answer
```

Rori remains the only conversational personality. Research and engineering jobs
receive automatic independent critic reviews. Specialists run as resumable,
checkpointed jobs with memory tools and registered-computer tools; reading files
runs immediately, and command execution waits for an exact human approval. They
have no browser, MCP, or other external-action tools in this release. See
[execution and recovery](docs/execution-and-recovery.md#resumable-specialists-jarvisrunv3).
A model steward learns each model's health, quality, and cost from saved
outcomes and critic scores and routes new runs to the cheapest model that is
good enough for their complexity, within run, daily, monthly, and provider
budgets. See [model steward and budgets](docs/model-providers-and-token-efficiency.md#model-steward-and-budgets).

## Quick start

The standard installation requires Docker Desktop with Docker Compose. Go and
Node.js are needed only for development outside the containers.

```sh
./setup.sh
```

This one command generates local secrets, builds and starts PostgreSQL, Temporal,
the Go API and workers, runs database migrations, starts the web console, waits
for every service to become healthy, copies the bootstrap login token when a
clipboard is available, and opens `http://127.0.0.1:3000/login`. It is idempotent:
running it again preserves credentials and stored data.

For a central Rori that will connect to another computer over a private
Tailscale network, install and sign in to Tailscale on both computers, then run:

```sh
./setup.sh --remote
```

Remote setup publishes the web console through Tailscale Serve. Computer agents
use that same private HTTPS origin for all outbound traffic; PostgreSQL, the Go
API, and Temporal stay on the central host's private network. Open the printed
HTTPS console URL, sign in, and use **Control → Computer Agents → Provision a
computer**. The downloaded installer completes the target-computer setup.

After the first setup:

```sh
make start       # start the existing installation
make status      # check every service and endpoint
make logs        # follow API and workflow-worker logs
make down        # stop services while preserving data
```

## Autonomous Agent Control Platform

The production-style Next.js console in [`web/`](web/) provides Mission Control,
authority governance, security operations, epistemic assurance, observability,
coordination, and resource security views. Its server-side adapter reads durable
runs, jobs, events, decisions, results, evidence, and artifacts from the Go API.
Each user signs in with a revocable personal token held in an HTTP-only,
SameSite cookie; client-side JavaScript cannot read it. If the API is unavailable,
the UI labels its fallback records as demo data.

```sh
make web-install
make web-dev       # http://127.0.0.1:3000
make web-check     # lint, strict types, production build
```

`make web-dev` loads `JARVIS_API_URL` from the root `.env`. The Compose console
connects to the private `api` service name. Live data refreshes
every five seconds. Run cancellation and decision acceptance/rejection call the
authenticated Go API; UI modules without a v0.2 backend domain say so explicitly.
On the first browser visit, a guided product tour explains navigation, search,
backend health, investigation views, fleet controls, and provider setup. Tour
completion is stored in that browser only; use the **Help** button in the top bar
to start it again at any time.

### User access

The first administrator can sign in at `/login` with the generated
`JARVIS_API_TOKEN`. Then open **System → Users** to create a separate identity and
issue a personal token for each person. Tokens are displayed once, stored only as
SHA-256 hashes, can expire, and can be revoked without affecting other users.

Roles are enforced by the Go API:

- **Admin** manages users, tokens, provider credentials, and device identities.
- **Operator** can submit and cancel work, manage projects, and adopt decisions.
- **Viewer** has read-only control-plane access.

Authenticated mutations record `user:<id>` in the append-only audit event. New
sessions, projects, and devices also retain their creating owner. After issuing
and testing at least one personal admin token, set
`JARVIS_DISABLE_BOOTSTRAP_TOKEN=true` and restart the API to disable the original
environment token. The CLI accepts a personal token through `JARVIS_API_TOKEN`.

For local development only, `JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN=true` permits a
four-character bootstrap token. Leave it disabled for shared or remote deployments.
These roles govern one shared Rori workspace; they are user access controls,
not separate customer tenants or private per-user data silos.

To execute work from the console, add an active OpenAI or Codex credential under
**System → Credential Vault**, then open **Control → Missions** and choose
**Launch mission**. The console creates a persistent session and run, refreshes
its workflow status, supports explicit cancellation, and displays the durable
answer when execution completes.

Use **Control → Projects** to create durable project records, define measurable
objectives, track completion, and inspect attributed missions. The mission launch
form can associate a new run with an active project and objective; those links are
stored on the run, jobs, decisions, results, and evidence used by the backend.

`make up` builds and publishes two web applications: Rori Mission Control at
`http://127.0.0.1:3000` and World Future Radar at
`http://127.0.0.1:3100`. Both use the Go API at `http://127.0.0.1:8080`, but
they have independent builds, navigation, login cookies, health checks, and
container lifecycles. Mission Control tracks Radar as a project and shows its
health, persisted counts, latest report, and launch links on the dashboard.

### Radar source-search agent

On the Radar overview, **Search and update** performs an authenticated search
of the configured publisher feeds. The backend allows one refresh at a time,
stores the check timestamp, articles, source URLs, image provenance, outcome,
and error state in PostgreSQL, then launches a durable Rori review associated
with `PRJ-003`. The page polls the persisted status and reloads new records
without a deployment.

The initial approved feeds are BBC World, BBC Technology, BBC Science &
Environment, and NASA. Publisher thumbnails are loaded from their original
HTTPS locations and remain visibly attributed. A missing or rejected image is
replaced with a domain illustration. Feed entries are marked as unverified
supplied material; the Rori review identifies decision-relevant items and
independent-confirmation requirements, but does not silently promote a headline
to a verified fact.

## Two-computer access

Rori can be used from a second computer without publishing its control plane
to the internet. The recommended layout keeps PostgreSQL, Temporal, the worker,
the API, and the vault on the primary computer. Tailscale Serve publishes only
the localhost web console over authenticated tailnet HTTPS. The browser talks to
the Next.js server using its own secure user session.

1. Install Tailscale on both computers and sign in to the same tailnet.
2. Keep the Rori console running on the primary computer.
3. On the primary computer, run `make remote-on`.
4. Open the HTTPS address printed by that command on the second computer.

```sh
make remote-on       # verify localhost, enable persistent tailnet HTTPS, show URL
make remote-status   # show device and Serve status
make remote-off      # remove the HTTPS listener; localhost remains available
```

Tailscale Serve configured with `--bg` resumes after a Tailscale or host restart.
The Compose bindings for the console and API deliberately remain on `127.0.0.1`;
do not change the database or Temporal services to public ports. For least
privilege, use a Tailscale grant that allows only your account or second device to
reach TCP 443 on the primary computer. This release still has one application
owner, so both computers share Oleg's Rori identity, sessions, projects, and
audit view.

## Computer agents

See the complete [Computer Agent Platform Guide](docs/computer-agents.md) for
macOS, Linux, and Windows prerequisites, service behavior, publisher signing,
diagnostics, and removal instructions.

Rori can dispatch durable work to a particular trusted computer. Each resident
agent generates its own Ed25519 identity, registers a public key and explicit
capabilities, and maintains an outbound signed HTTPS connection to the central
console. It sends heartbeats, pulls authorized jobs, renews an execution lease,
and uploads signed receipts. No inbound port is opened on the computer, and the
agent never connects to PostgreSQL or Temporal. Provider API keys stay in the
central vault; the computer agent does not receive those credentials.

### Web provisioning

An administrator can open **Control → Computer Agents → Provision a computer**,
choose its name, workspace, and capabilities, then click **Create and download
agent**. The downloaded installer supports macOS and Linux on Intel or ARM:

```sh
chmod 700 ~/Downloads/jarvis-connect-ENR-001.sh
~/Downloads/jarvis-connect-ENR-001.sh
```

The script downloads the correct resident-agent binary from Rori, generates the
Ed25519 private key on the target computer, consumes its single-use 15-minute
enrollment, stores configuration with mode `0600`, and installs a persistent
`launchd` or `systemd --user` service. The agent then appears in the console as
**Pending verification**. Compare its full fingerprint with the installer output
and click **Verify and activate**. Enrollment codes are stored only as hashes and
cannot be reused.

The public Rori URL should be the console URL reachable by the target computer;
the console proxies only the bounded enrollment and signed-device endpoints to
the private Go API. For a private Tailscale deployment, open the console through
its Tailscale HTTPS URL before creating the installer. Only that HTTPS origin
must be reachable from the target computer. Temporal remains bound to loopback
and needs no device credential or network exposure.

Completed receipts are first saved locally with mode `0600`. If the connection
drops after execution, the agent retries the same signed receipt after reconnect
or restart before accepting another job. The UI shows the last heartbeat, last
verified transfer, and cumulative job/result bytes for connection verification.

Manual enrollment remains available for development and recovery:

Build and enroll a worker on each computer:

```sh
make build
export JARVIS_API_TOKEN='the central API token' # enrollment only
bin/jarvis-device enroll \
  -server https://jarvis.example \
  -workspace "$HOME/Projects"
unset JARVIS_API_TOKEN

bin/jarvis-device run
```

For the local Compose deployment, use `-server http://127.0.0.1:8080` and
keep Temporal and PostgreSQL private to the Compose network. For a GCP
deployment, point the computer agent at the authenticated HTTPS console URL.

The default enrollment grants `system.info`, `workspace.list`, and
`workspace.read`. File actions are confined to the configured workspace and
deny common credential paths such as `.env`, `.paro`, `.ssh`, private keys, and
the Git metadata directory. Command execution is disabled by default. Grant it
deliberately with a per-device executable allowlist:

```sh
bin/jarvis-device enroll \
  -capabilities system.info,workspace.list,workspace.read,command.run \
  -allow-command git,go,npm \
  -workspace "$HOME/Projects/my-project" \
  -server https://jarvis.example
```

The worker never invokes a shell: `command.run` accepts an argument array and
starts the allowlisted executable directly with a small environment allowlist.
It still runs with the operating-system permissions of its account, so use a
dedicated unprivileged account or container for stronger isolation.

`command.run` is also subject to the enforced policy
`POL-DEVICE-COMMAND-01`. Submission creates a durable approval containing the
exact action payload and its SHA-256 hash; it does not create a device job.
Open **Governance → Approvals** to approve or deny it. Approval creates the job
from the saved proposal in the same PostgreSQL transaction. Reusing an
idempotency key with different command content is rejected, and direct
repository submission cannot bypass the approval gate.

### macOS computer agent

The downloaded connection script supports both Apple Silicon (`arm64`) and
Intel (`x86_64`) Macs. It installs without `sudo` as the current user:

- binary: `~/.local/bin/jarvis-device`
- protected identity and private key: `~/.jarvis/device.json`
- service: `~/Library/LaunchAgents/com.paro.jarvis-device.plist`
- logs: `~/.local/state/jarvis/device.log` and `device-error.log`

The LaunchAgent starts at login, restarts after failure, and reconnects after
sleep or a network change. Check it with:

```sh
launchctl print "gui/$(id -u)/com.paro.jarvis-device"
tail -f ~/.local/state/jarvis/device.log
```

macOS privacy controls still apply. Use the dedicated workspace created during
provisioning, or explicitly grant access if the workspace is inside a protected
folder such as Desktop, Documents, or Downloads.

Manage computers and submit jobs under **Control → Computer Agents**, or use the
CLI commands `/devices`, `/device-run`, `/device-jobs`, `/device-job`, and
`/device-cancel`. Suspending a device blocks new work; revoking an identity is
permanent. Jobs submitted while a device is offline remain dispatched in
the central Temporal workflow and begin when that computer reconnects to the
HTTPS API. Computer agents never receive Temporal or PostgreSQL credentials.
Cancellation remains durable.

## Start

For the guided Docker installation, use `./setup.sh` as described above. The
manual development path requires Go 1.25 and Docker with Compose. Add a provider
key through the console after startup, or keep using `OPENAI_API_KEY` for
environment-based deployments.

```sh
make configure
make build
make up
set -a; . ./.env; set +a
./bin/jarvis
```

`make configure` creates `.env` once with random database and API credentials and
creates `.paro/vault.key` once as the provider-vault master key. It never
overwrites either file. The API listens only on
`http://127.0.0.1:8080`; PostgreSQL is not published to the host, and Temporal is
available only on `127.0.0.1:7233` for local device workers. Only the central
worker receives `OPENAI_API_KEY`. The API and worker receive the vault master key
as a read-only Compose secret.

## Provider credential vault

Open **System → Credential Vault** at
`http://127.0.0.1:3000/settings/vault` to store OpenAI, Codex, Anthropic/Claude,
Google Gemini, Mistral, Groq, OpenRouter, or custom-provider credentials. The API
encrypts each value with AES-256-GCM before writing it to PostgreSQL. The browser
and read APIs receive masked metadata only; plaintext, ciphertext, and encryption
nonces are never returned. Each active credential includes a **Test** action with
an editable model ID. The API decrypts the key server-side, runs one bounded
generation, discards the generated text, and returns only connection status and
latency. Create, test, rotate, use, and revoke operations write audit events.
Revocation removes the encrypted credential payload while retaining its audit
metadata.

The current worker can consume OpenAI and Codex/OpenAI-compatible credentials.
Claude and Gemini credentials can be stored now and will be used when their model
adapters are enabled. `OPENAI_API_KEY` remains a worker-only override and takes
precedence over a stored OpenAI or Codex credential.

Keep `.paro/vault.key` stable. Database backups contain encrypted provider
credentials and cannot decrypt them without this key. Back it up separately in a
secure password manager or secrets system; do not place it in the database backup
or source control. Losing it makes stored credentials unrecoverable. After
restoring to another machine, place the saved key at `.paro/vault.key` with mode
`0600` before starting the API and worker.

Build the local CLI before first use if `bin/jarvis` does not exist:

```sh
make build
```

Submit one prompt and exit after the result arrives:

```sh
./bin/jarvis -prompt \
  'Investigate whether Rori should use PostgreSQL or a graph database.'
```

The CLI prints the session ID, submission idempotency key, and run ID. Preserve
the session and key if submission fails before the response arrives:

```sh
./bin/jarvis -session SESSION_ID -request-id SAME_KEY -prompt 'same text'
```

An identical retry returns the original run. Reusing the key with different
content returns a conflict.

## CLI

Interactive commands:

```text
/sessions                         list saved sessions
/new [title]                      create and select a session
/resume SESSION_ID                resume a saved session
/messages                         show the selected session history
/runs                             list runs in the selected session
/status RUN_ID                    inspect a run
/wait RUN_ID                      wait for an existing run
/cancel RUN_ID                    explicitly cancel a run
/jobs [RUN_ID]                    list jobs, optionally for one run
/job JOB_ID                       inspect a job and result reference
/projects                         list projects
/projects create {JSON}           create a project
/projects update ID {JSON}        update title, description, or status
/projects use ID                  associate subsequent runs
/objectives                       list objectives
/objectives create {JSON}         create an objective
/objectives use ID                associate subsequent runs
/decisions                        list proposed and adopted decisions
/decisions propose {JSON}         create a user proposal
/decisions accept ID              accept a proposal
/decisions reject ID              reject a proposal
/decisions supersede NEW_ID       accept a revision and supersede its predecessor
/devices                          list registered device identities and health
/device-run {JSON}                submit device work; command.run returns a pending approval
/device-jobs [DEVICE_ID]          list device work, optionally for one device
/device-job DEVICE_JOB_ID         inspect output and its receipt reference
/device-cancel DEVICE_JOB_ID      durably cancel queued or running device work
/quit                             detach; backend work continues
```

Closing the CLI or reaching `-timeout` never cancels work. Reconnect with
`/resume`, `/status`, and `/wait`. A session allows one active run; other sessions
remain available.

Use `-trace .paro/run.jsonl` to append durable run events. These local traces are
diagnostics; PostgreSQL remains the source of truth.

## Durable execution

Each submitted request becomes one versioned Temporal workflow. Executive model
generations, specialist jobs, critic jobs, tool results, and finalization are
separate activities and PostgreSQL checkpoints.

- The selected model, prompts, schemas, limits, and initial twelve-turn context
  window are frozen when the run is accepted.
- Successful model responses, including opaque reasoning items, are reused after
  retry or restart.
- A model call that finished remotely but was not checkpointed before a crash can
  execute again. Attempt fencing and a three-call database budget bound this case.
- Transient network, rate-limit, and server failures retry with backoff. Invalid
  requests, authentication failures, refusals, and malformed reports terminate
  the run.
- Each run allows eight executive rounds, twelve specialist jobs including
  critics, and sixteen executive tool calls.
- Cancellation is durable and explicit. Terminal finalization marks unfinished
  jobs and attempts consistently.

The transactional outbox commits a new run and its start command together. The
dispatcher uses the run ID as the stable Temporal workflow ID, so repeated outbox
delivery cannot create duplicate workflows.

## Persistent records

PostgreSQL stores users, projects, objectives, sessions, messages, runs, jobs,
attempts, generations, results, evidence, artifacts, decisions, events, and outbox
commands. Projects, objectives, jobs, and decisions receive readable references
such as `PRJ-001`, `OBJ-001`, `JOB-001`, and `ADR-001` alongside opaque IDs.

State transitions and their audit events commit in the same transaction. Audit
events are append-only for the application database role. Model-authored evidence
is labeled `unverified_model_knowledge`; the actual assignment context is retained
as `supplied` evidence.

Rori can retrieve jobs and decisions and propose a decision. It cannot accept,
reject, or supersede one. Those transitions exist only on authenticated user API
and CLI routes. Accepted decision content is immutable; a revision creates a new
proposal linked to the accepted predecessor.

## Operations

```sh
make logs                         # API and worker logs
make down                         # stop services, retain volumes
docker compose restart api worker
make backup                       # encrypted-at-rest handling is your responsibility
make restore FILE=.backup/paro-YYYYMMDDTHHMMSSZ.sql.gz
```

`make restore` stops API and worker processes, restores the application database,
then restarts them. Temporal has its own PostgreSQL databases in the same named
volume. For machine migration or disaster recovery, back up the complete Docker
volume as well as the application dump so execution history and application state
remain consistent. Back up `.paro/vault.key` separately as described above.

Upgrade procedure:

1. Run `make backup` and back up the Docker volume.
2. Stop API and worker with `docker compose stop api worker`.
3. Build and run the one-shot migration service: `docker compose up --build migrate`.
4. Start the new API and worker: `docker compose up -d api worker`.
5. Do not change an existing Temporal workflow implementation incompatibly;
   register a new workflow name for incompatible execution changes.

## Development and verification

```sh
make check          # race tests and go vet; no credentials or network calls
make integration    # PostgreSQL/API tests plus a full-stack restart recovery test
make build
```

Unit tests cover the three delegation paths, automatic critic review, Temporal
workflow orchestration, tool limits, model response replay, malformed responses,
cancellation, CLI detachment, provider failures, and decision authority. The
database integration suite covers idempotent submission, the one-active-run rule,
decision immutability, append-only events, authenticated API behavior, and a
restart of PostgreSQL, Temporal, API, and worker after a saved model checkpoint.
The integration provider is deterministic and credential-free; run the separate
ten-problem live evaluation with `OPENAI_API_KEY` before promoting the release.

The optional `OPENAI_BASE_URL` worker setting exists only for HTTPS-compatible
providers and loopback/mock integration endpoints; arbitrary plaintext remote
endpoints are rejected.

## Repository layout

```text
cmd/jarvis/               terminal API client
cmd/jarvisd/              API, worker, migration, and health entry point
internal/api/             authenticated versioned HTTP API
internal/durable/         Temporal workflow, activities, and outbox dispatcher
internal/state/           PostgreSQL repositories and embedded migrations
internal/agents/          prompts and strict tool/report schemas
internal/provider/openai/ Responses API adapter
internal/vault/           authenticated provider-credential encryption
compose.yaml              persistent local deployment
```

## Roadmap

| Version | Capability | Release gate |
| --- | --- | --- |
| 0.2 | Durable backend | Restart during work and recover the reviewed result |
| 0.3 | Project memory | Retrieve historical decisions and source records through a bounded context builder |
| 0.4 | Tools | Inspect an issue, prepare a tested patch, and present evidence |
| 0.5 | Trust | Enforce capabilities, approvals, budgets, and audit receipts |
| 0.6 | Autonomous work | Run scheduled and multi-day objectives across outages |
| 0.7 | Everywhere | Continue authenticated sessions across devices through a PWA |
| 0.8 | Chief of Staff | Produce actionable portfolio briefings and attention queues |
| 0.9 | Organization | Register and route ephemeral workers by capability |
| 0.95 | Presence | Hold a realtime spoken project review |
| 1.0 | Objective ownership | Advance a broad objective into an evidence-backed decision package |

The implementation follows the official OpenAI documentation for
[function calling](https://developers.openai.com/api/docs/guides/function-calling),
[structured outputs](https://developers.openai.com/api/docs/guides/structured-outputs),
and [conversation state](https://developers.openai.com/api/docs/guides/conversation-state).

## IncomeManager

[IncomeManager](docs/income-manager.md) is a separate private app for income
opportunity research, explicit PLN scenarios and durable agent-assisted experiments.
Local website: http://127.0.0.1:3500.

### Citizen Scientist Lab

Separate private research OS on `http://127.0.0.1:3600`, registered as a Rori project. See [the user and operator guide](docs/citizen-scientist-lab.md). Version0.1.0 supports persistent research records, protocol locks, immutable predictions and synthetic fixture replay.
