<p align="center">
  <img src="docs/assets/readme/banner.svg" alt="Rori: the self-hosted control plane for durable, reviewed AI agent work under exact human authority" width="100%">
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: Apache 2.0" src="https://img.shields.io/badge/license-Apache--2.0-a87955?style=flat-square"></a>
  <a href="https://github.com/OlegGitH/Rori/actions/workflows/test.yml"><img alt="Test" src="https://img.shields.io/github/actions/workflow/status/OlegGitH/Rori/test.yml?branch=main&label=test&style=flat-square"></a>
  <a href="https://github.com/OlegGitH/Rori/actions/workflows/security.yml"><img alt="Security" src="https://img.shields.io/github/actions/workflow/status/OlegGitH/Rori/security.yml?branch=main&label=security&style=flat-square"></a>
  <img alt="Go 1.25+" src="https://img.shields.io/badge/Go-1.25%2B-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="Next.js 16" src="https://img.shields.io/badge/Next.js-16-1b211d?style=flat-square&logo=nextdotjs&logoColor=white">
  <img alt="Temporal" src="https://img.shields.io/badge/Temporal-durable_execution-1b211d?style=flat-square">
  <img alt="Status: pre-1.0" src="https://img.shields.io/badge/status-pre--1.0-e0b675?style=flat-square">
</p>

<p align="center">
  <a href="#quick-start"><b>Quick start</b></a> ·
  <a href="#features">Features</a> ·
  <a href="#how-a-run-works">How it works</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#documentation">Docs</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

---

**Rori is a self-hosted control plane for AI agents.** You give it an objective.
An executive agent plans the work, research and engineering specialists carry it
out within hard budgets, and an independent critic reviews every result. Runs are
durable: a crash, restart or deploy resumes the work without losing or repeating
finished steps. Anything that touches a computer or an outside system waits for
an exact human approval and leaves a signed, append-only record.

It is built for an owner or a small team who want agents to do long-running work
on their own machines, with an audit trail, budgets and approvals instead of an
open-ended chat loop.

> **An agent may reason freely, but it cannot exercise authority it was never granted.**

<p align="center">
  <img src="docs/assets/readme/screenshots/missions.png" alt="Mission Control: durable runs with per-role model routing, delegated jobs and the reviewed result" width="100%">
  <br>
  <sub><b>Mission Control.</b> Every mission is a durable run with its model routing, delegated jobs, critic reviews and the final result.</sub>
</p>

## Why Rori

Agents reason well. Trusting them with work that runs for hours on real machines
is harder:

| The problem | What Rori does |
| --- | --- |
| A crashed process or a deploy loses hours of agent work | Runs are Temporal workflows with a PostgreSQL outbox. They resume from the last checkpoint and never repeat a finished step. |
| Agent output goes unreviewed | Every specialist result goes to an independent critic that accepts it or demands a revision. You can overrule the critic in Agent Court. |
| "Allow all" is the only permission model | Commands and outside-system calls are bound to an exact proposal with a SHA-256 hash. One approval runs that request once; a denial leaves nothing to run. |
| A retried tool call runs twice | External effects are journalled before they are sent and sent at most once. An outcome nobody could confirm is recorded as `unknown`, never retried. |
| Spend is a surprise at the end of the month | Each model call is estimated and admitted against run, daily, monthly and provider budgets before it is sent. |
| Provider keys and machine access leak into prompts | Keys are encrypted at rest and only the worker can decrypt them. Computer agents hold their own Ed25519 keys and connect outbound only. |

## Features

<table>
<tr>
<td width="50%" valign="top">

### Durable execution
- Temporal workflows with stable IDs and a transactional PostgreSQL outbox
- Resume after crash, restart or deploy, with no duplicated work
- Cancellation, retries, model checkpoints and execution queues with time windows

</td>
<td width="50%" valign="top">

### Specialists and an independent critic
- Executive, research and engineering agents with strict output schemas
- A separate critic scores every result and can require a revision
- **Agent Court**: uphold or overturn the critic, and the router learns from your ruling

</td>
</tr>
<tr>
<td valign="top">

### Human authority
- Exact approvals bound to an immutable proposal hash: *approve once* or *deny*
- Autonomy settings and tool policies are frozen into each run when it starts
- External actions are journalled, approved and sent at most once

</td>
<td valign="top">

### Computer agents
- Resident agents for macOS, Linux and Windows, with no open inbound port
- Ed25519 identity created on the machine; jobs and receipts are signed
- File access confined to one workspace; only granted capabilities run

