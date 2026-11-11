# Paro / Rori

**Rori is a self-hosted control plane for AI agents that keeps their work
durable, reviewable and under human authority.** You give it an objective. It
plans the work, runs research and engineering specialists, has an independent
critic review every result, and resumes after a crash or restart without losing
or repeating finished steps. Anything that touches a computer waits for an exact
human approval.

It is for one owner or a small team who want agents to do long-running work on
their own machines, with an audit trail, budgets and approvals instead of an
open-ended chat loop.

```text
CLI / console → API → PostgreSQL outbox → Temporal workflow → Go worker
                                      Executive
                                   ↙      ↓       ↘
                             Research  Engineering  Critic
                                   ↘      ↓       ↙
                                durable answer
```

## What is in this repository

| Part | What it is | Status |
| --- | --- | --- |
| **Rori core** ([`cmd/`](cmd/), [`internal/`](internal/)) | Go API and worker on PostgreSQL and Temporal: durable runs, specialists and critics, approvals, audit events, credential vault, model routing with budgets | Works on one host; version 0.2 |
| **Mission Control** ([`web/src/`](web/src/)) | Next.js console for missions, projects, approvals, computer agents, users and documentation | Works locally; modules without a backend say so in the interface |
| **Computer agents** ([`cmd/rori-device/`](cmd/rori-device/)) | Signed resident agents for macOS, Linux and Windows that pull approved jobs over outbound HTTPS | Works locally and over Tailscale |
| **AgentReconcile** ([`agentreconcile/`](agentreconcile/)) | A separate, standalone service that verifies whether an agent's API action really happened and prevents unsafe duplicate retries | Version 0.2 MVP with its own README, tests and Apache 2.0 licence |
| **Project applications** (`web/radar`, `web/investment-lab`, `web/income-manager` and six others) | Separate apps that Rori manages as projects; they exercise the platform and are not part of the core product | Local prototypes; see the [production campaign](docs/portfolio-production-readiness.md) |

## Status

Rori runs as a private, single-host installation. It is not yet deployed as a
hosted service: the release blockers and the evidence still required are
tracked in [P0 release hardening](docs/p0-release-hardening.md) and the
[completion plan](docs/completion-plan.md). Specialists can read files and run
approved commands on registered computers, and read public web pages on hosts
you allow. They have no browser, login or other external-action tools in this
release.

## Quick start

You need Docker Desktop with Docker Compose. Go and Node.js are needed only for
development outside the containers.

```sh
./setup.sh
```

This generates local secrets, starts PostgreSQL, Temporal, the API, the workers
and the console, and opens `http://127.0.0.1:3000/login`. Running it again keeps
your credentials and data. Then add a model provider key under **System →
Credential Vault** and launch a mission under **Control → Missions**.

```sh
make start       # start the existing installation
make status      # check every service and endpoint
make logs        # follow API and workflow-worker logs
make down        # stop services while preserving data
```

## Names

The product is **Rori**; the repository and Go module are **Paro**. Rori was
previously called JARVIS. Commands (`rori`, `rorid`, `rori-device`) and
settings (`RORI_*`) now use the product name. A setting still supplied as
`JARVIS_*` keeps working and is reported in the log; `scripts/rename-env.sh`
renames the keys in an env file. Identifiers that existing data and installed
agents depend on keep the old name: the database role and functions, Temporal
workflow and queue names, device signature headers, and the installed device
service. See [the upgrade note](docs/operator-guide.md#upgrading-from-jarvis-names).

## Documentation

- [Operator guide](docs/operator-guide.md): setup, console, users, remote
  access, computer agents, vault, CLI, backups and development checks
- [Documentation index](docs/README.md): architecture, domain model, durable
  execution, security, API, testing and every application
- [Architecture](docs/architecture.md) and
  [security and authority](docs/security-and-authority.md)
- [Alien Agent guide](docs/alien-agents.md): connect Codex, Claude Code, Gemini
  CLI or another client to scoped tasks
- [AgentReconcile](agentreconcile/README.md) and
  [how it compares](agentreconcile/docs/comparison.md) with workflow engines and
  agent frameworks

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

## License

The Rori platform is private and carries no licence. `agentreconcile/` is a
separate module under the Apache License 2.0; see
[its LICENSE](agentreconcile/LICENSE).
