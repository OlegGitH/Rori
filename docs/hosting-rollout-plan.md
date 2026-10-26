# Rori hosting rollout plan

> **Historical design snapshot:** project inventories and verification facts below reflect the original dated review. Use the [21 October portfolio production campaign](/docs/portfolio-production-readiness) for current applications, task references and release blockers. The architecture proposals remain subject to review.

**Prepared: 4 October 2026 · Status: proposed, not deployed · Audience: owner and deployment operator.**

## 1. Outcome and recommendation

Make Rori accessible from a phone and two computers, keep its control plane private, and give each project its own address and release. Preserve existing projects, credentials, task history and resumable work.

Prepare two priced deployment proposals before choosing a provider:

- **GCP starting option:** one always-on Compute Engine VM in `europe-west1`, separate application containers, private infrastructure, Cloud KMS and Secret Manager. This fits the current production configuration most directly.
- **Budget option:** a suitably sized Hetzner VPS with the same application layout. Confirm stock, total cost and a supported short-lived identity for accessing Google KMS before choosing it.

The recommended implementation order is the same for both. If GCP continuity matters more than the lowest server price, choose the GCP VM. If cost dominates and the external-host identity contract can be completed, choose the VPS. The provider decision is still open.

The first milestone is **a private hosted pilot**. The managed GCP SaaS beta remains a later milestone with its existing identity, isolation, security and recovery gates. Hosting does not complete objective-ownership v1.0.

This plan authorizes preparation only. Server creation, domain purchase, DNS changes, invitations and cloud spend require a concrete reviewed proposal and explicit approval.

## 2. Application addresses and boundaries

Use a domain you own; the names below are placeholders.

| Address | Purpose | First exposure | Current readiness |
| --- | --- | --- | --- |
| `control.yourdomain.com` | Private Rori console and `/mobile` | Owner and approved test identities | Implemented; production deployment checks remain |
| `futureradar.yourdomain.com` | World Future Radar | Private | Separate Next.js app; still depends on the Rori API |
| `flybrain.yourdomain.com` | Fly-Brain NeuroAI | Private | Separate static app; data currently stays in each browser |
| `inbox.yourdomain.com` | Telegram Organizer | Private, after implementation | Project exists; standalone application is not built |
| `agents.yourdomain.com` | Computer, CLI and Alien Agent protocol ingress | Authenticated machines and guests | Narrow route contract must be prepared and tested |

Buy one domain, not one domain per app. Each app has its own cookie, access policy, service configuration, release manifest and health check. Organization membership must not automatically grant access to every app. Separate containers on one server share the host's outage and administrator trust boundary.

Do not add an `inbox` route until its service exists. Do not route unknown hosts to Mission Control.

## 3. First-deployment architecture

![Proposed single-server hosting: separate browser application routes, a restricted machine gateway, private execution and storage, external identity, KMS and backup services.](/architecture/hosting-rollout.svg)

### Browser access

Phone or browser → app hostname → HTTPS and per-app edge access policy → matching application. The console's server-side adapter calls the private Go API. Radar's current shared API dependency remains private and authenticated until a bounded product API is implemented.