</td>
</tr>
<tr>
<td valign="top">

### Model routing and budgets
- OpenAI, Anthropic, Google Gemini, Perplexity and OpenAI-compatible gateways (OpenRouter, Groq, Mistral, Hugging Face, APINex)
- **Model Steward** learns each model's health, quality per role and cost from critic scores
- Run, daily, monthly and provider budgets; over a limit a step moves to a cheaper model or pauses

</td>
<td valign="top">

### Alien agents
- Bring Codex, Claude Code, Gemini CLI or another client into scoped project tasks
- Versioned project context, checkpoints, successor handovers and reviewed handoffs
- Guest tokens never grant vault keys, approvals or other guests' work

</td>
</tr>
<tr>
<td valign="top">

### Security
- Encrypted credential vault (local AES-GCM or Cloud KMS envelopes)
- Memory firewall screens every tool result before it reaches a model
- Egress allowlist, MCP contract pinning and drift checks, OSV supply-chain scans, sentinel findings, incidents and quarantine
- **CyberGuard**: refused sign-ins, honeytokens and ATT&CK-mapped detection rules

</td>
<td valign="top">

### Operations and tenancy
- Append-only audit events, signed device receipts, record history and run replay
- Notifications to email, Telegram, signed webhooks or an API call
- Organizations, roles, PostgreSQL row-level security and shared projects
- Chaos drills and budget-capped red-team campaigns against live routing

</td>
</tr>
</table>

## Screenshots

<table>
<tr>
<td width="50%" valign="top">
<img src="docs/assets/readme/screenshots/command-center.png" alt="Command Center with readiness checks, budgets and models">
<p><b>Command Center</b><br><sub>Whether Rori can run work, what is running, and what is waiting on you, with readiness checks from saved records.</sub></p>
</td>
<td width="50%" valign="top">
<img src="docs/assets/readme/screenshots/approvals.png" alt="Human Approval Center showing a pending command.run proposal">
<p><b>Human Approval Center</b><br><sub>A command waits for an owner decision bound to its exact target, policy, blast radius and proposal hash.</sub></p>
</td>
</tr>
<tr>
<td valign="top">
<img src="docs/assets/readme/screenshots/agent-court.png" alt="Agent Court listing critic verdicts on specialist jobs">
<p><b>Agent Court</b><br><sub>Every critic verdict is open to review. Overturned scores feed the Model Steward instead of the critic's.</sub></p>
</td>
<td valign="top">
<img src="docs/assets/readme/screenshots/model-steward.png" alt="Model Steward routing table per specialist role and difficulty">
<p><b>Model Steward</b><br><sub>Preferred and fallback models per role and difficulty, learned from outcomes and published as a routing policy.</sub></p>
</td>
</tr>
<tr>
<td valign="top">
<img src="docs/assets/readme/screenshots/computer-agents.png" alt="Computer Agents page with platform support and a registered computer">
<p><b>Computer Agents</b><br><sub>Install a resident agent, grant explicit capabilities and dispatch work over its outbound, signed connection.</sub></p>
</td>
<td valign="top">
<img src="docs/assets/readme/screenshots/audit-receipts.png" alt="Audit events and signed device receipts">
<p><b>Audit receipts</b><br><sub>Append-only application events beside cryptographically signed receipts returned by registered computers.</sub></p>
</td>
</tr>
<tr>
<td valign="top">
<img src="docs/assets/readme/screenshots/cyberguard.png" alt="CyberGuard detection capability map with ATT&CK techniques">
<p><b>CyberGuard</b><br><sub>What Rori can see of an attack, what it cannot, and which rules map to which ATT&CK technique.</sub></p>
</td>
<td valign="top">
<img src="docs/assets/readme/screenshots/project-overview.png" alt="Project Overview with project cards">
<p><b>Project Overview</b><br><sub>Every project with its purpose, website and delivery state, ready to receive work.</sub></p>
</td>
</tr>
</table>

<table>
<tr>
<td width="34%" valign="top" align="center">
<img src="docs/assets/readme/screenshots/mobile.png" alt="Mobile Mission Control on a phone" width="260">
</td>
<td width="66%" valign="top">

### Mission control on your phone

`/mobile` is a phone-first workspace for the same control plane: see what is
running, start new work, decide on approvals and check your computers.
For access away from home, put Rori behind one HTTPS control domain (Caddy, a
load balancer or Tailscale Serve).

### Or from the terminal

