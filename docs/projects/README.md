# Created projects overview

Reviewed **24 November 2026** against source revision **`f811e40`**, saved project
records and the later CyberGuard delivery evidence.

[Open the infographic — SVG](../assets/projects/rori-projects-overview.svg)
· [Full-resolution PNG](../assets/projects/rori-projects-overview.png)
· [Poster PDF](../assets/projects/rori-projects-overview.pdf)
· [A3 landscape PDF](../assets/projects/rori-projects-overview-a3.pdf)

![Overview of the 11 created Rori projects](../assets/projects/rori-projects-overview-preview.png)

## What is included

The overview contains **11 created projects**: Rori itself, nine project
applications and AgentReconcile. Archived website/acceptance test fixtures are
excluded. The three groupings describe purpose; they do not introduce new
permissions, integrations or execution dependencies.

| Group | Project | Reference | Version found in source | Created capabilities |
| --- | --- | --- | --- | --- |
| Shared platform | Rori v1.0 | PRJ-001 | Console 0.2.38 | Durable work, model routing, human approvals, project context, reviewed Alien handoffs and audit |
| Research and intelligence | World Future Radar | PRJ-003 | 0.2.0 | Science library, source checks, editorial review, forecast catalog and revision/publication controls |
| Research and intelligence | Fly-Brain NeuroAI | PRJ-004 | 0.1.2 | Persisted research-idea workspace with editing, import/export and versioned saves |
| Research and intelligence | Investment Idea Lab | PRJ-006 | 0.2.7 | Investment hypotheses, strategy library, market/news views, read-only adapters and research tasks |
| Research and intelligence | Citizen Scientist Lab | PRJ-010 | 0.3.0 | Research records, protocols, local experiments, manuscripts, project files and bibliography |
| Capture and build | Telegram Intelligence Inbox | PRJ-005 | 0.2.0 | Polling bot, provenance/history, manual tags, search and frozen Markdown exports |
| Capture and build | IncomeManager | PRJ-009 | 0.2.1 | Opportunity scenarios, tracked work, pilot evidence and gated storefront/payment integration |
| Capture and build | Mobile App Studio | PRJ-012 | 0.1.3 | Idea intake, scoped assessment, exact approval decisions, prototype handoffs and release prerequisites |
| Capture and build | Agent Plugin Studio | PRJ-013 | 0.1.2 | Plugin ideas, reviewed prompts, tracked implementation, deployment plans and the Health Sentinel library |
| Protect and execute | CyberGuard | PRJ-023 | 0.2.0 | Security observations, cases, evidence, investigations and approved application-gateway policy/receipt controls |
| Protect and execute | AgentReconcile | PRJ-014 | 0.2.0 | Durable operation journal, external-effect verification and GitHub-ticket/Stripe-refund connector code |

## How the inventory was verified

The saved **11 November 2026** project snapshot at
`.paro/restart-20261111/projects.json` contains ten active projects, including
AgentReconcile. The CyberGuard creation record in
`artifacts/cyberguard-20261114/summary.json` identifies **PRJ-023**. Its subsequent
15 November delivery report and [CyberGuard documentation](../cyberguard.md)
describe the local operational foundation. The union yields eleven distinct
created projects.

This corrects the older nine-project scope in
[the October portfolio campaign](../portfolio-production-readiness.md), which
predates AgentReconcile and CyberGuard. AgentReconcile is an independently
deployable backend service with an optional Rori connector; it is not counted
among the nine satellite web applications.

The generated [inventory](../assets/projects/project-inventory.json) preserves
only the non-sensitive project fields used by the infographic, including
references, purpose, source versions, dated development/deployment labels and
source locations. Regeneration needs no private credentials or private snapshot
files.

## Reading versions and status

**CODE** identifies the version in the current application's `package.json` or
server/CLI version constant. Rori's shown version is specifically the console
package version. A source version is not a deployment attestation.

