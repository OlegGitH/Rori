# Private SaaS beta hardening

This document records the implemented organization, identity, resilience, cloud,
and security boundary for the invited Rori beta. It also separates code that
is ready for staging from release gates that require real cloud services or an
independent assessor.

## Implemented application controls

### Organization isolation

- Every customer-owned record carries `organization_id`.
- PostgreSQL enables and forces row-level security on every private table.
- Repository transactions set the transaction-local `jarvis.organization_id`.
- Organization-aware composite foreign keys prevent cross-organization parent
  references.
- Run, device-job, work-item, Radar-news, and weekly-report uniqueness is scoped
  to the organization where appropriate.
- New Temporal executions use `JarvisRunV2` or a device workflow v2 with the
  organization ID in immutable workflow input. V1 workflows remain registered.
- Authentication and device enrollment use narrow security-definer functions;
  the application role has no general RLS bypass.

### Identity and credentials

- Browser authentication uses WorkOS AuthKit hosted sign-in, callback, refresh,
  logout, and organization switching.
- The Go API verifies RS256 JWT signatures through cached JWKS and validates the
  issuer, audience, lifetime, user, organization, session, and role claims.
- The local membership remains authoritative for roles and membership status.
- Signed WorkOS webhooks are bounded, timestamp checked, idempotent, and ordered.
  A delayed older membership event cannot reactivate a deleted membership.
- CLI personal tokens and automation service tokens are organization scoped,
  hashed with SHA-256, expiring, scoped, revocable, and prefixed `jv_pat_` or
  `jv_svc_`.
- Production startup rejects the bootstrap token and requires WorkOS, Redis, and
  Cloud KMS configuration.
- Provider secrets use Cloud KMS authenticated encryption in production. A
  one-shot command migrates legacy local envelopes without logging plaintext.

MFA, SAML SSO, and SCIM are enforced or configured in WorkOS. They are not
implemented as local authentication protocols.

### Rate limiting and provider resilience

- Cloud Armor provides the coarse edge throttle in Terraform.
- Redis Lua scripts implement atomic user, organization, device, credential-test,
  token-issuance, and run-submission limits.
- Rejected requests return `Retry-After` and standard `RateLimit-*` fields.
- Failed sign-ins have their own budgets, checked before any database work:
  20 a minute per presented token (a token over budget keeps getting 401, so
  clients still ask the person to sign in again) and 300 a minute per public
  address (then 429). Loopback and private addresses, where the console and
  lab proxies call from, get no address budget, and a token that signed in
  within ten minutes passes an address penalty, so expired sessions cannot
  lock out valid users. Honeytoken uses count only toward the address budget,
  so a decoy is never silenced by its own. At most 16 refused sign-ins are
  recorded at once; extra records are dropped, except honeytoken uses.
- Rate-limited computer (device) requests are recorded under the device's
  organization, looked up from the device record.
- Mutations fail closed when Redis is unavailable. Reads use a conservative
  process-local fallback and emit an operational warning.
- PostgreSQL atomically enforces 5 active runs per user, 10 per organization,
  and 50 deployment-wide.
- Provider leases enforce 5 concurrent attempts per organization and 20 globally.
  Lease identity includes organization, credential, provider, and model.
- Five transient failures within one minute open a provider/model circuit for
  one minute; only one half-open probe is admitted.
- Provider errors retain safe status, code, request ID, retry delay, and
  terminal/transient classification. Authentication, billing, exhausted quota,
  invalid request, and refusal errors are terminal.
- Provider backpressure is stored as `waiting_provider`, with a reason and next
  attempt time. Temporal uses durable retry delays and no generation exceeds
  three actual provider attempts.
- Quick/standard calls use 90 seconds, specialist calls 120 seconds, and hard
  final synthesis 180 seconds. Activities use a four-minute timeout.
- Final synthesis switches to a saved-record package capped at 96 KiB when full
  replay is too large. It preserves stable job, result, and evidence references
  and discloses omitted detail.

## Cloud deployment

Terraform under `deploy/terraform` defines:

- primary `europe-west1` and standby `europe-west4` networks and Cloud Run
  revisions;
- separate API, worker, migration, backup, deployment, and web identities;
- per-secret IAM grants rather than project-wide secret access;
- Cloud Run services behind a global HTTPS load balancer and Cloud Armor;
- a two-instance Cloud Run worker pool;
- Cloud SQL PostgreSQL Enterprise Plus with regional HA, PITR, 14 days of logs,
  30 daily backups, CMEK, private networking, and a cross-region replica;
- HA Memorystore Redis;
- Cloud KMS keys and Secret Manager containers.

Secret values, DNS, the WorkOS tenant, and the Temporal Cloud namespace stay
outside Terraform state. Images must be pinned by digest.

## Verification completed locally

- Go race tests across all packages.
- PostgreSQL migration through version 19.
- Two-organization forced-RLS isolation audit.
- WorkOS JWT, webhook signature, duplicate, and out-of-order membership tests.
- Distributed rate-limit and provider lease/circuit tests.
- API integration tests for credentials, roles, decisions, work, Radar, device
  enrollment, and conflict handling.
- Temporal v1/v2 unit and replay-oriented workflow tests.
- A full Docker restart scenario that stopped API and worker, restarted
  PostgreSQL and Temporal, and recovered a saved run to a completed answer.
- Next.js unit, type, lint, and production-build checks.

The resilience packages currently exceed their unit coverage targets:
identity 81.4%, rate limiting 93.3%, and provider control 88.2%.

## Mandatory staging and beta gates

The application must not be described as beta certified until all items below
have recorded evidence:

1. Apply and review the Terraform plan in the real GCP staging project.
2. Configure WorkOS mandatory MFA and test real invitations, organization
   switching, refresh rotation, SSO, and Directory Sync.
3. Connect a Temporal Cloud multi-region namespace and exercise v1/v2 recovery.
4. Run the isolated Cloud SQL PITR and regional-failover drill. Record RPO at or
   below 15 minutes and RTO at or below 60 minutes.
5. Run the deterministic 25-organization, 250-user, 50-workflow, 20-provider
   load profile, followed by its 24-hour soak profile.
6. Raise overall Go, durable-execution, server-startup, and whole-web coverage to
   the release thresholds. Current aggregate Go coverage remains below 65%.
7. Run authenticated OWASP ZAP and the complete security CI workflow against
   staging images.
8. Commission the independent two-organization grey-box penetration test and
   close every critical and high finding with external retest evidence.

The scripts, CI jobs, threat model, load profile, and recovery runbook needed for
these gates are present. The measured cloud evidence and independent penetration
test cannot be manufactured by the local test environment.
