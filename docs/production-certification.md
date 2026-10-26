# Production certification: what is still required

A working local application is not a certified SaaS release. This checklist
separates local engineering evidence from tests that require an actual deployment.
It does not authorize cloud spending or external invitations.

## Local evidence in this continuation

- Cursor-based record history is tested beyond 100 entries, including equal
  timestamps, new inserts, large event IDs, literal queries, cancellation and
  two-organization row security.
- A private PostgreSQL backup was restored into an isolated database. Index
  migration 42 preserved the populated data and row-security inventory, and
  restored credentials were decrypted with the existing local vault key without
  logging their values. This is not a GCP KMS recovery test.
- Terraform configuration and mock plans are checked locally. A mock plan does
  not provision resources or test their behavior.
- Local restore safety now refuses a live restore while known native API/worker
  processes are running. It validates decompression before database access, uses
  a single SQL transaction and restarts only previously running Docker services.
  Backup directories and temporary files are private. No live restore was run.

See the dated HTML report for commands, measured results, failures and scope.
An elapsed local copy test is not service RTO; a consistent dump is not proof of
regional RPO. Source hashes are evidence, not approval of a dirty working tree.

## Gates that still block production

| Gate | Required evidence | Prerequisites |
| --- | --- | --- |
| Reviewed release identity | Approved source revision, exact schema, image/installer digests, SBOMs and signatures | Review of the existing working tree and configured protected release destination/signing |
| Hosted identity and access | WorkOS MFA, invitations, organization switching, role denial, token revocation, SSO/SCIM and real two-organization journeys | Invited test organizations and configured WorkOS/GCP staging |
| Managed database, Redis and vault | Least-privilege roles, verified TLS/CA, distributed limits, actual KMS encryption/decryption and fail-closed outages | Approved managed services, identities and secret versions |
| Recovery and failover | Isolated PITR, regional promotion, writer fencing, traffic switching, Temporal reconciliation and a successful authenticated workflow | Prepared primary/DR deployment and approved drill spend |
| Recovery objectives | Measured RPO ≤15 minutes and RTO ≤60 minutes for data loss and regional failure | Actual end-to-end drills and recorded timestamps/data-loss probes |
| Performance | 25 organizations, 250 users, 50 workflows and 20 provider requests; required latency/error bounds | Isolated staging with deterministic test providers and load observability |
| Soak | 24-hour run with stable resources and terminal accepted work | Same certified profile and monitored workers/database/leases |
| Independent security | Grey-box penetration test, remediation, focused retest and no unresolved high/critical findings | External tester, agreed scope, both organizations and all roles |
| Promotion and rollback | Migration, canary, traffic promotion, admission-policy denial and rollback rehearsal | Reviewed immutable artifacts and approved deployment configuration |

## Preparation before approval

Prepare the Terraform plan, application/image scope, primary/DR resources, DNS,
secret inventory, IAM identities, cost assumptions, billing alerts, spend ceiling,
rollback procedure and test-data policy. Confirm account/project ownership and
WorkOS/Temporal configuration without placing credentials in chat or reports.

The SaaS hardening plan explicitly requires deployment credentials and spend
approval after the concrete plan is reviewable. Do not apply Terraform, launch a
restore clone, run a paid load/soak campaign or invite organizations merely to
change this checklist to green. Independent testing and a 24-hour soak cannot be
replaced with mock tests, labels or estimates.

## Operating the local build

Use `make local-backend-stop` or the documented native process manager before a
live restore. Keep backups and the local vault key separately protected. Prefer
restoring into an isolated database first. Existing migration files are
forward-only; retain the previous API/console artifacts for application rollback.

The report remains **awaiting review** until the owner accepts it. Certification
stays **blocked** until every applicable external gate has actual evidence.