**Saved stage** comes from the 11 November snapshot. The original `online`
deployment label is displayed as **local online**, because the saved application
origins point to this computer. `ready`, `review`, `development` and `testing`
remain the saved development labels; they do not establish production release
or completed acceptance. AgentReconcile was recorded as `not_deployed`.
CyberGuard instead shows its separately dated local-foundation evidence.

During this read-only scan, the API health endpoint returned **503**, the project
endpoint required authentication, and Docker did not respond within the bounded
check. Current saved projects and uptime therefore could not be refreshed from
the running system. The illustration retains the known dates rather than
presenting old `online` fields as live observations. No services were started,
restarted or reconfigured.

## Capability boundaries

The infographic names implemented code and saved workspaces. It does not assert
that optional credentials, sensors, data feeds or deployment paths are currently
connected. Important project-specific boundaries remain:

- Radar source checks and editorial review are distinct from independent factual
  verification; its forecast demonstration catalog is labelled in the product.
- Fly-Brain persists research ideas; it does not perform neuroscience experiments.
- Investment Idea Lab remains a research application with read-only account/data
  adapters, without an order-execution endpoint.
- Scientist Lab distinguishes synthetic fixtures from measured local process
  experiments and independently supplied evidence.
- Telegram Inbox's current pilot uses manual tagging and search. Customer
  validation and payments are separate from implemented intake/export code.
- IncomeManager's scenarios are hypotheses; configured storefront and payment
  code do not establish live sales or income.
- Mobile App Studio and Plugin Studio support reviewed implementation work;
  a saved handoff does not establish a signed native app, host installation or
  marketplace release.
- CyberGuard requires configured sources and gateways for actual observation
  and enforcement; its local controls do not establish general OS isolation.
- AgentReconcile's connector code and journal do not establish a configured live
  provider or deployed service. Ambiguous effects require explicit resolution.

## Source locations

| Project | Product documentation | Implementation / version |
| --- | --- | --- |
| Rori | [Product overview](../../README.md), [architecture atlas](../architecture/README.md) | [Console package](../../web/package.json), [service assembly](../../cmd/rorid/service.go) |
| World Future Radar | [Guide](../world-future-radar.md), [release notes](../../web/radar/README.md) | [Package](../../web/radar/package.json) |
| Fly-Brain NeuroAI | [Guide](../fly-brain.md) | [Server](../../web/fly-brain/server.mjs) |
| Investment Idea Lab | [Guide](../investment-idea-lab.md) | [Package](../../web/investment-lab/package.json) |
| Citizen Scientist Lab | [Guide](../citizen-scientist-lab.md) | [Package](../../web/scientist-lab/package.json) |
| Telegram Intelligence Inbox | [Pilot guide](../telegram-inbox-pilot.md) | [Package](../../web/inbox/package.json) |
| IncomeManager | [Guide](../income-manager.md), [storefront](../digital-storefront.md) | [Package](../../web/income-manager/package.json) |
| Mobile App Studio | [Guide](../mobile-app-studio.md) | [Package](../../web/mobile-studio/package.json) |
| Agent Plugin Studio | [Guide](../agent-plugin-studio.md) | [Package](../../web/plugin-studio/package.json), [Health Sentinel library](../../web/plugin-studio/plugins/health-sentinel/README.md) |
| CyberGuard | [Guide](../cyberguard.md) | [Server](../../web/cyberguard/server.mjs) |
| AgentReconcile | [Project guide](../../agentreconcile/README.md) | [CLI / service version](../../agentreconcile/cmd/agentreconcile/main.go), [Rori connector](../../internal/reconcile/reconcile.go) |

## Regeneration

```sh
python3 scripts/generate_rori_projects_infographic.py
node scripts/render_rori_projects_infographic.mjs
```

The generator uses Python's standard library and reads version identifiers from
the existing source files. It preserves a curated, dated record snapshot for
project creation and saved stages. Update that snapshot deliberately when newer
project evidence becomes available.

The renderer uses the existing web Playwright/Sharp dependencies to check all
project labels against their bounds and export SVG-derived PNG and PDF files.
[Validation results](../assets/projects/validation.json) record project and label
counts. The picture was also visually inspected for hierarchy, connector
placement and readable project descriptions.
