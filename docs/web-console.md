# Web console

## Data architecture

The console uses a typed service boundary rather than importing mock fixtures
directly into operational pages.

```mermaid
flowchart LR
    UI[Feature component] --> Hook[ControlPlaneProvider]
    Hook --> Browser[Browser service]
    Browser --> Route[Next.js server route]
    Route --> API[Go API]
    API --> DB[(PostgreSQL)]
```

The snapshot route reads runs, jobs, decisions, approvals, sessions, results,
evidence, artifacts, devices, device jobs, signed device receipts, and events. A mapper converts these
records into shared view types used by Dashboard, Agents, Missions, Activity,
Approvals, Passports, Decisions, Evidence, Provenance, Traces, Replay, Audit,
Reputation, and the Execution Network.

The provider polls every five seconds. Mutations call a typed server route and
then refresh the snapshot.

Before the first successful response, every record collection and total is
empty. An unavailable backend keeps the last saved snapshot and clearly marks
it offline; it does not substitute demonstration data. Request failures appear
in an alert above the workspace. Failed operator actions remain visible until
dismissed or another action starts; a healthy polling response does not erase
them. Failed readiness checks offer a retry and mark any retained result stale. Blocked browser storage does not prevent
project selection or turn a successful API response into an outage.

Identity and time-window filters refresh immediately. Responses to older
selections cannot overwrite the latest selection. Navigation groups and
subgroups can collapse even when they contain the current page.

The dashboard counts only available, enabled models as available. Unknown
profiles remain unverified. Supplied evidence is labeled as supplied material,
and an empty evidence ledger never implies a verified security posture. The
topology shows the orchestrator once and refits on screen-size changes; its
diagram connections illustrate the
execution structure rather than proving live network traffic.

## Project image overview

Open **Control → Overview → Project Overview** (`/project-overview`), or choose **Project overview** in the Command Center's project applications panel. All projects in your active organization appear as image cards, including planned and archived projects. Search by name, reference or description, or filter by project status.

Hover over a card, focus its **Project details** button, or tap it to read the saved description and open the website or project board. Tap again or press Escape to dismiss details. Development stage, version and website status remain visible without hovering. Images are bundled illustrations, not website screenshots or uptime evidence.

Website badges show the recorded deployment state; a configured local link can exist while deployment remains **not deployed**. This page does not perform live uptime probes. Objective progress counts completed versus active/completed objectives for that project; archived objectives are excluded. No objectives means **Not tracked**, not 0% or an inferred delivery percentage. Records refresh every 15 seconds. If refresh fails, retained cards are explicitly marked as the last loaded state. Use the project board or portfolio to update descriptions, website links and operational status.

## Truth-status inventory

