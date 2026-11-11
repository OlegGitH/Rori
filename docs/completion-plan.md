# Rori completion plan

**Updated 27 October 2026 · The ordered program to finish everything · Production release: blocked.**

This is the single sequence for finishing Rori: the release candidate, the private hosted pilot, the invited beta, v1.0 objective ownership and the nine active project applications. It orders the work and names its exit evidence. Detailed gate evidence lives in [P0 release hardening](/docs/p0-release-hardening); per-project task records live in the [portfolio production campaign](/docs/portfolio-production-readiness); deployment design lives in the [first deployed release](/docs/first-deployed-release) and [hosting rollout](/docs/hosting-rollout-plan) plans.

No gate in this plan passes from a plan, a status label, a mock or a running local website. Each one closes only with dated evidence from the exact release revision or the real target environment.

The 1 October assessment this page replaces is preserved in Git at commit `17b87a4`.

## 1. Where things stand

Measured on 25–26 October on the development host unless a source is named.

| Area | State | Source |
| --- | --- | --- |
| Source control | Private preservation snapshot `b24be7c` verified at `OlegGitH/Rori`. The original working branch remains unreviewed; this backup excludes original history, databases and keys. | [Release execution](/docs/release-execution) |
| Schema | Running installation was migrated to 42 in the history campaign. Source now includes migration 43 for Alien task history; the new report records whether it has been promoted. | Release report and migration inventory |
| Prior verification | ALT-000070: 46 Go packages with PostgreSQL/race, 794 console tests, 23 selected E2E journeys and 4 post-upgrade history checks. | `artifacts/history-certification-20261026/report.html` |
| Prior coverage | Go 68.63% overall, startup 63.23%, durable about 74.12%. Console 82.68% statements, 76.84% branches, 80.89% functions. New contribution results are recorded separately, not inferred from these. | ALT-000070 frozen profiles |
| Current hardening | Explicit quarantine tenant predicates, connection-time DNS/IP checks, 16 cursor-history collections including Alien tasks, pinned CI and private state-bootstrap preparation. | [Release execution](/docs/release-execution) |
| Identity | Local verifier, roles and membership tests exist. Hosted MFA/SSO/directory and session-revocation certification remain open. | [Identity audit](/docs/identity-boundary-audit) |
| Review backlog | ALT-000067–000070 remained awaiting review at the campaign start. No report is accepted automatically. | Rori saved tasks; refresh before acting |
| Capacity | This host has limited free disk. Bounded native tests run here; image builds, full restore drills and certification need an isolated runner with at least 20 GB free. | Current release report |
| Projects | All 21 saved project IDs are preserved. Radar, Fly-Brain, Inbox and other applications retain separate release boundaries. | Saved project inventory |
| Production | Reviewed immutable release, off-host data/key backups, hosted identity, recovery, load/soak and independent security gates remain open. | [Production certification](/docs/production-certification) |

The source now has an off-host preservation copy. That reduces loss risk without
making the snapshot a reviewed release. Continue through the ordered stages
below; current implementation and certification states are in the release report.

## 2. Finish lines

"Finished" means all five of these, in order. Each later line depends on the earlier ones.

| # | Finish line | Means | Gate definition |
| --- | --- | --- | --- |
| 1 | Release candidate | A reviewed, tagged revision builds the promoted images and passes every suite | Gate A in [first deployed release](/docs/first-deployed-release) |
| 2 | Private hosted pilot | The owner and test identities use the hosted system with production identity, durable work, devices, backups, monitoring and rollback | Gate B in [first deployed release](/docs/first-deployed-release) |
| 3 | Invited beta | Invited organizations, after identity, tenancy, recovery, capacity and independent security gates pass | Gate C in [first deployed release](/docs/first-deployed-release) |
| 4 | Rori v1.0 | An authorized user submits a cross-disciplinary objective; Rori plans, delegates, researches, operates governed tools, waits for exact approvals, recovers across outages and returns a signed, replayable decision package | Section 7 below |
| 5 | Portfolio | Each of the nine applications is released under its own boundary, or explicitly retired | Section 8 below |

Realtime voice stays outside v1.0. UI polish, more providers and demonstrations do not substitute for any acceptance criterion.

## 3. Stage 0 — protect the work (now, about one day)

Nothing else matters if this disk fails. Stage 0 is a backup, not a release, so it needs no review.

