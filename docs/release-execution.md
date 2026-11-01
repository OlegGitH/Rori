# Release execution and deployment review

**27 October 2026 · ALT-000071 · Local hardening · Cloud apply not authorized.**

This is the current release-preparation package. Use it with the
[completion plan](/docs/completion-plan); a local pass is not production certification.

## Saved work

| Work | Deliverable | Verification boundary |
| --- | --- | --- |
| WRK-000164 | Private source preservation | Scanned source pushed to `OlegGitH/Rori`, branch `preservation/rori-20261026-source`, commit `b24be7c`. Fresh clone builds the Go API. Unreviewed snapshot; excludes original Git history, databases and keys. |
| WRK-000165 | Explicit quarantine tenant predicates | Restricted-role and deliberate RLS-bypass regression tests pass locally. A defense-in-depth correction, not evidence of a normal runtime RLS bypass. |
| WRK-000166 | Connection-time network checks | DNS addresses checked before dialing a pinned IP. Proxy and TLS-dial overrides cannot bypass it. Exact local test exceptions forbidden in production. |
| WRK-000167 | Alien task history beyond 100 | Owner/guest cursor APIs, metadata without lease secrets, CLI paging and migration 43 implemented. The dated report records deployment status. |
| WRK-000168 | Identity audit | [Boundary audit](/docs/identity-boundary-audit) and hosted acceptance checks. MFA/SSO/directory certification pending. |
| WRK-000169 | Staging preparation | Private CMEK state bootstrap, pinned CI dependencies, optional application gates and the sequence below. No cloud provisioning in this contribution. |
| WRK-000170 | Verification and handover | Tests, documentation, source checkpoint and HTML report. Human acceptance remains separate. |

Evidence is saved under `artifacts/release-execution-20261026/`. The report names
source, compiler, results and live deployment scope. Prepared upstream base-image
digests are not built application images or successful vulnerability admission.

## First hosted scope

Start with the **private core**: API, Mission Control and Temporal workers.
Terraform defaults `include_project_apps=false`, giving the API
`JARVIS_PROJECT_APPS=none`. Radar and Fly-Brain require explicit enablement,
project bindings, deployed entitlement tests and their own release evidence.
Telegram, investment and the other apps remain separate release decisions.

This gates service surface; organization authorization, RLS and project website
policies still apply. Local development remains compatible with existing apps.
Do not roll a hosted instance back to a binary predating this gate while
assuming the gate continues to protect it.

## Owner inputs still required

| Input | Required decision |
| --- | --- |
| GCP project/billing | Explicitly approve the intended project. A local CLI configuration is not deployment authorization. |
| Domain/DNS | Choose owned `control` and `api` addresses; approve project app addresses separately. |
| Spend | Approve a monthly ceiling, staging duration, alert recipients and cleanup date after reviewing real pricing and plan output. |
| WorkOS | Invited organizations, MFA, callbacks/logout URLs, webhook secret and test identities through approved secret storage. |
| Temporal Cloud | Namespace, regions, endpoint, scoped credentials and multi-region recovery arrangements. |
| Backups | Private off-host database/Temporal destinations and separate key escrow. A Git source backup does not protect these. |
| Release authority | Reviewed source, protected release branch, signing identity, approved application digests and deployment approver. |

Never paste credentials into project descriptions or task reports.

## Cost worksheet

The agreed HA beta uses `europe-west1` and prepared DR in `europe-west4`.
It is not a free-tier deployment. Current Terraform includes:

- Enterprise Plus PostgreSQL HA primary plus a cross-region replica, both using
  `db-perf-optimized-N-2`. Include disks, PITR logs, backups, replication traffic
  and temporary restore-drill instances.
- Two Standard HA Redis instances at 5 GiB: **7,300 provisioned GiB-hours** per
  730-hour month, multiplied by the correct regional prices.
- Cloud Run service minimums, autoscaling and two continuous worker instances.
  Include configured CPU/memory time, standby capacity and API traffic.
- HTTPS load balancing, Cloud Armor, networking, DNS/certificates, KMS, Secret
  Manager, logs, artifact storage and CI/image retention.
- WorkOS/Temporal subscriptions, independent testing and the load/soak environment.
  Model usage is a separate allowance.

Prepare a saved regional export in the [Google calculator](https://cloud.google.com/products/calculator)
and written vendor quotes. Unit definitions: [Cloud SQL](https://cloud.google.com/sql/pricing),
[Cloud Run](https://cloud.google.com/run/pricing),
[Redis](https://cloud.google.com/memorystore/docs/redis/pricing).
Do not use another region's rate, free credits or an agent task budget as an
account balance. **A defensible total and spend approval remain pending.**

## Deployment sequence

1. Review source. On an isolated runner with at least 20 GB free, build the exact
   revision, run full suites, scan/sign images and record application digests.
2. Review state-bootstrap separately. After approval, create private versioned
   CMEK storage, test writers/key permissions, migrate state and prove two-client
   locking and isolated object-version recovery. Protect bootstrap state too.
3. Produce the real platform plan with approved variables, secret versions,
   budget alerts and image digests. Review public exposure, replacement/deletion,
   database roles, KMS access and regional resources.
4. Provision restricted runtime/migration credentials through the approved
   administrative bootstrap. Test migrations on a populated isolated copy before
   live upgrade. Do not log plaintext or Terraform state.
5. Implement and rehearse **migration → no-traffic candidate → validation →
   canary → promotion**. Current service Terraform has no complete rehearsed
   traffic-pinning/canary contract. Applying changed images must not be presented
   as a safe automatic promotion. This remains a release blocker.
6. Test hosted identity, two-organization isolation, egress denial, limiter
   outages, device enrollment and durable execution against those exact images.
7. Rehearse database/Temporal/KMS recovery and measure RPO/RTO. Run load and
   24-hour soak, then independent penetration testing and remediation/retest.
8. Admit the owner canary only after the gates pass, then expand invitations
   under explicit release authority. Database fixes remain forward-only;
   application rollback stays on a compatible tenant-aware revision.

## Remaining external gates

Source preservation is done. Off-host database, Temporal and vault-key copies
are not established by that action. Remote state recovery, image admission,
hosted MFA/SSO/SCIM, regional recovery, load/soak and independent penetration
checks remain unproven. This campaign neither resumes the paused execution
queue nor accepts previous handoffs.

## Local product execution release — 1 November 2026

Console 0.2.35 and IncomeManager, Scientist Lab and Radar 0.2.0 add digital-product fulfillment, empirical owned-process experiments and editorial publication. Migration 44 is forward-only and scoped by organization. See [Digital storefront setup](digital-storefront.md), [Scientist Lab](citizen-scientist-lab.md) and [Radar](world-future-radar.md). Automated tests use mock Stripe credentials; an actual Stripe test payment requires the owner's configured account. Public deployment, refunds/disputes import and production certification remain open.
