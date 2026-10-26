# First deployed Rori release

> **Historical design snapshot:** project inventories and verification facts below reflect the original dated review. Use the [21 October portfolio production campaign](/docs/portfolio-production-readiness) for current applications, task references and release blockers. The architecture proposals remain subject to review.

**Current corrections:** [P0 release hardening](/docs/p0-release-hardening) records the22 October implementation and remaining gates.

**Source audit:** 2026-10-03 · **Published:** 2026-10-04 · **Decision:** prepare a release candidate; external invitations are blocked.

This plan takes the current working Rori installation to a deployed, recoverable release. It also identifies the later work needed for the original v1.0 goal: an agent that owns objectives across disciplines. Hosting the current application does not, by itself, complete that goal.

The analysis is recorded through Alien Agent **ALN-000002** as a separate planning assignment. Its checkpoints and final report require human review. No infrastructure was deployed and no paid model calls were made for this assessment.

## 1. Release strategy

The existing invited-organization SaaS beta remains the target. Use a **private deployment checkpoint** first: operate the hosted system with the owner, test identities and registered computers before inviting customers. This checkpoint does not waive production authentication, encryption or recovery requirements.

| Milestone | Audience | What the milestone means |
| --- | --- | --- |
| Reproducible local RC | Development and release team | A reviewed source revision builds, migrates, passes current tests and produces immutable images |
| First private deployment | Owner and test identities | HTTPS, production identity, durable work, registered devices, backups, monitoring and rollback work on the selected host |
| Invited beta | Invited organizations | Real identity/tenancy, recovery, performance, security and independent penetration gates passed |
| Objective-ownership v1.0 | Defined supported objective classes | Memory, governed tools, authority, verification, autonomous planning and completion evaluation work together |

Do not label the first hosted pilot “complete v1.0” or “enterprise ready.” Public signup stays disabled. If a private single-owner host is selected to reduce initial cost, document its different availability envelope; it is not the managed multi-region beta architecture.

## 2. What works today

Implementation and verification are different facts. “Implemented” below means that a code path and durable records exist; it does not mean that cloud behavior or every integration has been certified.

| Area | Current implementation | Remaining release proof |
| --- | --- | --- |
| Task intake | Projects, work items, sessions, objectives and run submission | Deployed UI-to-API journey, idempotency, invalid inputs, concurrent submissions and project attribution |
| Native orchestration | Rori executive; research, engineering and critic; V3 parallel delegations and resumable specialists | Current-image two-worker crash matrix, provider waiting, budget fencing and V1/V2/V3 replay compatibility |
| Persistence | PostgreSQL application truth, 26 migrations, checkpoints, results, evidence, artifacts, events and outboxes | Populated migration and isolated restore of the exact release schema |
| Organizations | Memberships, scoped principals, scoped repositories and forced RLS on private records | Comprehensive two-organization audit across all new modules, devices, guests, exports and async execution |
| Identity | WorkOS integration, signed webhooks, personal/service tokens, local development bootstrap | Real hosted sign-in, MFA, session lifecycle, org switching, invitations and revocation |
| Providers | Multiple adapters, frozen routing, attempt budgets, waiting states, provider control and model steward | Credential/model compatibility, rate/quota failure handling, pricing completeness and bounded live evaluation |
| Computer agents | macOS, Linux and Windows paths; signed identities, leases, receipts and exact command approval | Fresh installation, restart, upgrade, revoked grants, network loss and deployed-origin testing on real OSes |
| Alien Agents | Scoped guest identities, shared project context, immutable checkpoints, leases, handover and human review | Deployed CLI connection, stale-lease fencing, multi-worker ownership and safe artifact delivery |
| Operations UI | Persistent or derived projects, work, missions, usage, approvals, tools and security records | Honest labels, role restrictions, freshness, accessibility, mobile and unsupported-control behavior |
| Security foundation | Sentinel rules, firewall interception, incidents, quarantine, egress rules, MCP discovery and contract pinning | Adversarial false-negative testing, containment during active work and alert delivery; this is not full EDR |
| Research assurance | Saved evidence, source classifications, critic reviews, decisions and derived lineage | Independent verification, claims/contradictions and signed decision certificates remain later work |
| Release tooling | Compose, Terraform, tests, reports, security CI and backend image signing | Complete release pipeline, deployment contract, rollback and recovery certification |

