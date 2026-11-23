# Production roadmap: four weeks to a private production launch

**Written 13 November 2026 · target launch Friday 11 December 2026 · buffer to 18 December.**
This plan builds on, and does not replace, [production certification](production-certification.md),
[P0 release hardening](p0-release-hardening.md), [private SaaS beta hardening](private-saas-beta-hardening.md)
and the [hosting rollout plan](hosting-rollout-plan.md). Those documents define the gates; this one orders
them against a calendar.

## 1. What "production" means for this date

Full **beta certification** needs an independent grey-box penetration test with external retest, a 24-hour
soak, measured PITR and regional-failover drills (RPO ≤ 15 min, RTO ≤ 60 min) and the 25-organization load
profile. Four weeks is enough for most of that only if the outside parties are booked this week. So the
roadmap has two finish lines:

| Finish line | Date | Meaning |
| --- | --- | --- |
| **Private production launch** | 11 Dec 2026 | Real hosting over HTTPS, real sign-in with MFA, 1–3 invited organizations, recovery proven at small scale, no known critical or high security finding open. Public signup stays off. |
| **Beta certified** | Q1 2027 | Every gate in the beta list has recorded evidence, including the independent test and the 24-hour soak. Only then may Rori be called beta certified. |

Do not call the December launch "enterprise ready" or "certified". Say "private launch for invited organizations".

## 2. Where Rori stands today

| Area | State |
| --- | --- |
| Product capability | Verified external actions with provider evidence, governed MCP calls, GitHub reads, per-project notifications (email, Telegram, webhook, API call), multi-tenant platform admin (tenants, limits, suspension, read-only project sharing, role table) |
| Tenant isolation | Forced row-level security on private tables, including the newest (external actions, notification channels). Platform tables are global by design and reachable only through narrow functions. Tested as the restricted database role |
| Quality | All Go unit tests, four database suites on fresh databases, 828 console tests, typecheck and lint pass. Aggregate Go coverage is still below the 65% release gate |
| Release identity | **Blocked: about 56 changed files are uncommitted** on branch `refactor/resilience-20261031`, and nothing since commit `cce2c47` is pushed |
| Hosting | Not deployed. Terraform exists (Cloud Run, load balancer, hardening); a mock plan is not a deployment |
| Identity | WorkOS code exists; real MFA, invitations and org switching are untested against a real tenant |
| Recovery | Local restore verified. No KMS recovery, PITR or regional failover has run |
| Unrun in practice | A full agent run executing an approved MCP call, ticket or refund against a real provider; real Telegram and TLS/login SMTP delivery |

## 3. Decisions needed in week 0 (by Tue 17 Nov)

Everything on the critical path waits on these. Recommended defaults are in bold.

| Decision | Options | Why it blocks |
| --- | --- | --- |
| Hosting target | **GCP Cloud Run per the existing Terraform**, or one private host | Changes the recovery story and which gates apply |
| Spend ceiling | An approved monthly figure plus a one-off figure for drills and the soak | Terraform apply, managed Postgres, Redis and Temporal cost money |
| Domain | `control.<your domain>` and a tenant-facing address | TLS, callbacks, WorkOS redirect URIs |
| Identity provider | **WorkOS, as built** | Needs an account, MFA policy, redirect URIs |
| Penetration tester | A vendor or independent person, scope = two organizations, all roles | Lead time is the longest of any item; book it now |
| First tenants | Who the 1–3 invited organizations are and which projects they may see | Drives the rehearsal data and the launch checklist |
| Temporal | Temporal Cloud, or self-hosted for the launch | Recovery drill depends on it |

## 4. Four-week plan

### Week 1 (16–20 Nov): freeze, identify, stage

Goal: a reviewed, committed, reproducible build and a staging environment that exists.

- Commit and push the current work in reviewable pieces; open a pull request; get an independent review of the
  diff. This closes the largest part of **B01** (release identity).
- Create the staging project; review and apply the Terraform plan with the approved ceiling; pin images by digest.
- Configure WorkOS in staging: MFA mandatory, redirect URIs, signing-key endpoint (**B04**). Disable bootstrap
  authentication in production configuration and set `RORI_PLATFORM_ADMIN_EMAILS` (see [tenancy](tenancy.md)).
- Managed Postgres with distinct runtime and migration roles (**B05**), Redis with verified TLS (**B06**), KMS key for the vault.
- Book the penetration test; send the scope, the threat model and two test organizations' details.
- Raise the Go coverage gap: list the packages below threshold and assign tests (the gate stays at the documented number).

**Exit:** staging URL serves the console over HTTPS; a real user signs in with MFA; the build is reproducible from a clean tag.

### Week 2 (23–27 Nov): prove tenancy, identity and the release pipeline

Goal: two real organizations behave correctly end to end on staging.

- Run the real two-organization journey: invitation, sign-in, organization switching, role denial, token revocation,
  suspension and reactivation, shared-project visibility and revocation (the new tenancy features, on real identity).
- Audit every module added since the last audit for tenant leakage: external actions, notification channels, the
  platform functions, exports, async workers. Record the audit.
