# Rori documentation

## Product name and compatibility

Rori was previously called JARVIS. Release 0.2.2 updates the website, mobile
installation name, current agent labels and instructions for new runs.
Your existing projects, credentials and sessions continue to work. Historical
messages and audit records keep their original content.

Deployment settings are named `RORI_*` and the commands are `rori`, `rorid`
and `rori-device`. A setting still supplied under its former `JARVIS_*` name
keeps working and is listed in the service log. The database role and
functions, device signature headers, the installed device service, cookies,
documentation URLs and Temporal workflow names keep their established
identifiers; see the
[upgrade note](operator-guide.md#upgrading-from-jarvis-names).

Use [Mobile Mission Control](/docs/mobile-control) to manage saved projects, tasks, approvals and computers from your phone. The mobile workspace is `/mobile`; actual phone access needs a reachable HTTPS deployment.

This directory documents the current Rori implementation and the boundary
between operational features, derived views, demonstrations, and planned work.

## Start here

| Document | Purpose |
| --- | --- |
| [Operator guide](operator-guide.md) | Setup, console, user access, remote access, computer agents, vault, CLI, backups and development checks |
| [Project notifications](notifications.md) | Send a project's events to email, Telegram, a signed webhook or an API call: setup, categories, delivery guarantees and security |
| [Tenants, roles and shared projects](tenancy.md) | Create and limit organizations, suspend them, choose which projects each tenant sees, role table and go-live checklist |
| [Production roadmap](production-roadmap.md) | Four-week plan to a private production launch on 11 December 2026: decisions, weekly goals, go/no-go checklist and risks |
| [Completion plan](completion-plan.md) | The ordered program to finish everything: release candidate, hosted pilot, beta, v1.0 and all nine projects |
| [P0 release hardening](p0-release-hardening.md) | Current release-blocker corrections, test evidence and the certification still required |
| [Portfolio production campaign](portfolio-production-readiness.md) | Current nine-project completion tasks, actual worker, verification queue and production gates |
| [Agent Plugin Studio](agent-plugin-studio.md) | Separate plugin idea board, reviewed prompts, Rori tasks, anticipated value and deployment gates |
| [Digital storefront setup](digital-storefront.md) | Stripe test credentials, signed webhooks, exact-content publication and paid downloads |
| [IncomeManager](income-manager.md) | Separate private income-opportunity app, explicit PLN scenarios, Rori research and implementation tasks |
| [Rori working rules](jarvis-working-rules.md) | Standing team instructions, version bumps, deployment evidence, frozen context and authority boundaries |
| [Hosting rollout plan](hosting-rollout-plan.md) | Full VPS/GCP comparison, app addresses, implementation sequence, costs, migration, recovery and acceptance checks |
| [First deployed release](first-deployed-release.md) | Historical architecture/release design; use the current portfolio campaign for project status |
| [Architecture](architecture.md) | Processes, trust boundaries, deployment, and request flow |
| [Domain and data model](domain-model.md) | Durable records, identifiers, state machines, and invariants |
| [Execution and recovery](execution-and-recovery.md) | Temporal workflows, model checkpoints, outbox delivery, cancellation, and retries |
| [Model providers and token efficiency](model-providers-and-token-efficiency.md) | Provider routing, governed Perplexity search, caching, and compression guidance |
| [CyberGuard](cyberguard.md) | Separate cyber-defense project: evidence-backed investigation, threat anticipation, approved protection and implementation plan |
| [Security and authority](security-and-authority.md) | Users, roles, credentials, device identity, approvals, and current limitations |
| [API and clients](api-and-clients.md) | HTTP resources, authentication, idempotency, CLI, and browser adapters |
| [Web console](web-console.md) | Route inventory and the source of truth behind every major screen |
| [Operations](operations.md) | Setup, startup, shutdown, upgrades, backup, restore, and diagnosis |
| [Testing](testing.md) | Test layers, reports, coverage, and recovery validation |
| [Computer agents](computer-agents.md) | macOS/Linux provisioning, identity, service operation, and removal |
| [Alien Agents](alien-agents.md) | Connect external assistants, persist project context, checkpoint work, transfer tasks and review contributions |
| [Delivery scope](delivery-scope.md) | Readiness, missing capabilities, phases, and release gates |
| [Demo video](demo-video.md) | Demo production and narration instructions |

## Documentation truth labels

The console and these documents use four implementation labels:

- **Operational**: backed by a durable API and enforced by production code.
- **Derived**: calculated from operational records but not stored as its own
  domain model.
- **Demonstration**: purpose-built UI using fixed example data. It does not
  report actual system state or enforce a control.
- **Planned**: route and module description exist, while implementation has not
  started or is incomplete.

An enterprise control interface must not present demonstration data as a live
finding. The machine-readable registry in `web/src/config/module-status.ts`
classifies console routes. Operational labels describe implemented code, not
cloud certification or complete security coverage.

## Product boundary

The current installation is a local control-plane pilot with organization-aware
records and authorization, durable conversational execution, resumable
specialists, project context, provider credentials, signed computer jobs and
scoped Alien collaborators. Security findings, incidents and containment have
implemented foundations; general policy, independent epistemic verification
and objective ownership remain incomplete. External identity, comprehensive
tenancy, recovery and SaaS certification remain release gates. See the
[completion plan](completion-plan.md) for the current sequence and
[P0 release hardening](p0-release-hardening.md) for current evidence.

- [Citizen Scientist Lab](citizen-scientist-lab.md) — Separate private research workspace, scientific safeguards, experiments and replay.

- [Choose an API and understand usage](api-selection-and-usage.md): guided selection, connection verification, tokens, cost, budget notices and provider quota.

- [Events and notifications](events-and-notifications.md): event history, provider usage, personal read state and notification preferences.

- [Execution queues: task chunks and time windows](execution-queues.md)

- [Mobile App Studio: ideas, assessment and release gates](mobile-app-studio.md)

- [Telegram Inbox: bot setup, interviews and income pilot](telegram-inbox-pilot.md)