1. Confirm that `.gitignore` excludes secrets and generated output: `.env`, `.paro/`, vault keys, Terraform state and caches, coverage output, test reports, and the console's candidate build directories (`web/.next-build-*`, `web/*/.next-e2e`). On 26 October, eight untracked candidate builds occupied 1.3 GB.
2. Run a secret scan over the working tree. Then commit the entire working tree to a **preservation branch** and push it to a new private, access-restricted remote. This branch is never merged or released; Stage 1 rebuilds history from it.
3. Take an off-host backup of the application database, the Temporal volume and the vault key, each stored separately as described in [operations](/docs/operations).
4. Arrange an isolated build and restore runner with at least 20 GB free. Release images and restore drills must not run on this host.

**Exit:** an off-host copy of the source and the data exists, and a fresh clone of the preservation branch builds.

## 4. Stage 1 — reviewed baseline and release candidate (B01, B10; WRK-000145)

Rebuild a reviewable history from the preservation branch. Do not reset or delete the working tree to create a falsely clean release.

1. **Triage the review backlog first.** Accept or reject the outstanding Alien handoffs so that unaccepted contributions do not enter the baseline unexamined.
2. **Split the changes into ownership groups**, one reviewed commit or short series each, in dependency order:
   - migrations 21–42, in order, with their repository code
   - core platform: startup, durable execution, providers, egress, identity, database and Redis TLS, rate limits
   - authority and security: approvals, quarantine, sentinel, firewall, tool and MCP registry
   - collaboration: Alien agents, session workers, execution queues, notifications
   - console and mobile control
   - each project application, separately
   - deployment, Terraform and CI
   - documentation

   Each group must build; ideally its tests pass alone.
3. **Protect `main`** with the required Test and Security workflows, then tag `v0.2.x-rc1`.
4. **Run the full exact-revision report** on the isolated runner: race tests, vet, lint, types, production builds, smoke, database integration, V1/V2/V3/device workflow replay, the two-worker crash matrix and every browser suite. Give the browser suite a dedicated test identity so it stops hitting the per-identity rate limit (see console 0.2.29).
5. **Build, scan and sign the pinned images** through the protected pipeline (B09). Record the source manifest, schema version and image digests in the report.

**Exit (finish line 1):** the tag, source tree, schema version, image digests, documentation and report all identify the same release.

## 5. Stage 2 — finish the remaining code work (parallel with Stage 1 review)

These are the source-side items still open before staging. They come from the [P0 hardening](/docs/p0-release-hardening) list and the 26 October review.

| Item | Work | Exit evidence |
| --- | --- | --- |
| Release path (B09) | Implement and rehearse the exact migration → canary → traffic promotion → rollback procedure | Rehearsal log against staging-shaped infrastructure |
| Identity registry (B05) | Audit the global organizations/memberships authorization boundary, signed identity-provider events and suspended memberships | Written audit plus negative tests |
| Terraform state | Encrypted, restricted remote state before any cloud use | State backend configured and access tested |
| Project-app backends | Decide the backend boundary (section 9). Keep project APIs disabled in the core release unless explicitly bound. | Decision recorded; default deployment excludes them |
| Egress hardening | Refuse private and loopback addresses at connection time for organization workloads, outside explicitly configured local test endpoints | Dial-time tests, including DNS rebinding |
| Quarantine consistency | Add explicit organization predicates to the device, run and token quarantine branches. Row-level security already isolates them; this is defense in depth. | Repository tests |
| Snapshot paging | The control-plane snapshot is capped at 100 records per collection. Add paged history and a large-portfolio stress test. | Paged API plus stress test |
| Provider path (WRK-000143) | Restore one funded native provider, or document session workers as the only supported execution lane for the pilot | A bounded live run inside an approved spend ceiling, or a recorded decision |

## 6. Stages 3–5 — approvals, pilot and beta

### Stage 3 — owner decisions (WRK-000148)

These are external dependencies; engineering cannot close them.

- hosting option (private VPS checkpoint or managed GCP) and owned domains
- monthly cloud and model budget, and the live-provider spend ceiling
- which project applications the first deployment includes
- primary and secondary operator, and the alert destination
- WorkOS and Temporal accounts
- retention and deletion policy
- penetration-test provider and release sign-off owner

Present the reviewed Terraform plan, cost envelope and rollback plan with the request. Preparing them does not authorize spending.

### Stage 4 — staging and private hosted pilot (B02–B09, B11; WRK-000144, WRK-000146)

Deploy only the approved digests to an isolated environment, then prove on the real host:

- background dispatch, reconciliation and maintenance progress with zero browser traffic (B02)
- hosted configuration and every selected app origin (B03, B11)
- real WorkOS login, MFA, logout, refresh and administrator provisioning (B04)
- distinct database roles and verified database TLS (B05)
- Redis TLS against real certificates, across replicas (B06)
- an isolated restore that includes credential decryption, Temporal reconciliation and measured RPO/RTO (B07)
- region failover dependencies (B08)
- the two-computer, worker-restart, device-enrollment and Alien-handover journeys

**Exit (finish line 2):** every Gate B item in the [first deployed release](/docs/first-deployed-release) has a dated artifact, and monitoring and alerts reach the owner.

### Stage 5 — invited beta certification (B12; WRK-000147)

Collect the Gate C evidence before any invitation is sent:

- the role matrix across every surface
- the cross-tenant audit
- real invitation, SSO and directory lifecycle
- distributed rate limits
- the 25-organization load profile and a 24-hour soak
- RPO ≤ 15 minutes and RTO ≤ 60 minutes, measured
- scans, plus an independent grey-box penetration test and retest with no unresolved critical or high finding
- the ten-problem live evaluation inside an approved budget

**Exit (finish line 3):** small-cohort invitations are enabled within the certified envelope.

## 7. Stage 6 — Rori v1.0 workstreams

Start the workstreams in dependency order:

1. Project memory, then epistemic assurance.
2. The governed tool gateway, then authority, then security enforcement.
3. Autonomous operations and coordination, which need memory, tools and authority.
4. Objective ownership, last.

Production tool execution waits for the policy gateway and general approvals. Memory design can start alongside Stage 4.

| Workstream | Exists now | Remaining | Acceptance |
| --- | --- | --- | --- |
| Project memory | Project context records, working rules, evidence and decisions | Documents, versions and chunks; object storage; ingestion with safe content handling; hybrid retrieval (no vector index exists); bounded context manifests | A historical question is answered from cited source records, with every transformation reconstructable |
| Governed tools | Tool catalog and policies; specialist record and device tools; governed web page reads (`web_fetch`, allowed hosts only); MCP discovery, pinning and drift detection; governed calls to pinned MCP tools with per-tool approval; GitHub reads (`github_read`); tickets and refunds executed and verified through AgentReconcile; an external-action journal that records unknown outcomes instead of retrying; egress allowlist; memory firewall on tool results | One gateway for identity, authority, policy, risk, budget and approval; sandboxed files and code execution; MCP servers that need credentials (OAuth or headers); more verified action types | Rori investigates a real issue, prepares and tests a patch, and presents evidence without bypassing authority |
| Authority and trust | Autonomy limits frozen per run; run, daily, monthly and provider budgets; exact approval for `command.run`; enforced quarantine | Versioned grants and delegation; effective-authority computation; generic approvals with expiry and separation of duties; signed, hash-linked receipts | Delegation cannot expand authority; every external effect has a provable authority chain |
| Epistemic assurance | Evidence classifications, critic reviews, Agent Court rulings, decisions and derived provenance | Claims and contradictions; independent verification; source-independence scoring; signed decision certificates (none exist) | A decision package exposes uncertainty, opposing evidence and its verification result |
| Security operations | Rule-based sentinel every five minutes, incidents, quarantine, firewall, OSV supply-chain scan, red-team campaigns, chaos drills, signed webhooks | False-negative testing of detections, forensic snapshots, containment during active work, reliable alert channels | An incident is reconstructed and contained without losing evidence or overstating detection coverage |
| Autonomous operations | Execution queues with time windows and chunks, in-app notifications, webhooks | Durable schedules and multi-day objectives, attention queue and escalation, OpenTelemetry (none), live run delivery (no SSE stream), safe counterfactual replay | A multi-day objective survives outages and delayed approval with full telemetry and no duplicate effect |
| Coordination | Alien agents with leases, checkpoints and handover; derived topology and social-graph views | Agent registry, recorded agent-to-agent messages, explicit delegation and context-transfer records, collective-risk checks | Communication is recorded and scoped; topology shows observations, not invented flow |
| Objective ownership | Projects, objectives, work items, portfolio views, advisory model steward | Decomposition, planning review, measured routing, replanning and completion evaluation | A multidisciplinary objective reaches verified completion and a reviewable decision package |

**Exit (finish line 4):** the v1.0 scenario passes with a signed decision package and replayable evidence across several disciplines and external tools, followed by recovery, load and security recertification.

## 8. Stage 7 — the nine project applications