```sh
export RORI_API_TOKEN=...            # printed by ./setup.sh
go run ./cmd/rori -prompt "Review the retry logic in internal/durable"
```

Run `rori` with no flags for an interactive session with `/runs`, `/jobs`,
`/devices`, `/budget` and `/cancel`. A timeout detaches the CLI without
cancelling the run.

</td>
</tr>
</table>

<sub>Screenshots come from a local installation. Personal identifiers have been replaced, and the Approvals screen shows a sample pending proposal.</sub>

## How a run works

<p align="center">
  <img src="docs/assets/readme/how-it-works.svg" alt="How a Rori run works: objective, plan, specialists, critic review, human approval, computer agent, all checkpointed by Temporal and PostgreSQL" width="100%">
</p>

1. **Objective.** You submit work from the console, the CLI, your phone or a
   saved work brief. The API writes the run and a pending workflow command in
   one PostgreSQL transaction.
2. **Plan.** The outbox dispatcher starts a Temporal workflow with a stable ID.
   The executive agent splits the objective into bounded jobs with explicit
   success criteria.
3. **Specialists.** Research and engineering jobs run on the model the routing
   policy picks for that role and difficulty. Each call is admitted against
   budgets before it is sent.
4. **Critic review.** An independent critic scores each result. A *revise*
   verdict sends the job back with the critic's findings.
5. **Human approval.** A command for a computer, or a call to an outside
   system, becomes an immutable proposal. Nothing runs until an authenticated
   person approves that exact proposal.
6. **Computer agent.** The registered computer pulls the approved job over
   outbound HTTPS, runs only the granted capability inside its workspace and
   returns a signed receipt.

The executive then synthesizes one answer from the reviewed evidence. If the
worker dies at any point, Temporal resumes the workflow from its last
checkpoint, and the outbox and idempotency keys make sure no step runs twice.

## Quick start

**Requirements:** Docker with Docker Compose v2. Go 1.25+ and Node.js 24 are
needed only if you develop outside the containers.

```sh
git clone https://github.com/OlegGitH/Rori.git
cd Rori
./setup.sh
```

`setup.sh` generates local secrets in `.env`, starts PostgreSQL, Redis,
Temporal, the API, the workers and the console, runs a health check, and prints
a sign-in token. It is safe to run again: credentials and data are kept.

Then:

1. Open **http://127.0.0.1:3000/login** and sign in with the printed token.
2. Add a model provider key under **Settings → Credential vault** and test it.
3. Launch a mission under **Work → Runs**, or plan one in the **Work inbox**.
4. Optional: connect a computer under **Agents → Computers**.

```sh
make start     # start an existing installation
make status    # check every service and endpoint
make logs      # follow API and workflow-worker logs
make down      # stop services, keep data
make backup    # back up the database
```

To reach Rori from another computer over Tailscale, run `./setup.sh --remote`.
See the [operator guide](docs/operator-guide.md) for remote access, users,
backups and upgrades.

## Architecture

<p align="center">
  <img src="docs/assets/readme/architecture.svg" alt="Rori architecture: clients, private control plane with console, API, PostgreSQL, Redis, Temporal and worker, plus computer agents and model providers" width="100%">
</p>

PostgreSQL answers **what the application knows**: users, runs, jobs, results,
evidence, decisions, approvals and device receipts. Temporal answers **what
execution remains scheduled or retryable**. The outbox bridges the two, so
application state and the workflow command it implies are always committed
together.

| Component | Responsibility |
| --- | --- |
| [`cmd/rorid`](cmd/rorid) | API, workflow worker, migrations and health checks in one Go binary |
| [`cmd/rori`](cmd/rori) | Terminal client with idempotent submission and run tracing |
| [`cmd/rori-device`](cmd/rori-device) | Resident computer agent for macOS, Linux and Windows |
| [`internal/durable`](internal/durable) | Temporal workflows, activities and outbox dispatchers |
| [`internal/state`](internal/state) | PostgreSQL repositories, row-level security and embedded migrations |
| [`internal/agents`](internal/agents) | Role instructions and strict tool and output schemas |
| [`internal/provider`](internal/provider) | Model provider adapters with typed error classification |
| [`internal/vault`](internal/vault) | Credential envelopes: local AES-GCM or Cloud KMS |
| [`web/src`](web/src) | Next.js Mission Control console |
| [`agentreconcile`](agentreconcile) | Standalone service that verifies whether an agent's API action really happened |