Use Cloudflare DNS, a named Tunnel and per-application Access as the proposed private front door. Set access policies before publishing routes. A tunnel maps a hostname to an internal service; it does not provide Rori organization authorization. See [Tunnel setup](https://developers.cloudflare.com/tunnel/get-started/) and [Access application setup](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/).

If `cloudflared` runs in Docker, route to Docker service names rather than `127.0.0.1`, which refers to that container. If it runs on the server host, loopback-bound application ports can be used. Protect direct origins and previews too.

### Machine access

Computers and Alien Agents connect outward over HTTPS. The machine hostname exposes an explicit allowlist of protocol routes, never the full administration API. Retain signed device messages, organization binding, scoped guest tokens, expiry, revocation and rate limits. Confirm which clients can supply edge service credentials; otherwise design a separately restricted protocol ingress with native authentication. Do not require an interactive browser challenge for daemons or add a blanket access bypass.

### Private services

API, workers, PostgreSQL, Redis and persistent Temporal communicate over private container networks. PostgreSQL application and Temporal databases use separate roles/databases. Migration credentials are separate from runtime credentials. PostgreSQL, Redis, Temporal administration and container management ports have no public listener.

Keep dispatch, reconciliation and maintenance running with no browser requests. Restart policies, health checks and graceful shutdown are required. Keep all workflow versions needed by unfinished work; deployment does not reset saved contexts, attempts or budgets.

## 4. Capacity and hosting choice

Measure current idle/active memory, worker CPU, database size, Temporal history growth, logs and disk consumption before selecting a machine. Run a representative workload with two workers and the intended provider concurrency.

**Sizing candidate, not certified capacity:** 4 or more vCPUs, 16 GB RAM, and 100–160 GB SSD. Use production builds; build images in CI rather than on the runtime server. Keep at least 25% disk space free and establish memory thresholds from measurements. This machine is not certified for the 25-organization beta load profile.

Use a non-Spot, non-preemptible VM for the initial single-host durable stores. On GCP, use an attached least-privilege service account and private workload networking. Containers sharing a VM can inherit its machine identity; separate secrets and Docker networks do not create strong IAM isolation. Resolve credential access explicitly and document that host compromise affects the whole pilot.

On an external VPS, Google KMS still requires an authenticated Google identity. Prefer short-lived federation; verify that the host can provide a supported trusted identity source and that the application can use it. Do not assume Hetzner provides that integration or copy a general-purpose Google service-account key into every container. This prerequisite may change the cheapest practical choice.

## 5. Budget and pricing worksheet

Prices checked on 4 October 2026. These are compute reference prices, not a complete deployment quote or capacity guarantee.

| Candidate | Published base compute price | Additional checks |
| --- | --- | --- |
| Hetzner CX43, 16 GB | €15.99/month, excluding VAT and IPv4 | Stock, backups, storage, KMS identity and off-server recovery |
| DigitalOcean Basic, 16 GiB | $96/month | Tax, backup plan, storage and outbound traffic |
| GCP Compute Engine, 16 GB candidate | Regional quote required | 730 running hours/month, disk, snapshots, egress and identity services |
| Managed GCP beta | Separate full-stack quote required | Primary/DR SQL, Redis, workers, Temporal Cloud, edge and recovery tests |

Sources: [Hetzner price list](https://docs.hetzner.com/general/infrastructure-and-availability/price-adjustment/), [Hetzner plan availability](https://www.hetzner.com/cloud/cost-optimized/), [DigitalOcean pricing](https://www.digitalocean.com/pricing/droplets), [GCP VM pricing](https://cloud.google.com/products/compute/pricing). Hetzner's cost-optimized page currently marks the listed plans unavailable; verify the order screen before relying on that price.

The quote must separately itemize:

| Cost group | Inputs to price |
| --- | --- |
| Compute | Actual machine, region, 730 hours, expected resize |
| Storage | Disk, snapshot retention, encrypted off-server backups, restore workspace |
| Network | Domain annual renewal, DNS/edge plan, IPv4 if needed, egress |
| Identity and secrets | WorkOS features/seats, KMS key operations, Secret Manager, external-host federation |
| Execution | Self-hosted Temporal operating cost now; Temporal Cloud separately later |
| Operations | Monitoring, log retention, CI builds, registry storage and security checks |
| Model usage | Separate project budgets, provider prices, retries and credential tests |
| Contingency | Tax, restore drills and temporary migration overlap |

Record an owner-approved monthly infrastructure envelope and a separate AI budget. Show idle and expected-use totals, currency, tax treatment, expiry and assumptions. Do not apply a quote for the full HA/DR Terraform stack to the pilot.

Configure actual/forecast billing alerts and application token/money/concurrency limits. Billing alerts alone do not stop cloud spending. Never automatically delete a database to enforce a budget. See [GCP budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets).

## 6. Security and production configuration

The current API production mode requires WorkOS issuer, audience, webhook secret and API key; Redis; and Google KMS. The worker requires Redis and KMS. Keep these requirements on both hosting paths. See [current release blockers](first-deployed-release.md).

- Set `JARVIS_ENV=production`, disable bootstrap authentication, and remove `1234` from hosted access.
- Use hosted WorkOS login, owner membership and MFA. Keep public signup disabled. Test invitation, logout, refresh, organization switching and suspension.
- Enforce app entitlements, roles, token audiences, exact browser origins and host-only HTTP-only cookies.
- Store only required secret references per service; keep provider keys out of browser bundles, image layers, Terraform state and logs.
- Re-encrypt existing provider credentials through the supported KMS migration command on an isolated copy first. Verify every ciphertext version before cutover. Recover older backup key versions separately.
- Use short-lived deployment identities, restricted operator access, OS patching, container/image scans and bounded logs.
- Preserve forced RLS and organization context on repository and workflow operations. Cross-organization lookups return no private record.
- Bind approval to the exact proposed action; hosting or project membership does not grant deployment or computer command authority.

External authentication and KMS failure must not silently fall back to development login or plaintext/local vault encryption.

## 7. Public URLs and callback inventory

Prepare one reviewed configuration manifest per environment:

| Setting | Production value or requirement |
| --- | --- |
| `MISSION_CONTROL_PUBLIC_URL` | `https://control.yourdomain.com`; console and dependent services |
| `RADAR_APP_PUBLIC_URL` | `https://futureradar.yourdomain.com` |
| `FLY_BRAIN_PUBLIC_URL` | `https://flybrain.yourdomain.com` |
| `JARVIS_API_URL` | Private API service URL for server-side adapters |
| WorkOS callback/logout origins | Exact registered HTTPS routes matching the release |
| WorkOS webhook | Dedicated signed endpoint, its own quota; reachable without a browser login challenge |
| Computer and guest endpoints | Approved machine hostname and protocol allowlist |
| Telegram webhook | Future dedicated route with Telegram webhook authentication and replay protection |

Preserve organization/project scope through all adapters. Never put a Rori administrator token into a public Radar or Fly-Brain client. The mobile home-screen URL is `https://control.yourdomain.com/mobile`; current mobile management requires an online connection.

## 8. Ordered implementation work

All steps below are proposed. Each bounded change gets tests, documentation, a reviewed commit and a rollback boundary. No current step is marked complete merely because this plan exists.

| Step | Deliverable | Dependencies | Acceptance evidence |
| --- | --- | --- | --- |
| H01 | Review the dirty source tree, feature scope and migration inventory without discarding existing work | None | Reproducible source revision; original project IDs and keys inventoried |
| H02 | Prove local backup and isolated restore, including application and Temporal state | H01 | Record counts, accepted decisions, credential decryption, checkpoints and organizations recover |
| H03 | Measure capacity and prepare both hosting quotes | H01 | Resource profile, available server plans, complete recurring costs |
| H04 | Finish production config and authentication contracts | H01 | WorkOS/MFA, KMS, Redis, URL and bad-config tests pass |
| H05 | Complete app access boundaries and machine/webhook ingress | H04 | Cross-app deny tests; protocols work without browser challenges |
| H06 | Prepare replica-safe dispatcher, reconciliation and worker lifecycle | H01 | Progress with zero HTTP traffic; duplicate delivery and crash tests pass |
| H07 | Build independent immutable application images and release manifests | H04–H06 | Digests, scan results, SBOM, schema compatibility and rollback image recorded |
| H08 | Prepare separate pilot infrastructure definitions and dry-run plan | H02–H07 | Plan changes, networking, IAM, secrets, alerts, backups and estimated spend reviewed |
| H09 | Obtain provider/domain/credentials/spend approval | H08 | Explicit choice and approved scope; no secret values in the review report |
| H10 | Provision an isolated private deployment and perform a rehearsal migration | H09 | Production startup, signed-in smoke checks and restored records pass |
| H11 | Perform controlled cutover and reconnect mobile, computers and guests | H10 | One authoritative deployment; same saved projects/tasks available remotely |
| H12 | Observe the owner pilot, exercise failure/rollback and publish evidence | H11 | No unexplained lost/duplicate work; tested restore and alerts |
| H13 | Complete and deploy Telegram independently | Separate product backlog | Forwarded post persists, classifies, routes and appears in an authorized feed |
| H14 | Move growing/public apps to independent compute and certify managed beta | Pilot evidence and separate spend approval | Full beta identity, tenant, recovery, load/soak and security gates |

H01–H08 prepare a concrete result for review. Deployment approval is requested only after the plan, images, migration rehearsal and costs are reviewable. Existing source, data and local projects remain intact.

## 9. Pilot infrastructure deliverables

Add a separate pilot infrastructure root; do not apply `deploy/terraform` unchanged. That existing root targets managed HA/DR beta resources. Reuse audited modules only where their assumptions match.

Proposed deliverables:

- Provider-specific VM, disk, network/firewall and least-privilege identity definitions.
- Production Compose/runtime manifest, pinned images, health checks and restricted service networks.
- Named tunnel and explicit browser/machine/webhook routing manifest; secrets injected outside version control.
- KMS/Secret Manager access contract and tested credential conversion procedure.
- Host boot/reboot and supervised container startup procedures; log rotation and resource limits.
- Backup, isolated restore-verification and runtime reconciliation commands.
- Per-app release manifest, environment schema and rollback procedure.
- HTML release report covering exact commit, image digests, schema, environment and all gate results.

Use independent state/config for local, rehearsal and hosted environments. Store no plaintext secrets in Terraform plans or artifacts. Production images run as production builds, not development servers.

## 10. Move existing data safely

1. Inventory all projects, objectives, runs, work, contexts, decisions, credentials, devices, guest identities and application links. Record schema versions and encryption versions.
2. Export Fly-Brain data from each browser that holds edits. Its new hostname is a new storage origin; retain exports until import/reload checks pass.
3. Restore application and Temporal persistence into an isolated rehearsal environment. Block real provider calls, outgoing jobs and webhooks during restore validation.
4. Verify organizations/RLS, row counts, relationships, checkpoints and credential decryption. Keep production-sized fixture data private.
5. Rehearse workflow continuation. Self-hosted Temporal migration must preserve its required namespace, configuration and persistence; exporting only Rori's database is insufficient.
6. Before final transfer, stop intake and fence **all** writers: native API/worker processes, containers, dispatchers, scans, Temporal execution and device/guest callbacks. Drain or checkpoint active work and record the transfer watermark.
7. Capture a coordinated final backup. Restore, migrate with the migration identity, validate and re-encrypt through KMS as planned.
8. Update exact origins and callbacks. Reconnect clients; verify signatures, leases, expiry and restored ownership. Re-enroll only devices that cannot safely preserve their identity.
9. Resume intake only after the target is authoritative. Keep the old deployment read-only/stopped to prevent duplicate job execution.
10. Preserve encrypted pre-cutover backups and verification reports through the agreed retention period.

Do not run the existing local restore script as a complete cloud migration: it stops Compose writers only and the backup exports only the application database. The current workstation also has native processes. Repair those contracts first.

## 11. Backups and recovery

Back up application data, Temporal persistence/configuration, artifact files, deployment manifests and recoverable secret/key references. Keep encryption-key access separate from encrypted data; test restoring older ciphertext versions. Use off-server encrypted storage with restricted deletion and retention appropriate to the chosen provider.

For the single-host pilot, propose a coordinated daily backup, seven daily and four weekly recovery points, and a verified pre-upgrade backup. These are policy proposals, not configured services. Snapshots alone do not prove database consistency; use a tested database/persistence procedure or quiesce writers.

| Milestone | Recovery expectation | Required proof |
| --- | --- | --- |
| Private single-host pilot | Proposed RPO ≤24 hours; RTO ≤4 hours | Owner accepts the potential lost-work window; isolated full-host restore measures both |
| Invited managed beta | Existing gate: RPO ≤15 minutes; RTO ≤60 minutes | Accidental-loss and primary-region-failure drills across all durable dependencies |

RPO means how much accepted data can be lost. RTO means how long it takes to restore working service. If the pilot's daily-backup window is unacceptable, implement and price coordinated continuous recovery before deployment. Do not advertise the beta targets for a pilot that has not met them.

A worker restart should reuse saved model responses and contexts. A provider call interrupted before its response was saved may execute again; recovery is not a guarantee of exactly one external request. Verify receipt/idempotency behavior for external effects separately.

## 12. Release and rollback

Build each app independently in CI, pin image digests and archive the schema/config contract. Run migrations once through the migration identity before starting compatible runtime images.

Roll back application images only to a known compatible release. Database changes use forward fixes; restoring an older database after new accepted writes can lose work and is a declared recovery operation, not a normal rollback.

If cutover fails before new writes, keep the target fenced and return clients to the unchanged source. If new writes exist, freeze intake, reconcile the target/source watermark and choose an explicit recovery path before switching. Never run both systems as active owners of the same jobs.

Retain older Temporal workflow handlers until relevant executions finish and replay compatibility is established. Update computer agents gradually with signed identity continuity and a known previous installer.

## 13. Operator dashboard and project boards

Every deployed project should show its website, repository, logs and deployment links; environment, version/commit/digest; development/deployment status; last verified health check; active/planned/completed/approval-waiting tasks; orchestrator; tokens and model cost.

Keep **model cost** and **infrastructure cost** separate. Store actual deployment events and health observations; unknown or stale must not appear healthy. Registered devices count as online only with fresh heartbeats. Proposed deployment registry and entitlement fields are implementation work, not existing guaranteed capabilities.

Monitor API readiness, worker/poller freshness, queue age, run waiting/failure states, provider limits, approval age, device/guest leases, DB pools, Redis/Temporal connectivity, disk/memory, backup freshness and spend. Send alerts through a separately configured tested owner channel.

## 14. Acceptance tests before owner cutover

| Surface | Required journey |
| --- | --- |
| Login | Hosted MFA login, refresh, logout, denied membership and organization switching |
| Mobile | Real iPhone/Android access, home-screen installation, readable actions, stale/offline controls fail safely |
| Persistence | Existing Fly-Brain/Radar/Telegram project records and task history remain visible; local Fly-Brain exports import correctly |
| Task execution | Submit from computer A, observe from B/phone, restart workers and retrieve saved reviewed output |
| Concurrency | Two workers preserve organization, stable operation keys, leases, attempts and budgets |
| Machines | Fresh macOS/Windows install, reboot, reconnect, exact approval, network loss, credential revocation |
| Alien Agents | Checkpoint, expired lease, successor handover, continued context and human-reviewed report |
| App isolation | Radar/Fly-Brain access cannot expose Rori administration; foreign-org identifiers fail safely |
| Exposure | Unknown hosts, direct/preview origins, unsigned webhooks and unauthorized protocol requests are denied |
| Recovery | Isolated restore, KMS access, Temporal/app reconciliation, measured data loss and return to service |
| Release | Production image smoke tests, applicable unit/race/integration/replay/E2E suites and safe rollback |
| Cost | One bounded live model task, recorded usage and project attribution; spend caps and alerts exercised |

Publish actual results in an HTML report. Mark unrun checks unverified. The report must not imply that mock tests certify real identity, cloud recovery or physical phones.

## 15. Separate application rollout

**Radar:** private deployment first. Add project/app-scoped product APIs. Public readers later receive only deliberately published data; paid refresh and private watchlists remain authenticated. Decouple published serving from Rori outages before promising independent availability.

**Fly-Brain:** deploy behind private access and preserve export/import. For cross-device collaboration, add authenticated server persistence, conflict/version handling and backup tests as its own product change. Hosting static files alone does not supply that feature.

**Telegram:** implement a separate ingestion service and durable product store, webhook verification, metadata preservation, classification/tagging, folder policy, deduplication and authorized latest-feed UI. Add Rori status/cost/report links through a bounded connector. An empty hostname is not delivery.

## 16. Growth into managed GCP

Move services based on measured bottlenecks or required failure boundaries, not a fixed visitor count:

1. Move public Radar or another product to separate compute when independent availability/access is required.
2. Move PostgreSQL to Cloud SQL after populated upgrade, role/RLS and restore rehearsals; preserve organization scope.
3. Prepare Temporal Cloud migration separately. Existing self-hosted histories do not automatically appear in Cloud. Use a supported migration or drain legacy workflows while new workflows use the target namespace.
4. Separate HTTP services into Cloud Run and continuous execution into worker pools or another always-on deployment. Keep dispatch/reconciliation alive independently of HTTP traffic.
5. Add managed Redis with verified TLS and fail-closed execution semantics; KMS/Secret Manager identities remain least privilege.
6. Complete regional HA/PITR, `europe-west4` recovery dependencies, edge failover and restoration tests before claiming the beta recovery envelope.
7. Run the agreed two-organization identity/security audit, load profile, 24-hour soak and independent penetration test before external invitations.

The subdomains and app contracts remain stable while their origins change. Price ongoing managed dependencies separately; [Cloud Run pricing](https://cloud.google.com/run/pricing) is only one part of the bill. See the [beta hardening plan](private-saas-beta-hardening.md).

## 17. Effort and decision packet

Provisional engineering estimate: **10–20 focused engineer-days** for review, pilot preparation, rehearsal, cutover and observation, assuming existing dependencies work and release tests pass. This is not a deadline; identity, recovery or source-inventory defects can extend it. Telegram, collaborative Fly-Brain, independent public Radar and managed beta certification are separately estimated work.

Before provisioning, present:

- Owned domain and per-app access matrix.
- Available VM/VPS, measured sizing and two complete quotes.
- Account/project/region, operator, runtime identities and secret inventory without secret values.
- Exact source revision, schema, image digests and test report.
- Infrastructure dry-run plan, expected recurring/one-time costs and approved budget.
- Migration/backup rehearsal, recovery targets, rollback and owner acceptance criteria.

The next implementation task is **H01: establish the reproducible source and data inventory**. Then H02/H03 establish recoverability and real sizing before a hosting purchase. See [first deployed release](first-deployed-release.md), [hosting and separation](hosting-and-project-separation.md), [operations](operations.md), [computer agents](computer-agents.md), [Alien Agents](alien-agents.md) and [mobile control](mobile-control.md).