### Project application boundaries

| Application | Current reality | First-release treatment |
| --- | --- | --- |
| Rori | Durable control plane; local API/worker and console | Primary release surface |
| World Future Radar | Separate Next.js application; shared Rori backend; seeded analytics and saved publisher-feed entries | Separate deployment/access boundary; show freshness, seed lineage and failed analyses; disable external/public publishing until authorized |
| Fly-Brain NeuroAI | Separate static application; idea import/export; complete browser-local snapshot | Preserve browser-only storage disclosures and origin migration; put behind access control or exclude from external beta |
| Telegram Intelligence Inbox | Project record and context; no standalone application | Clearly planned; a future independent release, not a launch dependency unless explicitly included in scope |

The last Radar source check inspected was **2026-09-28**. Its linked Rori review was **failed**. A retrieved headline is supplied material, not independent verification. The analytical ticker's “Live intelligence” label needs correction because its records are versioned seed analysis.

Alien collaborators use their own runtimes; collaborator labels do not start OpenClaw, Hermes, Claude Code or Codex automatically. External reports do not upload patches or deploy applications. A handoff must identify the actual repository, branch, commit, artifact location, checks and pending work.

## 3. The complete working logic

### A. Create and run work

1. An authenticated user chooses an active organization and project, then submits a bounded brief with acceptance criteria, inputs, limits and an idempotency key.
2. The API derives organization scope from the principal, validates permissions and relationships, freezes the context/model/tool/limit configuration, and commits the run plus event and outbox command together.
3. A dispatcher delivers the command with a stable workflow ID. Repeated delivery must resolve to the same workflow.
4. Temporal schedules executive and specialist activities. PostgreSQL stores generation requests/responses and stable step keys; workflow history carries compact references.
5. A provider request starts only after attempt, concurrency and budget checks. Transient backpressure is shown as waiting; terminal credential, request or report errors do not silently loop forever.
6. Specialist delegations can run concurrently. Tool reads stay within granted scope; command execution waits for an approval bound to the exact proposed action.
7. Independent critic jobs review specialist reports. Final synthesis uses the saved results. Finalization commits durable results and the terminal conversation state.
8. The browser/CLI reads the saved outcome and audit trail. Detaching is different from canceling. Failed or canceled work stays inspectable without becoming a successful conversation turn.