Read the full [architecture](docs/architecture.md), the
[domain model](docs/domain-model.md) and
[execution and recovery](docs/execution-and-recovery.md). For the whole system
on one page, see the [architecture atlas](docs/architecture/README.md), and for
the applications built on Rori, the [projects overview](docs/projects/README.md).

<details>
<summary><b>Repository layout</b></summary>

```text
cmd/                  Go entry points: rorid, rori, rori-device, rori-connector, cyberguard-agent
internal/             Backend packages: api, durable, state, agents, provider, device, vault, sentinel, ...
web/src/              Mission Control console (Next.js App Router)
web/<app>/            Example applications Rori manages as projects (radar, inbox, investment-lab, ...)
agentreconcile/       Standalone action-verification service with its own README and tests
deploy/               PostgreSQL and Temporal initialization, Terraform for a managed deployment
docs/                 Operator, architecture, security and per-application documentation
scripts/              Setup, diagnostics, backup, testing and reporting
```

</details>

## Project status

Rori is **pre-1.0** (version 0.2.x). It runs as a private, single-host
installation. It is not yet offered as a hosted service, and the managed cloud
deployment in `deploy/terraform` has not been certified.

What specialists can do in this release:

- read files and run **approved** commands on registered computers;
- read public web pages and GitHub repositories (GET only) on hosts you allow;
- change an outside system only through an MCP tool an administrator pinned, or
  through ticket and refund actions verified by AgentReconcile. Each change is
  journalled, approved and sent at most once.

They have no browser or login automation. Every console screen is labelled
**Operational**, **Derived**, **Demonstration** or **Planned**, so you can see
which data is live. Release blockers and the evidence still required are tracked
in [P0 release hardening](docs/p0-release-hardening.md) and the
[completion plan](docs/completion-plan.md). What changed in each version is in
the [changelog](CHANGELOG.md).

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

## Documentation

| Topic | Read |
| --- | --- |
| Install, operate and upgrade | [Operator guide](docs/operator-guide.md) · [Operations](docs/operations.md) |
| How it is built | [Architecture](docs/architecture.md) · [Architecture atlas](docs/architecture/README.md) · [Domain model](docs/domain-model.md) · [Execution and recovery](docs/execution-and-recovery.md) |
| Applications | [Projects overview](docs/projects/README.md) |
| Security model | [Security and authority](docs/security-and-authority.md) · [Threat model](docs/security/threat-model.md) |
| Clients and API | [API and clients](docs/api-and-clients.md) · [Web console](docs/web-console.md) |
| Agents and computers | [Computer agents](docs/computer-agents.md) · [Alien agents](docs/alien-agents.md) · [Model providers](docs/model-providers-and-token-efficiency.md) |
| Teams | [Tenants, roles and shared projects](docs/tenancy.md) · [Notifications](docs/notifications.md) |
| Quality | [Testing](docs/testing.md) |
| Help and changes | [Support](SUPPORT.md) · [Changelog](CHANGELOG.md) · [Production roadmap](docs/production-roadmap.md) |
| Everything else | [Documentation index](docs/README.md) |

The same documentation is built into the console under **Settings → Docs**.

## Contributing

Contributions are welcome: bug reports, documentation, tests and code. Read
[CONTRIBUTING.md](CONTRIBUTING.md) for the development setup and the checks a
pull request must pass. In short:

```sh
make test        # Go unit tests with the race detector
make vet         # go vet
make web-check   # console docs check, unit tests, typecheck, lint and build
```

Everyone taking part is expected to follow the [code of conduct](CODE_OF_CONDUCT.md).

## Security

Please do not open public issues for vulnerabilities. Report them privately
as described in [SECURITY.md](SECURITY.md).

<details>
<summary><b>About the names</b></summary>

The product is **Rori**; the Go module is `paro`. Rori was previously called
JARVIS. Commands (`rori`, `rorid`, `rori-device`) and settings (`RORI_*`) use
the product name. A setting still supplied as `JARVIS_*` keeps working and is
reported in the log, and `scripts/rename-env.sh` renames the keys in an env
file. Identifiers that existing data and installed agents depend on keep the
old name: the database role and functions, Temporal workflow and queue names,
device signature headers and the installed device service. See
[the upgrade note](docs/operator-guide.md#upgrading-from-jarvis-names).

</details>

## License

Rori is licensed under the [Apache License 2.0](LICENSE). AgentReconcile in
[`agentreconcile/`](agentreconcile) is a separate Go module under the same
license.