### Control

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/dashboard` | Command Center | Derived | Metrics, activity, evidence posture, durable-record counts, and execution topology derive from backend records and can be scoped to a selected project; provider usage and estimated costs come from saved attempts; configured budgets are not provider balances |
| `/project-overview` | Project Overview | Derived | All organization projects, local illustrations, accessible details, saved deployment/development status and objective progress; read-only, no uptime inference |
| `/agents` | Agent Fleet | Derived | One table of the orchestrator, specialist jobs, registered devices and Alien guests, with icon status pills and a *Needs attention* list. Issues come only from saved records: failed runs and jobs, offline/suspended/pending devices, expired or stranded guest leases, reports awaiting review, open security findings and risk scores of 80 or more. Unscored identities show no risk number. When nothing is wrong it says *All clear* and names what could not be checked |
| `/agents/[id]` | Agent detail | Derived/mixed | Uses identity, run, job, result, evidence, artifact, and event records; unsupported authority and security controls are disabled |
| `/devices` | Computer Agents | Operational | Enrollment, status, capabilities, jobs, cancellation, receipts, and command approvals use the API |
| `/alien-agents` | Alien Agents | Operational | Scoped guest registration, versioned project context, checkpoints, successor handover and human review; see the [Alien Agent guide](alien-agents.md) |
| `/projects` | Projects | Operational | Project/objective creation, project dashboard types, and updates use PostgreSQL records |
| `/projects/[projectId]` | Project Status Board | Operational | Aggregates project objectives, work inputs, tasks, missions, specialist jobs, decisions, and computer jobs into linked status columns |
| `/missions` | Mission Control | Operational | Creates sessions/runs, polls status, shows answers, and cancels runs |
| `/topology` | Topology | Derived | Service probes and recent workflow/activity polling; saved provider observations and computer heartbeats have explicit limits |

### Tracked product applications

Mission Control does not render the World Future Radar product routes. The
dashboard's **Project applications** section reads a compact server-side status
view and shows:

- the independent application's health and version;
- persisted domain, event, forecast, and signal counts;
- analysis and dataset status;
- the latest weekly report summary;
- links to the Radar application and its report.

The World Future Radar application runs independently on port 3100 and owns
`/radar`, `/events`, `/predictions`, `/timeline`, `/changes`, and `/reports`.
Its source, build, authentication cookie, shell, health endpoint, Playwright
suite, and container lifecycle are separate from Mission Control.

The full user and operator guide is in [World Future Radar](world-future-radar.md).

### Project workspaces

Use the project selector in the top navigation to switch between the global
control-plane view and a single project. A project-scoped command center filters
runs, specialist jobs, evidence, decisions, events, device jobs, topology, and
record totals by their durable `project_id` relationships. The selection is
stored locally in the browser and can be cleared with **All projects**.

Each project has one dashboard type: `general`, `software_delivery`, `research`,
`security_operations`, or `operations`. The type changes the command-center
title, explanation, and operational emphasis. It does not grant tools, expand
agent authority, change policies, or move records between projects.

Open a project's status board from its portfolio card. The board refreshes every
five seconds and groups persisted records into **Backlog**, **Active**, **Review**,
**Done**, and **Attention**. Every card links to its owning work record or console
module; execution records also link to their mission, trace, or replay when that
relationship exists. Board status is derived from durable record status rather
than maintained as a second copy, so it cannot drift from the backend.

### Governance

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/authority` | Authority | Derived | Resolves what Rori, each specialist role, each computer, and each human role can do from the run template, autonomy settings, tool policies, and device grants; every row names its deciding source |
| `/delegation` | Delegation | Derived | Recent runs as job trees: role, granted tools, tool calls, device actions, approvals, cost, and continuations |
| `/policies` | Policy Enforcement | Derived | Documents the enforced command policy; no policy CRUD or evaluator API |
| `/approvals` | Approval Center | Operational | Reads durable pending approvals and calls authenticated approve/deny APIs |
| `/passports` | Passport Registry | Derived | Presents job/device identity information as passports |
| `/autonomy` | Autonomy | Operational | Edits jobs per run, manager rounds, specialist turns, and computer read/command access; limits are frozen into each new run |

### Trust and epistemics

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/epistemic` | Epistemic Engine | Derived | Counts persisted evidence classifications, results, and linked decisions; contradiction detection and independent verification are labeled planned |
| `/evidence` | Evidence Explorer | Operational/derived | Searches PostgreSQL evidence and resolves result, specialist-job, run, artifact, and decision relations |
| `/decisions` | Decisions | Operational/mixed | Creates proposals, binds supporting records, and performs explicit adoption/rejection/supersession; JSON export works, while signed certificates remain planned |
| `/provenance` | Provenance Explorer | Derived | Resolves evidence through its result, job, run, session, and linked decisions |
| `/agent-court` | Agent Court | Operational | Lists critic verdicts; a person upholds or overturns them, and overturned scores replace the critic score in model-steward learning |

### Security

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/security` | Security Center | Operational | Open findings by source, incidents, quarantines, firewall mode, egress state, and an on-demand sentinel scan |
| `/security/threats` | Threats | Operational | Sentinel findings with acknowledge/resolve and grouping into an incident |
| `/security/incidents` | Incidents | Operational | Incident lifecycle (open, investigating, contained, resolved), linked findings, containment, and audit timeline |
| `/security/quarantine` | Quarantine | Operational | Enforced holds on model routes, tools, computers, and MCP servers with exact restore on release; run and token quarantine is permanent (cancel/revoke) |
| `/security/memory` | Memory Firewall | Operational | Sets the firewall mode applied to every tool result, tests the rules, and lists interceptions |
| `/security/tools` | Tool Security | Derived | Risk, holders, 30-day usage, findings, and gate of every runtime tool; policies are edited in the Tool Registry |
| `/security/supply-chain` | Supply Chain | Operational | Compiled module inventory (SBOM), OSV.dev advisory scan, and computer-agent version drift |

### Observability

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/activity` | Live Activity | Operational/derived | Displays durable events from PostgreSQL through five-second polling |
| `/traces` | Durable Execution Traces | Derived | Displays ordered run events with relative timing and an event inspector; no OpenTelemetry spans |
| `/replay` | Black Box Replay | Derived | Reconstructs saved input, jobs, events, artifacts, answer, and errors; counterfactual execution is disabled and labeled planned |
| `/audit` | Audit Events and Device Receipts | Operational/derived | Displays append-only application events and cryptographically signed computer-agent receipts; generic receipt hash chains remain planned |
| `/reputation` | Execution Reliability | Derived | Calculates completion and failure metrics from persisted runs, jobs, and events without claiming a behavioral reputation score |

### Coordination

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/network` | Execution Network | Derived | Graphs the orchestrator, execution identities, PostgreSQL, Temporal, and registered computers; arbitrary communication-flow telemetry remains planned |
| `/swarm` | Swarm Detector | Derived | Concurrency plus sentinel swarm findings: runaway delegation, repeated identical tool calls, retry storms, rejected-work chains |
| `/social-graph` | Social Graph | Derived | Who works with whom over 7/30/90 days from jobs, reviews, continuations, device jobs, and decisions |
| `/icn` | ICN Fabric | Derived | Every communication channel with 24-hour volume, failures, p50 latency, backlog, and Temporal worker pollers |