Each application follows the campaign sequence: **complete → verify its exact artifact → prepare its isolated deployment → approve and deploy → verify and monitor**. Project work runs in parallel with Stages 1–6, but nothing is deployed before the platform pilot (finish line 2). Each application needs its own service, secrets, access policy, cookie scope, health contract, release and rollback.

| Application | Tasks | Finished when | Authority boundary |
| --- | --- | --- | --- |
| Rori v1.0 | WRK-000116–118 | Finish lines 1–4 | Core release |
| World Future Radar | WRK-000119–121 | Source freshness, Science and AI coverage, evidence-backed impacts, separated refresh and analysis results | A fetched headline is supplied material, never verified fact |
| Fly-Brain NeuroAI | WRK-000122–124 | A private, persisted, access-controlled workspace with multi-browser continuation | Public demo content never becomes private user content |
| Telegram Intelligence Inbox | WRK-000125–127 | Real bot or webhook delivery, version-bound classification, folders, routing, queued processing | Manual imports do not verify Telegram transport |
| Investment Idea Lab | WRK-000128–130 | Validated strategy rules, evidence-aware impact, read-only market and account connections, paper testing | **Trading is a separately approved capability**; account access is read-only |
| IncomeManager | WRK-000131–133 | Validated opportunities, honest scenarios, reviewed implementation | Publication and payment integrations only under explicit authority |
| Citizen Scientist Lab | WRK-000134–136 | Source-backed studies, reproducible methods, provenance and review | Synthetic examples are not completed experiments |
| Mobile App Studio | WRK-000137–139 | Approved ideas, implementation, preview, native build, signing and store-release contracts | Store submission is an explicit external action |
| Agent Plugin Studio | WRK-000140–142 | A chosen plugin with host compatibility, packaging and real installation evidence | Marketplace upload is an explicit external action |

**Exit (finish line 5):** every application is released under its boundary with its own evidence, or has a recorded retirement decision.

## 9. Decisions that change this plan

**Project-app backends.** The APIs for Investment, IncomeManager, Telegram Inbox, Mobile App Studio, Citizen Scientist and the Fly-Brain workspace run inside the Rori API process (`internal/api`). That keeps one authority and audit path, but it widens the control plane's attack surface and release scope. **Recommendation:** for the pilot, keep them in the control plane and disabled by default, bound per deployment. Before any application gains external write authority (broker trading, payment, publication or store upload), move it behind its own service with its own credentials and threat model.

**Scope freeze.** P1 work started on 25 October while P0 was still open, at the owner's request, and project features continue to land. Every new path adds to the B01 review. **Recommendation:** freeze new modules and project features from Stage 0 until the release-candidate tag exists; fixes found by review are exempt.

## 10. Critical path and estimates

```text
Stage 0 protect ─> Stage 1 baseline + RC ─┬─> Stage 3 decisions ─> Stage 4 pilot ─> Stage 5 beta
                  Stage 2 code work ──────┘                              │
                                                                         └─> Stage 6 v1.0 workstreams
Project applications (Stage 7): complete/verify in parallel; deploy only after Stage 4
```

These are planning ranges, not delivery promises.

- **Stage 0:** about one day.
- **Stages 1–2:** the documented 3–6 engineering weeks for the release candidate and core blockers, now dominated by reviewing 605 paths. This range assumes the scope freeze holds.
- **Stages 4–5:** another 4–8 weeks after the Stage 3 approvals. A 24-hour soak, restore drills and the external penetration test add elapsed time that cannot be compressed.
- **Stage 6 (v1.0):** keep the 12–18 month single-engineer horizon, and re-estimate after the pilot from measured throughput.
- **Stage 7:** estimate each application after its completion task scope is reviewed. No combined estimate exists yet.

## 11. Scope control rules

- Commit and push reviewed work at least daily to the protected remote. Never let work exist only on one disk.
- Do not add a dashboard card, route or module until its data source and truth status are registered in `web/src/config/module-status.ts`.
- Do not expose an action until the enforcing API, authorization rule, audit event, error behavior and test all exist.
- Every new outbound HTTP client for organization work goes through `egress.Client` or the API's `outbound` helper.
- Do not treat model output, provider-retrieved text or high confidence as verified evidence.
- Keep project products as separate applications. Rori owns orchestration, authority, status, cost, audit and links.
- Promote only immutable image digests built from reviewed tags. A status-label change never closes a gate.
- Every release claim links to current test, recovery, load and security evidence, not to an older healthy environment.