- Protected release pipeline (**B09**): scanning, signed digests, SBOM and provenance, exact-revision test and security gates.
- Deployed-origin checks for hosted configuration (**B03**): app origins, callbacks, project bindings, exact CORS; unknown hostnames denied.
- Run authenticated OWASP ZAP and the full security workflow against staging images; fix everything high or critical.
- Real provider evidence: run one approved MCP call and one GitHub read through a full agent run against a sandbox
  provider; deliver one notification on each channel (real Telegram, real SMTP with TLS and login).

**Exit:** the two-organization journey passes on staging with recorded evidence; ZAP shows no open high or critical.

### Week 3 (30 Nov–4 Dec): recovery, load, rollback

Goal: failure behaves the way the runbooks say.

- Isolated point-in-time restore with the v2 checker (**B07**); record measured RPO and RTO honestly, even if they miss the targets.
- Writer fencing and a failover rehearsal if a second region is in scope (**B08**); otherwise document the single-region envelope.
- Deterministic load profile on staging, scaled to the launch size first (3 organizations), then the full 25-organization profile if time allows.
- Start the **24-hour soak** by Wednesday 2 Dec so it finishes before the weekend review.
- Migration, canary, promotion and rollback rehearsal with the exact release artifacts. Migrations are forward-only, so rehearse
  application rollback with the previous images and verify the new schema stays compatible with them.
- Penetration test runs (typically this week); triage findings daily.

**Exit:** restore, rollback and the soak have recorded results; pentest findings are triaged.

### Week 4 (7–11 Dec): fix, rehearse, launch

Goal: a calm launch day.

- Close every high or critical finding and retest it. Anything unfixed that is not high or critical becomes a dated, owned ticket.
- Full dress rehearsal on staging from a clean tag: deploy, migrate, sign in, create the first tenant, share a project, trigger every notification channel, suspend and reactivate, roll back.
- Production go/no-go meeting on Wednesday 9 Dec using section 6. Freeze changes after it.
- Thursday 10 Dec: deploy to production with the first tenant only, bootstrap authentication confirmed off.
- Friday 11 Dec: launch to the invited organizations. Watch dashboards, error budget and the notification channel for the first day.
- Buffer 14–18 Dec: reserved for slippage. Do not plan new features into it.

## 5. Critical path and risks

| Risk | Effect | Mitigation |
| --- | --- | --- |
| Penetration test cannot be scheduled by mid-December | Cannot claim an independent test | Book in week 0; if it slips, launch with the internal audit and ZAP only, state that in the launch note, and keep invitations to one trusted organization |
| Spend or account approval late | Everything after staging slips day for day | Decide in week 0; staging can be a reduced-size profile first |
| WorkOS MFA or invitation behavior differs from the code's assumptions | Rework in week 2 | Test the real flow on day 1 of week 1, not week 2 |
| Soak finds a leak or lease bug | A fix plus a second 24-hour run | Start it on 2 Dec, leaving time for one rerun before 9 Dec |
| Large uncommitted diff hides a defect | Late surprise | Review and merge in week 1; do not add features after week 2 |
| Real provider behavior differs from the mocks | External actions misreport | Week 2 sandbox run; keep unknown outcomes as manual review, never retried |
| Single-person bottleneck | Parallel tracks stall | Name an owner per item; decide what you will not do (see section 7) |

## 6. Go/no-go checklist (9 December)

Every line needs a link to evidence, not a statement.

1. A clean, reviewed, signed release identity: commit, schema hash, image digests, SBOM (B01, B09).
2. Production starts with bootstrap authentication off and a configured platform administrator (B04, [tenancy](tenancy.md)).
3. Real two-organization journey passed on staging, including suspension and shared-project revocation.
4. No open critical or high finding from ZAP, the security workflow or the penetration test.
5. A restore into an isolated database passed the v2 checker; measured RPO and RTO recorded.
6. A rollback rehearsal with the exact artifacts succeeded.
7. The soak completed with stable resources and terminal accepted work.
8. Alerts reach a person: error rate, queue depth, failed dispatch, certificate expiry, disk, and the notification-delivery failure counter.
9. Backups are scheduled, encrypted, and one has been restored this month.
10. Runbooks exist for: restore, rollback, suspending a tenant, rotating the vault key, revoking a token, and an unknown external-action outcome.
11. Support path: who answers an invited organization, how fast, and where they report a problem.
12. Legal basics for invited organizations: terms, privacy notice, data location and deletion policy, and a licence decision for Rori itself (it has none today).

## 7. Explicitly out of scope for 11 December

- Public signup, billing and plan enforcement beyond the two numeric limits.
- Custom roles or per-project roles inside an organization.
- Radar and Fly-Brain as external products; they stay private unless separately bound and reviewed (B11).
- The 25-organization production load and multi-region failover, if time runs out; they move to the beta-certification list.
- New agent capabilities. Feature work stops after week 2.

## 8. After launch: toward beta certified

Independent retest evidence, the full 25-organization profile with its 24-hour soak, measured regional failover,
Go coverage at the release threshold, SSO and Directory Sync with a real customer, the console page for the
external-action journal, and MCP authorization headers. Review this roadmap weekly during launch month and record
what moved and why.