Temporal activity execution can occur more than once after a failure before acknowledgement. PostgreSQL fencing and operation keys must prevent duplicate effects; saved responses must be reused. These requirements follow [Temporal's activity semantics](https://docs.temporal.io/activity-definition).

### B. Continue after interruption

- **Native jobs:** resume from saved generation/tool/checkpoint state. Preserve attempt counts, model choices, budgets, organization and approval binding.
- **Provider waits:** keep the next-attempt reason/time visible; recovery does not create a fresh budget.
- **Alien Agent session:** claim an explicitly assigned task, read frozen brief plus shared project context, checkpoint, then submit a report for human review.
- **Different Alien Agent:** an operator transfers the task, ends/fences the previous lease, and the successor reads the saved context and handover. Stop the old local process separately when sharing a workspace.
- **Concurrent coding:** use isolated worktrees/workspaces. API lease fencing does not prevent two externally provided processes from modifying the same local files.
- **Credential/token exhaustion:** rotation and reauthentication restore access; they must not manufacture a new task identity or discard saved progress.

### C. Perform a computer action

The resident device agent authenticates with its signed identity, claims work and executes only granted capabilities inside its workspace. Human approval controls allowlisted commands. Persisted device receipts describe actual results. Revocation/cancellation and late acknowledgements need explicit race tests. An Alien token is not a device identity or a provider API key.

### D. Stop and govern work

Run cancellation, device suspension/revocation, guest-token revocation and quarantine are distinct controls. The release must show their real scope and latency. No “global stop” control may imply that Rori terminates an external assistant's independently provided runtime. Generic policy/delegation and externally signed decision certificates remain separate v1.0 work.

## 4. Evidence and confidence

The current source was inspected at base commit `17b87a4` with **216 changed/untracked paths**, including migrations 21–26. The inspected checkout contains **110 Go production files, 82 Go test files and 157 console TS/TSX files**. These are inventory counts, not test coverage or quality scores.

| Evidence | Result | Limit |
| --- | --- | --- |
| Latest saved full report, `20261001-093950-full` | All 11 stages passed | Earlier revision; does not certify today's working tree |
| Oct 3 focused Alien/tool/project review | 82 console unit tests, 7 Radar unit tests, 10 browser tests, 7 PostgreSQL race/integration tests and 5 guest-client tests passed; focused Go suites passed | Focused changed behavior, not the full release suite |
| Saved `coverage.out` | 64.76% Go statements | Historical profile; below the overall 65% target and not certified for current source |
| Web coverage configuration | Covers service files; excludes the server API wrapper | Cannot support a claim of whole-web application coverage |
| Current database metadata | Schema 26; 58 of 59 scoped tables have forced RLS; application role has no superuser/BYPASSRLS | The exception is the global `organization_memberships` registry; its filtering/lookup boundary requires explicit audit |
| Cloud deployment, load, soak, DR and independent penetration testing | No current certification evidence established by this audit | Do not infer success from Terraform/resources/scripts existing |

The inspected development host had only approximately 280 MiB free. Fresh production builds/full-stack certification need adequate disk/memory or an isolated CI runner; this audit did not attempt heavy rebuilds or remove durable volumes.

Older percentage-readiness and complexity reports remain historical. Recompute package coverage and complexity on the final source. Do not carry forward the old 18.1% durable/startup figures after refactors, or treat the focused tests as a full certification run.

Evidence files are saved under `artifacts/release-readiness/`; the Oct 3 review is `artifacts/alien-review/report.html`. The planning report is separately recorded in Alien Agents.

## 5. Confirmed blockers and unproven gates

| ID | Priority | Finding | Required correction or proof |
| --- | --- | --- | --- |
| B01 | P0 | Source/release drift: current behavior and schema are largely uncommitted | Review bounded commits; preserve the current DB; produce a clean checkout, schema manifest and image digests |
| B02 | P0 | API runs dispatcher/maintenance background loops; Terraform sets `cpu_idle=true` | Put dispatch/reconciliation/maintenance on always-on execution with replica-safe claiming, or allocate continuous CPU and minimum instances; prove progress while no browser is open |
| B03 | P0 | `radar` cloud environment/secrets are empty; console omits hosted environment/public URL configuration | Wire backend URL, production auth, exact callbacks, app URLs, origin rules and health checks for each deployed application |
| B04 | P0 | Go verifier defaults JWKS to issuer discovery; Terraform has no explicit JWKS input; real claim/MFA contract unproven | Configure the actual WorkOS signing-key endpoint, issuer/audience and claims; enforce MFA/invitations; test real sessions without weakening verification |
| B05 | P0 | Migration grants are hard-coded to database `paro`; Terraform creates database `jarvis`; runtime/migration share one secret ID | Make grants database-aware; provision application/migration roles; use different connection secrets and minimum permissions |
| B06 | P0 | Redis uses managed TLS but the application has no explicit managed-CA configuration | Implement/test certificate trust and connection settings; test failure behavior and distributed limits across replicas |
| B07 | P0 | Restore drill deploys/executes `migrate` but comments claim RLS/count/decryption/workflow checks | Add a real restore-verification command and isolated restore orchestration with measured data loss and service recovery |
| B08 | P0 beta | DR service configuration reuses primary dependencies; no DR worker pool/Redis or edge-switch procedure is defined | Provide region-specific DB, Redis, workers, identity callbacks, KMS access and traffic failover; prove an actual regional outage |
| B09 | P0 | CI signs only the backend; cloud migration/traffic promotion job is absent from Terraform/release flow | Build/scan/sign every published application; add migration and safe traffic promotion/rollback with exact digest/secret versions |
| B10 | P0 | Current source lacks complete release test/quality evidence | Run all suites on the release revision; add package/web/complexity thresholds with representative coverage scope |
| B11 | P0 | App exposure/access is unfinished: Fly-Brain has no app auth, Radar has no separate entitlement boundary | Keep apps private with explicit access protection or omit them from beta; test all alternate/direct serving origins |
| B12 | P0 beta | Real WorkOS, cross-surface tenancy, load/soak, RPO/RTO and independent security gates remain unproven | Collect required staging evidence before invitations |
| B13 | P1 | Runtime readiness uses model observations as a worker proxy and registered device counts as online status | Derive freshness from real worker/poller and device heartbeats; distinguish installed, connected and capable |
| B14 | P1 | Product-truth drift in old docs, Radar ticker and heuristic confidence/risk displays | Make current capability registry authoritative; label seed/derived/unverified/client-reported signals and algorithm limits |

P0 blocks the applicable release. P1 must be resolved or excluded from the shipped behavior with an explicit limitation; it cannot silently masquerade as an operational guarantee.

For B07, the local backup script exports only the application database. Inventory Temporal persistence and recoverable encryption-key material separately; never include plaintext credentials in reports. The restore script stops Compose processes, while this workstation also runs native API/worker processes. A restore must fence every writer, not only containers. For B05, test the populated PostgreSQL 16 local database upgrade against the configured PostgreSQL 17 cloud target, including extensions and rollback constraints.

For B02, request-idle CPU is not a reliable basis for ongoing background loops. [Cloud Run billing settings](https://docs.cloud.google.com/run/docs/configuring/billing-settings) distinguish CPU allocation outside requests; [worker pools](https://docs.cloud.google.com/run/docs/deploy-worker-pools) serve continuous non-HTTP work. Choose the execution model before estimating capacity or cost.

## 6. Deployment design

![First deployed release architecture](/architecture/first-deployed-release.svg)

### Managed beta target

Keep the previously agreed GCP target: `europe-west1` primary and `europe-west4` recovery; separate Cloud Run console/API/project apps; continuous Temporal workers; Cloud SQL HA/PITR and a cross-region replica; Redis; WorkOS; Secret Manager; KMS; HTTPS load balancer/Cloud Armor.

The HTTP API handles requests. Always-on workers handle agent execution. Always-on, replica-safe dispatch/control services deliver outboxes and run reconciliation/maintenance. PostgreSQL is application truth; Temporal is execution history; Redis coordinates ephemeral rate/concurrency state and cannot replace either durable store.

- Give API, workers, migration, backup and each project application separate runtime identities where scopes differ.
- Provision schema/application ownership and credentials before migrations. Runtime roles cannot change schema or audit history.
- Serve only approved HTTPS routes. PostgreSQL, Redis and Temporal administration stay private.
- Configure outbound guest/device/CLI access, credential rotation, certificate handling and exact public origins.
- Retain V1, V2, V3 and device workflow implementations until their executions are drained and replay compatibility is proven.
- Choose ingress, anti-abuse limits and app entitlements separately from shared organization membership.
- Make readiness deployment-aware; a live login page alone is not proof that work can execute.

[WorkOS sessions](https://workos.com/docs/authkit/sessions) provide the signing-key and session claims contract. Hosted MFA policy and organization configuration must be tested in the real environment. [Cloud SQL disaster recovery](https://docs.cloud.google.com/sql/docs/postgres/intro-to-cloud-sql-disaster-recovery) explains the regional recovery model; provisioning a replica alone does not prove application RPO/RTO.

### Lower-cost private checkpoint

A private host running isolated containers can be an earlier option if chosen explicitly. It needs private HTTPS access, strong credentials, encrypted backups with separately recoverable key material, disk/log rotation, external monitoring and a tested host restore. It carries one-host failure risk and cannot claim the managed beta availability envelope. Production startup currently requires WorkOS, Redis and KMS; do not deploy in development mode merely to avoid those controls. Any alternative secret/identity provider requires an explicit supported deployment contract and tests.

### Cost preparation and approval

Prepare a resource-based quote covering primary/DR SQL, storage/PITR, Redis, always-on compute, edge networking, logging, secrets/KMS, WorkOS, Temporal Cloud, artifact registry, backup storage and model usage. Include idle cost and restore/load drills. Price the pilot and beta separately using current provider quotes and the [GCP pricing calculator](https://cloud.google.com/products/calculator).

Do not assume the current HA/DR Terraform footprint is a low-cost pilot. Set billing alerts and application budget enforcement; alerts alone do not impose a hard cloud spending cap. Present the Terraform plan, monthly assumptions, spend ceiling, DNS ownership, account identities and rollback plan before requesting deployment approval. No cloud resources or invitations are authorized by preparing this document.

## 7. Ordered implementation backlog

Each row is a bounded work package; split it into one reviewed commit per meaningful rollback boundary. A gate cannot be passed by changing a status label.

| Step | Deliverable | Depends on | Exit evidence |
| --- | --- | --- | --- |
| R01 | Review the working tree, source inventory and feature scope; reconcile docs and preserve original database/keys | None | Reviewed source baseline; ignored secrets/artifacts verified; populated backup; migrations 1–26 tracked |
| R02 | Characterize task/run/job/provider/device/Alien state machines and failure/revocation behavior | R01 | Tests cover actual contracts before refactoring; exact acceptance journeys written |
| R03 | Move dispatcher, reconciliation and maintenance to an always-on execution contract | R02 | Outboxes progress with zero HTTP traffic; two replicas avoid duplicate work; readiness proves worker health |
| R04 | Complete production config, app URLs/auth, explicit WorkOS JWKS and Redis TLS | R01 | Config validation and staging-mode startup contracts; bad/missing settings fail clearly |
| R05 | Fix database-aware migrations, distinct DB roles/secrets and deployment migration job | R04 | Populated upgrade passes under migration role; app cannot DDL or alter immutable events; foreign-org requests return 404 |
| R06 | Finish current provider/device/guest authority and continuity acceptance | R02–R05 | Failure matrix, exact approval, revocation races, guest handover, concurrent workspaces and no reset budgets |
| R07 | Expand/enforce CI quality and source-to-image release provenance for every app | R01–R06 | Clean build, all quality gates, immutable image/installer manifest, SBOM, scans and signatures |
| R08 | Complete private-app entitlements, honest status/readiness and launch UX | R04, R06 | Role-aware browser, mobile/accessibility and stale/offline tests; seed/derived signals truthful |
| R09 | Repair backup/restore/reconciliation; create a real restore verification command | R05–R07 | Isolated restore includes credentials, schema, counts, org isolation, workflow checkpoints and missing-record detection |
| R10 | Prepare Terraform plan, region-specific failover, DNS, budgets, observability and runbooks | R03–R09 | Reviewed plan and cost envelope; dependency map and rollback exercises; no apply yet |
| R11 | Obtain credentials/spend approval and deploy isolated staging/private checkpoint | R10 | Exact approved image digests and config; production bootstrap disabled; all public routes/access tested |
| R12 | Certify beta, canary owner workload, then invite organizations | R11 | Identity/tenancy, RPO/RTO, load/soak, penetration/remediation/retest, bounded live evaluation and release sign-off |

### The next work package

Start with **R01**, not Terraform apply: reconcile the source baseline and current feature truth, capture a restorable backup/key inventory, split the existing changes into reviewable ownership groups, and prove a clean checkout builds the same schema and applications. Keep the existing running projects intact. Do not delete or reset the working tree to create a falsely clean release.

R03 is the next architectural correction because reliable continuation depends on it. R04/R05 follow before hosted identity or database testing. This ordering avoids preparing an image that cannot authenticate or migrate on the target platform.

## 8. Test and release gates

### Gate A — reproducible release candidate

- Every published file comes from the reviewed revision; no hidden local patches or missing migrations.
- Go race, vet, unit, database/API integration and V1/V2/V3/device replay tests pass.
- Crash before/after model response, between specialist/critic, final synthesis/finalization, outbox delivery, approval/cancel race and reconciliation; use two workers.
- API/server startup: invalid config, failed DB/Temporal/Redis/KMS/identity, missing migration, health/readiness, shutdown cancellation and timeout.
- Provider 429/Retry-After, quota/billing/auth failure, timeout, malformed reports, circuit recovery, credential rotation and retries do not exceed allowed attempts or reset budgets.
- Console/Radar production builds and whole selected browser suites run against promoted images; Fly-Brain gets separate static/security/persistence tests.
- New models/tools/URLs pass compatibility and authorization checks. Runtime capability flags reflect real deployed adapters.
- Preserve original project IDs, objective associations, usage, accepted decisions, devices, guest reports and contexts.

Quality thresholds from the agreed roadmap remain: overall Go statements ≥65%; server startup ≥60%; durable ≥65%; new identity/tenancy/limiter/resilience ≥80%; web statements/branches ≥75% and functions ≥70%. Cover representative production hooks/controllers/authorization and critical UI paths, not only service wrappers. No production function exceeds complexity 25; at most 12 Go functions exceed 15 and 10 frontend functions exceed 12. Freeze the measurement scope and keep it from regressing.

### Gate B — first private deployment

- Real HTTPS origin, correct callbacks, production configuration and strong expiring identities. `1234` remains local-development-only; production bootstrap is disabled.
- Real hosted WorkOS login/MFA/logout/refresh and administrator provisioning work. CLI/service/device/guest credentials retain their separate scopes.
- Submit a task from computer A; see it from B; stop/restart workers during work; recover the saved reviewed result with correct attribution and usage.
- Enroll one macOS device and one Windows device through deployed origin; reject revoked signatures/grants; verify actual command receipts and human approval binding.
- Alien session checkpoints, expires, resumes, transfers to a successor and reports without adopting its own contribution.
- Backups restore on an isolated host/environment, including key access and Temporal/application consistency. Establish measured recovery numbers before making any availability claim.
- Monitor API/worker/DB/Redis/Temporal readiness, queue age, failed/waiting runs, stale devices, approval age, provider failures, disk growth, backups and spend. Alerts reach the owner.
- Roll back application images only to a compatible schema-aware revision; migrations use forward fixes. No rollback deletes accepted work.

### Gate C — invited organizations

- Admin/operator/viewer matrices across browser, API, CLI, signed devices and Alien protocol. Suspended memberships, expired/revoked tokens and wrong org/issuer/audience/session claims fail safely.
- All private tables have audited forced RLS/composite relationships; global membership/catalog access is explicit. Cross-tenant IDs/references, search, exports, logs, files, errors and cost aggregation cannot leak data.
- Real WorkOS invitation, org switching, MFA, SSO and directory lifecycle events pass; signatures, duplicate/out-of-order delivery and membership suspension are tested.
- Distributed rate limits, correct headers, Redis outage behavior, lease renewal and crash recovery pass across replicas.
- Certified profile: 25 organizations, 250 users, 50 workflows, 20 concurrent provider attempts. Read p95 <500 ms; submission/mutation p95 <1 s excluding model execution; <1% unexpected errors; no lost/duplicated records.
- 24-hour soak: stable worker memory and DB pools, bounded backlog, no leaked provider leases and accepted jobs terminal.
- Accidental-loss and primary-region-outage drills meet RPO ≤15 minutes and RTO ≤60 minutes. RPO is measured data loss; RTO is time to actual working service, not time to finish a migration command.
- Threat model, SAST, dependency/secret/image scans, SBOM/provenance/signatures, auth ZAP and fuzzing pass; independent grey-box pentest covers both orgs and all roles/surfaces. No unresolved critical/high finding; focused external retest after fixes.
- Ten-problem live evaluation and first customer acceptance journeys pass within an explicitly approved provider budget.

Restoring PostgreSQL while retaining newer Temporal history can leave completed activity references pointing to missing application records. Detect those mismatches and fence new effects during recovery. Do not blindly reset/replay a workflow that may already have performed a device or external action. Recovery must reconcile both histories and retained receipts.

## 9. Deployment day and first week

1. Freeze approved source, schema, images, installers, routing/model prices and configuration versions. Record rollback revision and backup watermark.
2. Verify staging identity, secrets, network, budgets and recovery evidence. Rotate any development credentials copied into the release process.
3. Run one migration job with its dedicated role; verify schema/readiness; start compatible workers and always-on dispatch/control processes before accepting work.
4. Promote a small owner-only canary. Run the exact two-computer/worker-restart/device/guest journeys and inspect saved records, approvals, usage and logs.
5. Keep project apps private and separately promoted. Seed analysis and planning-only projects remain clearly identified.
6. Observe failures, queue delay, auth errors, budget reservations and storage for a defined stabilization window; stop traffic promotion on discrepancies.
7. Only after Gate C, enable invitations for a small cohort. Expand within the certified envelope; increase limits only after another load/recovery review.

Rollback triggers: cross-organization access, unapproved external effects, duplicate actions, corrupt/missing durable results, unusable authentication, sustained queue stalls or excessive unexpected errors. Pause new work and revoke affected authority before investigation; preserve evidence. Record who can declare rollback, where alerts go and how users are informed.

The operator handbook must include startup/shutdown, enrollment/removal, credential rotation, waiting/provider errors, guest handover, cancellation, incident response, backup/restore, failover and application upgrade/rollback. Assign a named owner and secondary contact to each responsibility before deployment.

## 10. Work after the first deployed release

The original 46-step roadmap remains the full v1.0 program. Reassess it against current code rather than repeating already implemented steps.

| Workstream | Required completion | Acceptance |
| --- | --- | --- |
| Project memory | Documents, versions/chunks, object storage, ingestion, retention, hybrid retrieval and context manifests | Historical answer cites actual source records and transformations within project/org boundaries |
| Governed tools | One identity/authority/policy/risk/budget/approval execution gateway; web/GitHub reads; sandbox/file tools; MCP execution | A patch is prepared/tested with saved evidence and no bypass of authority |
| Authority and trust | Versioned grants/delegation/effective authority, generic approvals, budget limits, signed receipt chain | Delegation cannot expand authority; approval binds exact effect; receipts independently verify |
| Epistemic assurance | Claims, contradictions, independent verification and signed certificates | A decision package exposes uncertainty, supporting/opposing evidence and verification result |
| Security operations | Validated detections, containment, forensic snapshots and reliable alerting | Incident is reconstructed and contained without discarding evidence or overstating detection coverage |
| Autonomous operations | Schedules, multi-day objectives, attention/escalation, OpenTelemetry/live delivery and safe replay | Work survives outages and delayed approval; counterfactual replay cannot perform effects |
| Coordination | Agent registration, messages, explicit delegations/context transfers and collective-risk checks | Communication is recorded and scoped; topology represents observations rather than invented flow |
| Separate project products | Radar ingestion/review/freshness; Fly-Brain authenticated backend if collaboration is desired; Telegram receiver/classifier/folders/latest feed | Each app has its own release, access, persistence, health, tests and orchestration links |
| Objective ownership | Portfolio priorities/dependencies, decomposition, measured routing, replanning and completion evaluation | A multidisciplinary objective reaches verified completion and a reviewable decision package |

Realtime voice remains outside the v1.0 gate. UI polish, additional providers and demonstrations do not substitute for these behavioral acceptance criteria.

## 11. Estimates and decisions still needed

Planning ranges, not delivery promises:

- Reproducible RC and core release blockers: approximately **3–6 engineering weeks** after agreeing scope and securing a build environment with adequate disk/memory.
- Managed staging and invited-beta certification: approximately **another 4–8 weeks**, depending on identity/cloud access, recovery remediation, external pentest scheduling and retest. A 24-hour soak and real restore drills have unavoidable elapsed time.
- Full objective-ownership v1.0: preserve the prior **12–18 month single-engineer planning horizon**, then re-estimate from actual throughput and findings.

Required decisions: first deployment audience; hosting option; owned domain(s); approved monthly cloud/model budget; which separate apps are included; owner/secondary operator; WorkOS and Temporal accounts; live-provider spend ceiling; retention/deletion policy; alert destination; penetration-test provider and release sign-off owner.

The next actionable step is R01. Infrastructure preparation can proceed afterward, but credentials/spend approval is requested only with a concrete plan, resource quote and reviewed deployment artifacts ready.
