<p align="center">
  <img src="docs/assets/readme/banner.svg" alt="Rori: a self-hosted control plane for AI agents" width="100%">
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: Apache 2.0" src="https://img.shields.io/badge/license-Apache--2.0-a87955?style=flat-square"></a>
  <a href="https://github.com/OlegGitH/Rori/actions/workflows/test.yml"><img alt="Test" src="https://img.shields.io/github/actions/workflow/status/OlegGitH/Rori/test.yml?branch=main&label=test&style=flat-square"></a>
  <img alt="Status: pre-1.0" src="https://img.shields.io/badge/status-pre--1.0-e0b675?style=flat-square">
</p>

<p align="center">
  <a href="https://oleggith.github.io/Rori/">Website</a> ·
  <a href="#try-it-without-an-api-key">Try it</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="CONTRIBUTING.md">Contribute</a> ·
  <a href="https://github.com/OlegGitH/Rori/discussions">Discussions</a>
</p>

**Rori is a self-hosted control plane for AI agents.** You give it an objective.
An executive agent plans it, specialist agents do the work, and a separate critic
reviews the result. If an agent wants to run a command on one of your computers,
it stops and waits until a person approves that exact command.

<p align="center">
  <img src="docs/assets/readme/demo.gif" alt="Recording: a mission is planned and reviewed, then one exact command is approved, runs once and returns a signed receipt" width="100%">
  <br>
  <sub>The real console, slightly sped up, with a simulated model.</sub>
</p>

It is for developers and small teams who want agents to do long-running work on
their own machines, and want to know what was done and who allowed it.

What makes it different:

- **Exact approvals.** You approve one immutable proposal, identified by its
  SHA-256 hash. It runs once. A changed command needs a new approval.
- **Runs survive crashes.** Runs are Temporal workflows with checkpoints in
  PostgreSQL. After a crash or a deploy, work continues from the last saved step.
- **A separate critic.** Another agent, with its own instructions and optionally
  another provider's model, scores every specialist result. You can overrule it.
- **Computers with no open port.** The agent on your machine connects outward,
  signs its requests and does only what you granted.
- **Budgets checked before spending.** Each model call is estimated and admitted
  against run, daily, monthly and provider limits before it is sent.

<p align="center">
  <img src="docs/assets/readme/screenshots/approvals.png" alt="Approval screen with the exact pending command, its target, policy and full proposal hash" width="100%">
  <br>
  <sub>A command waiting for a decision. You approve the exact command shown, once.</sub>
</p>

## Try it without an API key

You need Docker with Compose 2.24.4 or newer.

```sh
git clone https://github.com/OlegGitH/Rori.git
cd Rori
make demo
```

The demo uses a **simulated model**. Its answers are canned, so it shows the
workflow and not the quality of a real model. It runs one mission through a
specialist and the critic, then prints the console address and a sign-in token.
`make demo-stop` removes it.

## Quick start with a real model

```sh
./setup.sh
```

The script creates local secrets, builds and starts the services, checks their
health and prints a sign-in token. The first build takes several minutes. You can
run it again safely: it keeps your credentials and data.