### Resources

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/tools` | Tool Registry | Operational | Runtime tool catalog with per-tool policy: enabled, needs approval, or disabled (removed from new runs) |
| `/mcp` | MCP Security | Operational | Registers MCP servers, discovers tools, pins tool contracts, and flags schema or description drift; agents do not call MCP tools |
| `/models` | Models | Operational | Model steward profiles, prices, modes, routing policies, and refresh |
| `/data` | Data | Operational | Record inventory by category and sensitivity with administrator JSON-lines export (credentials exclude key material) |
| `/network-access` | Network Access | Operational | Egress allowlist enforced at the HTTP transport on every organization workload request, including redirects: providers, credential tests, MCP, OSV.dev, brokers, market data, Radar feeds, and webhooks; blocked attempts become findings |
| `/costs` | Costs | Operational | Run, daily, monthly, and provider budgets with spend and reservations |

### Testing and simulation

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/chaos` | Chaos | Operational | Time-boxed (1–120 min) route or provider outages injected into live routing; failover and parking are observed; drills end on their own or on abort |
| `/digital-twin` | Digital Twin | Derived | Mirrors routing policy, model health, budgets, settings, and network rules and checks safety invariants |
| `/red-team` | Red Team | Operational | Opt-in adversarial campaigns run as real runs with a hard budget (max $20 split across cases), judged from recorded behavior |
| `/simulations` | Simulations | Derived | What-if replanning with real prices and measured calls per run; nothing live changes |

### System

| Route | Screen | Status | Source and behavior |
| --- | --- | --- | --- |
| `/integrations` | Integrations | Operational | Live state of providers, identity, Temporal, Redis, and MCP servers; signed, retried webhooks for audit events |
| `/users` | Users and Access | Operational | User, role, token issuance, suspension, and revocation APIs |
| `/settings/vault` | Credential Vault | Operational | Encrypted provider credential APIs |
| `/settings` | Settings | Operational | Organization-wide autonomy, computer access, firewall, and egress settings (administrators) |

## Module-status rule

`web/src/config/module-status.ts` classifies every route as operational,
derived, demonstration, or planned, with its data source and enforcement API.
Every visible module is currently operational or derived. Derived pages carry a
quiet "Read-only view" line; an unreachable backend shows a warning instead of
substituting sample records. The sidebar's "Show demo and planned modules"
toggle appears only when such modules exist.

Agent risk and trust come from the backend's scoring (`trust` in the
control-plane snapshot). Trust stays empty until an identity has three judged
outcomes; the console never invents a number.

## Colors

Components use only the semantic token classes defined in `globals.css`
(`bg-surface`, `text-ink-2`, `border-line`, `text-ok`, `bg-bad-soft`, and so
on). Raw palette classes such as `bg-slate-50` or `text-blue-600` are not used.

## Authentication flow

1. Unauthenticated navigation redirects to `/login` with a return path.
2. Production redirects to WorkOS hosted sign-in and enforces the configured MFA policy.
3. AuthKit handles the callback and stores an encrypted HTTP-only session.
4. Browser components call same-origin Next.js routes.
5. Server routes obtain a short-lived WorkOS access token and call the Go API.
6. Organization switching refreshes the WorkOS session and reloads backend state.
7. Sign-out clears the AuthKit session. Local development can use the personal-token fallback.

## Guided documentation

The first browser visit opens a guided tour. Completion is stored in browser
state. The Help action restarts it. Contextual descriptions on provisioning,
vault, projects, missions, and approvals explain the real backend behavior.

This tour is product guidance, not a substitute for operator runbooks or security
training.

## Hydration behavior

Server-rendered markup must be deterministic. Browser extensions can inject body
attributes and trigger a React hydration warning; that does not indicate a data
integrity problem in Rori. Components should still avoid render-time random
values, locale-dependent server output, and server/client branches that change
initial markup.

## Interpret status and scores

See [Understand signals, scores and limits](understanding-signals.md). The shared registry supplies scope notices to both derived and affected operational pages. Missing verification is shown as unassessed; identity registration is not runtime attestation. Snapshot collections are bounded to 100 records each.