1. Open <http://127.0.0.1:3000/login> and sign in with the token.
2. Add a provider key under **Settings → Credential vault** and test it. An OpenAI
   key works with the default routes; for others, see [model providers](docs/model-providers.md).
   [Local models](docs/model-providers.md#local-models), such as those in Ollama, need no
   key. That route is new and experimental.
3. Start work under **Work → Runs → Launch mission**.
4. Optional: connect a computer under **Agents → Computers**.

`make status` checks the services, `make down` stops them and keeps your data.
[Getting started](docs/getting-started.md) walks through a first run and a first
approved command.

## How a run works

<p align="center">
  <img src="docs/assets/readme/how-it-works.svg" alt="Objective, plan, specialists, human approval, computer agent and critic review, with every step checkpointed" width="100%">
</p>

1. The API saves your objective and the command to start it in one database
   transaction, so an accepted run is not lost.
2. The executive splits the objective into bounded jobs with success criteria.
3. Specialists can read saved records, public pages and GitHub repositories on
   hosts you allow, and files in a registered computer's workspace.
4. A command, or by default a call to an MCP tool, becomes a proposal and waits
   for a person. The computer returns a signed receipt.
5. The critic scores the result. The executive can commission a revision, then
   writes one answer.

A finished step is never repeated. A model request that was in flight during a
crash may be sent again, because nobody saved its answer. A call to an outside
system in the same position is recorded as `unknown` and is **not** retried.

| Runs | Phone |
| --- | --- |
| ![Two completed missions with their jobs and result](docs/assets/readme/screenshots/missions.png) | <img src="docs/assets/readme/screenshots/mobile.png" alt="The console on a phone" width="260"> |
| Each run with its model routing, jobs, reviews and result. | The same control plane at `/mobile`: check runs and decide approvals. |

| Agent Court | Computers |
| --- | --- |
| ![Critic verdicts with scores and findings](docs/assets/readme/screenshots/agent-court.png) | ![A registered computer with its capabilities](docs/assets/readme/screenshots/computer-agents.png) |
| The critic's verdicts. Overturn one and the router learns from your score. | A registered computer, its key fingerprint and what it may do. |

<sub>Screenshots come from a local installation running the simulated model.</sub>

## What it cannot do yet

- Rori is **pre-1.0**. APIs, settings and schemas can change between versions.
- The supported setup is **one host** with Docker Compose. The Terraform files in
  `deploy/terraform` have not been proven in production.
- Agents have **no browser automation**: no logins, forms or JavaScript pages.
- There has been **no independent security audit** or penetration test.
- An approved command runs with the full rights of the agent's operating-system
  account. The workspace limit covers file reads, not what a command does.
- The critic is a model and can be wrong. Its verdict is advice, not a gate.
- Prompt-injection screening uses rules and will miss some attacks.

The full list is in [security and authority](docs/security-and-authority.md#current-security-limitations).

## Is it a fit?

| Approach | Good at | What Rori adds or costs |
| --- | --- | --- |
| Chat assistant or coding agent in a terminal | Fast interactive work, one person watching | Work continues when you leave, with approvals and history. Slower to start. |
| Agent framework or library | Full control inside your own program | A running system with a console and an API. Less flexible. |
| Workflow engine on its own | Reliable execution of code you write | Planning, review, budgets and approvals on top. More opinionated. |
| Hosted agent platform | Nothing to operate | You keep the records and keys. You also run the services. |

If you want quick edits in one repository, use a coding agent directly. Rori can
also hand scoped tasks to Codex, Claude Code or Gemini CLI as
[alien agents](docs/alien-agents.md).

## Architecture

<p align="center">
  <img src="docs/assets/readme/architecture.svg" alt="Clients, the private control plane, computers and model providers" width="100%">
</p>

PostgreSQL holds what the application knows. Temporal holds what still has to run.
Redis holds rate limits and provider leases. The backend is Go and the console is
Next.js.

| Path | What it is |
| --- | --- |
| [`cmd/rorid`](cmd/rorid) | API, worker, migrations and health check in one binary |
| [`cmd/rori`](cmd/rori) | Terminal client |
| [`cmd/rori-device`](cmd/rori-device) | Computer agent for macOS, Linux and Windows |
| [`cmd/rori-connector`](cmd/rori-connector) | Supervisor for signed-in coding CLIs |
| [`internal/durable`](internal/durable) | Workflows, activities and outbox dispatch |
| [`internal/state`](internal/state) | Repositories, row-level security and migrations |
| [`web/src`](web/src) | Console |

## Documentation

- Use it: [getting started](docs/getting-started.md), [web console](docs/web-console.md), [model providers and budgets](docs/model-providers.md), [computer agents](docs/computer-agents.md), [alien agents](docs/alien-agents.md), [notifications](docs/notifications.md)
- Run it: [operator guide](docs/operator-guide.md), [organizations and roles](docs/tenancy.md)
- Understand it: [architecture](docs/architecture.md), [execution and recovery](docs/execution-and-recovery.md), [security and authority](docs/security-and-authority.md), [threat model](docs/threat-model.md)
- Build on it: [API and clients](docs/api-and-clients.md), [testing](docs/testing.md)

## Roadmap

Next steps, in rough order and without dates:

1. Published, signed binaries and container images, so installing needs no build.
2. MCP servers that require credentials.
3. Permissions per project, and approvals that need a second person.
4. OpenTelemetry export.
5. An independent security review before 1.0.

## Contributing

Bug reports, documentation, tests and code are welcome. [CONTRIBUTING.md](CONTRIBUTING.md)
starts with a [first contribution in 15 minutes](CONTRIBUTING.md#your-first-contribution-in-15-minutes)
and lists [good first issues](CONTRIBUTING.md#good-first-issues). [Governance](GOVERNANCE.md)
explains how decisions are made. Questions are welcome in
[discussions](https://github.com/OlegGitH/Rori/discussions).
For help, see [SUPPORT.md](SUPPORT.md). Report vulnerabilities privately, as
described in [SECURITY.md](SECURITY.md). Changes are in the [changelog](CHANGELOG.md).

Some identifiers still say `jarvis`, the project's former name. The
[operator guide](docs/operator-guide.md#names-that-still-say-jarvis) explains why.

## License

[Apache License 2.0](LICENSE). Licences of the software Rori includes are in
`THIRD_PARTY_LICENSES.txt`, for the [programs](THIRD_PARTY_LICENSES.txt) and the
[console](web/THIRD_PARTY_LICENSES.txt).
