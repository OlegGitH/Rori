# P0 release hardening

**Current decision: production release remains blocked.** This page distinguishes code corrections from deployment and certification evidence. A passing mock or a running local website does not close a production gate.

The owner requested the release blockers **B01–B12**. The work is tracked as **WRK-000152**, with initial Codex session **ALT-000059**, independent signed-in Claude review **ALT-000060**, bounded Codex coverage assignment **ALT-000061**, follow-up Claude review **ALT-000062**, local quality-gate continuation **ALT-000063**, security/recovery continuation **ALT-000064**, project-form/request-lifetime continuation **ALT-000065**, and console coverage continuation **ALT-000066**. Contributions wait for human acceptance. Existing API credits, native runs and their budgets are unchanged.

**Updated: 24 October 2026.** The first review is preserved, corrections were reviewed again, and no report has been accepted automatically. Expired worker windows were not extended.

## Console 0.2.29 — 25 October

**Rori 0.2.29** is a console-only change; production release remains blocked. A full run of the console browser suite against 0.2.28 reproduced a misleading message. When the API's per-identity rate limit answered the identity check with HTTP 429, **Alien Agents** told a signed-in administrator to sign in; **Project Scans** had the same code. Both pages now ask for sign-in only on HTTP 401. A rate limit or outage says the access check failed, and changes stay disabled until the role is confirmed. The `/api/auth/me` route keeps the upstream status and no longer describes every failure as missing authentication.

That run's two browser failures, project website access and runtime fallback, were these 429 responses; both tests pass when run alone. Screenshots and the run log are in `artifacts/console-0.2.29-20261025/`. The suite uses one operator identity for its whole run, so it can exceed the per-identity read limit. The limit is a security control and is unchanged; running the full suite reliably needs a dedicated test identity or slower pacing.

## Console 0.2.28 — 25 October

**Rori 0.2.28** is a console-only change; production release remains blocked. **The console coverage gate now passes:** 728 unit/rendered tests across 68 files measure **82.50% statements, 76.93% branches and 80.83% functions** against the unchanged 75/75/70 thresholds and unchanged production scope, and `npm run test:unit:coverage` exits successfully. Seven consecutive coverage runs passed. The suite timeout is now 15 seconds because a file's first rendered page can exceed Vitest's 5-second default under coverage instrumentation; this bounds hangs and does not affect what is measured. This is a local measurement of the working tree, not the exact-revision report B10 requires.

The new rendered tests cover the dashboard, usage widget and readiness panel, live architecture map, work intake dialog, computer agents page, project scan agents, mobile mission control and the notification bell and event center, plus the platform API contract. They reproduced and verified six corrections:

- **Create and download agent** on Computer Agents could not provision a computer: the shared `Button` defaults to `type="button"`, and the form has several fields, so pressing Enter could not submit it either. It now submits the form.
- The work intake **Review & save** step listed success criteria untrimmed and could list blank lines that were never saved. The review now shows exactly the saved list.
- Opening a run from a notification marked an already-read event read again, sending a redundant request. Only unread events are marked.
- A failed enrollment revocation was silent and left the enrollment looking revocable. The error is now shown.
- Red Team campaigns re-selected every case when the operator cleared them all. Clearing now leaves none selected and disables the start button.
- Agent Court suggested a 0–1 corrected score and accepted any number, while critic scores are 0–10. The hint now says 0–10 and **Overturn** stays disabled outside that range.

## Console 0.2.27 — 25 October

**Rori 0.2.27** is a console-only change; production release remains blocked. The **Agent Fleet** page now lists Rori, specialist jobs, computers and Alien guests in one table with icon status pills and a *Needs attention* list. Issues come only from saved records: failed runs and jobs, offline/suspended/pending computers, expired or stranded guest leases, reports awaiting review, open security findings and risk scores of 80 or more. A failed job is shown as **Failed** rather than suspended, unscored identities show no risk number, and Temporal error wrappers are reduced to their cause. It adds 10 rendered/view-model tests.

New rendered coverage for the Models, Costs, Project Portfolio and Users pages reproduced three more forms whose primary button could not submit, because the shared `Button` defaults to `type="button"`: **Save operations** (Project Portfolio editor), **Create identity** and **Issue** (Users & Access). A fourth, the live-catalog search in the provider finder, only worked with Enter. All four now declare `type="submit"`; the tests fail without the fix.

The same day the local stack was recovered after a disk-full event (PostgreSQL WAL recovery, a 268-byte NUL tail removed from the Redis AOF, stale container state cleared), with backups taken before each change. Two verification scripts were corrected: the running-stack smoke check now reads Fly-Brain 0.1.2's JSON health and asserts its persisted-ideas contract instead of the retired 15-idea static seed. Fly-Brain's server accepts plain HTTP only for loopback hosts and `host.docker.internal`, which local Compose uses to reach the API on the same machine.

## Latest local fixes — 24 October

The console candidate is **0.2.26**. The shared runtime is patched to **Next.js 16.4.6** (from 16.4.3 on 25 November 2026, for seven moderate advisories in caching, image optimization and response handling); the production npm audit reports no known advisories. This audit is not a penetration test. The earlier rendered-component tests reproduced three problems and verified their fixes:

- An older backend poll could replace newer records or mark a recovered connection offline. Snapshot and readiness requests now discard stale responses and stop publishing after unmount.
- A typed rotation key could appear when selecting a different credential. Changing or closing credential controls clears the rotation draft.
- A newly rotated credential could display the previous key's successful connection result. Rotation and revocation now discard that cached result; testing remains an explicit user action.

The next console coverage pass adds **136 rendered cases** across Security Center, finding triage, incidents, quarantine, Memory Firewall, tool/supply-chain views, decisions, evidence, provenance, missions, budget controls, activity, traces, replay, audit and reliability. Tests reproduced and verified six corrections:

- **Save proposal** and **Launch mission** now explicitly submit their forms.
- Pending decision requests lock conflicting adoption/rejection controls; the shared action guard prevents duplicate requests.
- Memory Firewall shows interception-read errors instead of hiding them behind loading.
- Mission intake shows project-list failures and retains rejected mission drafts.
- Switching missions clears the preceding run's budget draft by giving each run its own budget-control instance.

These tests call typed mocks and saved fixtures; they do not change real incidents, quarantine settings, decision authority or run budgets. Browser checks separately exercise the actual provider/context path. The entire representative coverage scope and 75/75/70 gates remain unchanged.

The project continuation adds 57 rendered regression cases. It reproduced three non-submitting forms: **Create project**, **Save changes** and objective **Add**. Those buttons now explicitly submit their forms. Save failures retain the draft and show the error; a successful save invalidates older portfolio reads so delayed data cannot erase a persisted record. Project selection and filtering controls now have explicit accessible names. A real saved-data mobile check also reproduced portfolio overflow: its grid now constrains column widths, stacks filters and wraps long saved content. The candidate includes a390-pixel browser regression with long source text.

Project-board reads now belong to the selected project and request generation. Navigation immediately hides the previous project's records. Late responses, late errors, older polls and retained callbacks cannot overwrite the current board. A response containing a different project ID is rejected. These client checks supplement server authorization; they do not replace organization isolation. Polling remains five seconds.

Repeated browser checks also reproduced a topology initialization failure: equivalent controlled node objects were rebuilt on unrelated dashboard renders, invalidating the graph library's measurements and leaving nodes hidden. Equivalent graph data now retains object identity; real status, label and membership changes still update. Four rendered contract cases cover this behavior. The original failures and real-browser rechecks are retained in the report.

The outage also exposed readiness reporting success while the database was unavailable. `/readyz` now requires a successful database probe bounded to two seconds, returns 503 on failure, and recovers without restarting the API. Starting and stopping instances remain unavailable. Request cancellation propagates to the probe and private dependency errors stay out of responses.

Local membership administration also prevents removing the last active administrator. Competing demotions are serialized per organization and one is rejected with a conflict. Inactive, globally suspended and other-organization administrators do not satisfy this check. Signed identity-provider deprovisioning remains authoritative; this safeguard never keeps a revoked identity active.

Recovery inventory **v2** covers ordinary and partitioned tables in every application schema, exact policy definitions and policy roles, enabled/forced RLS, partition parents and bounds, direct row counts and application ownership. Unsupported foreign tables or materialized views fail inspection explicitly. Old v1 baselines must be captured again from the approved frozen source. This is a read-only structural check, not complete recovery certification.

Release publication now requires an exact match with `RELEASE_IMAGE_REPOSITORY`, configured by the release administrator. The check runs before cloud credential acquisition. Both backend base images are pinned by verified registry digest. The mock provider is confined to the explicit `integration-test` target and a separate Compose image; the default `production` target excludes it. Image builds, scans and actual publication still require the protected release pipeline.


## What changed

| Gate | Local correction | What still closes the gate |
| --- | --- | --- |
| B01 · Release identity | A clean-source manifest records commit/tree, schema and migration hashes; dirty source fails. Terraform state, private variables and provider caches are ignored. | Review the existing large working tree, create approved commits and immutable release artifacts. No bulk commit or signed tag has been invented. |
| B02 · Background execution | API instances retain CPU without requests and have a minimum of two in the active region. Mock plans check this. | Demonstrate dispatch, reconciliation and maintenance progress with no browser traffic on the real host. |
| B03 · Hosted configuration | Explicit API listener, production console auth, HTTPS callbacks, app origins and exact project bindings. Optional project apps are excluded by default. | Verify each selected deployed origin, identity, callback and health contract. |
| B04 · Identity | Production requires an explicit HTTPS WorkOS signing-key endpoint and rejects misspelled environment names; development bootstrap stays forbidden in production. Cloud Run service, job and worker-pool markers require an explicit production environment. | Real hosted WorkOS MFA, invitation, token audience/issuer/session and organization-switch tests. Never weaken verification to make a sample token pass. |
| B05 · Database authority | Grants use the actual quoted database name. Runtime and migration secrets are distinct. Production rejects privileged database roles, privileged memberships and schema/table ownership. A non-default isolated database was tested. A reproduced cross-organization user-suspension bug now updates only the active membership; the two-organization regression passes with the restricted application role. Local updates also preserve one active administrator, including under competing demotions. Production also requires verified PostgreSQL TLS and an explicit root certificate, including the separate cloud recovery checker. | Provision and test actual Cloud SQL roles and identity-registry authorization. The global organizations/membership registry remains a trusted API boundary, not forced organization RLS. |
| B06 · Redis trust | Both limiter and provider admission use the configured CA and verify server identity; insecure verification and production plaintext Redis are rejected. Regional Redis AUTH credentials use immutable secret references. Web runtimes lose private Redis/DB network access. | Negative and recovery tests against actual Memorystore certificates, quotas and multiple deployed replicas. |
| B07 · Restore evidence | A separate read-only v2 checker compares all application schemas, ordinary/partitioned tables, policy hashes and roles, enabled/forced RLS, partition structure, unscoped rows, direct record counts, safe runtime role and event watermark. The drill no longer migrates restored data or falsely declares RTO success. | KMS credential decryption, Temporal reconciliation/receipts, two-organization access, a successful workflow and measured service RPO/RTO. These are explicitly not certified by the checker. |
| B08 · DR dependencies | Region-local Redis, DB secrets/CA and worker pools; a distinct multi-region vault key; pre-provisioned regional load-balancer endpoints. API and workers refuse DR activation before declared database promotion and primary reactivation after promotion without a separately re-established primary. Eight mock plans include failback, encryption, AUTH and invalid key-URL and inactive-region invoker cases. | Actual database promotion, fencing, key access, traffic switch, recovery and rollback. A configuration flag is not proof of promotion. |
| B09 · Release pipeline | Every selected deployment image gets scanning, digest signing, SBOM/provenance and exact-revision Test/Security gates. Publication requires a protected release environment. Actions and secrets are pinned; only protected main can publish, the environment requires protected branches/reviewers, and the source manifest is attested to each digest. Temporary evidence is outside the source checkout. Deployment requires a reviewed Binary Authorization policy. Migration has a dedicated job/credential. Publication is bound to the approved GAR repository, backend bases are digest-pinned, and the mock provider has a separate test-only image target. | Run the protected pipeline, verify the real admission policy rejects unsigned images, and implement/rehearse the exact migration → canary → traffic promotion/rollback procedure. The CI definition has not published or deployed anything locally. |
| B10 · Quality | Coverage now includes console features, hooks, stores, library code and server-side services. CI checks overall/package gates and cannot use services-only coverage to claim whole-console readiness. | Reach the agreed thresholds with meaningful tests and run the full exact-revision report. The 25 October console measurement is 82.50% statements, 76.93% branches and 80.83% functions (728 tests); it passes 75/75/70 locally and still needs the exact-revision report. The earlier 40.97/33.98/36.72 measurement failed. ALT-000061 contributed 40 host-verified tests without lowering those gates. The original baseline was 16.32/13.34/14.81. The 14 lint errors are fixed; lint passes with 10 warnings. The latest PostgreSQL-backed Go profile passes all Go coverage gates (68.07% overall, 61.89% startup, 74.16% durable). Production coverage scope is unchanged. |
| B11 · App exposure | Radar/Fly-Brain already have local project access checks; hosted app inclusion now requires explicit bindings and separate web identities. Default cloud scope is the private core. | Test all selected public, alternate and direct serving origins; confirm private user data is never served as public demonstration data. |
| B12 · Beta certification | Requirements remain visible and block certification. No report marks them passed from source inspection. | Real identity/tenancy, isolated restore and failover, load, 24-hour soak and independent penetration testing. Resolve every high/critical finding before invitations. |

## How to read the evidence

The latest console-coverage HTML report is `artifacts/p0-console-coverage-20261024/report.html`; the previous project-reliability report is `artifacts/p0-projects-20261024/report.html`; the prior security/recovery report is `artifacts/p0-finish-20261024/report.html`; the previous quality report is `artifacts/p0-lint-20261023/report.html`; the preceding implementation/review report remains at `artifacts/p0-hardening-20261022/report.html`. Machine-readable findings and individual command logs sit alongside each report. Read the timestamp and scope. The initial independent review inspected a copied, hashed source snapshot; changes after that snapshot require a new review.

The **24 October exact-source** PostgreSQL-enabled Go coverage run passes every configured Go gate: **68.07% overall**, **61.89% startup**, **74.16% durable**, and **83.52% recovery**. All identity, provider-admission, limiter and verified-transport gates pass. The focused recovery/membership tests ran with the race detector against a new isolated database; startup readiness race tests also pass. Frozen runner and source hashes are saved with the report.

The broad Go race run passed 832 test cases and skipped 132 credential/infrastructure-dependent cases. The subsequent complete PostgreSQL-enabled, cross-package coverage run passes **67.98% overall**, **61.30% for `cmd/rorid`**, and **73.95% for `internal/durable`**. Identity, rate limiting, provider admission, Redis TLS and database TLS packages all meet their 80% gates. The earlier package-only 33.9% run skipped database tests and is retained as historical evidence, not the current complete result.

The **24 October coverage continuation** console suite passes **471 tests** across 46 files: 136 new security, trust, mission and observability cases supplement the prior 335 cases. Console coverage is **40.97% statements /33.98% branches /36.72% functions**, still below 75/75/70. Statements increased from 29.57%. Production scope and thresholds are unchanged; the coverage command therefore exits unsuccessfully despite passing behavior tests. The four newly covered feature files reach 99–100% statement coverage. That is file coverage, not whole-application readiness. Browser results are recorded separately in the latest HTML report. Browser mutations use intercepted fixtures; they neither change the owner's records nor prove database persistence. The 25 October measurement under Console 0.2.28 supersedes these figures.

The preceding patched console passed twelve focused Chromium cases for local sign-in, authority/backend failures, mobile graph containment and credential lifecycle. Those logs remain under the prior report; they are historical until repeated against the new candidate.

The console upgrade is **Rori 0.2.26**; candidate build, browser checks and local promotion must be confirmed in the latest report. The previously verified other local standalone versions remain **Mobile App Studio 0.1.3**, **IncomeManager 0.1.3** and **Citizen Scientist Lab 0.1.2**, all built with Next.js 16.4.3. The app unit suites pass 22, 10 and 14 tests respectively. Radar 0.1.4 and Investment 0.2.7 use the patched shared runtime as development servers; their type/unit checks pass. Authenticated saved-data and 390-pixel layout checks cover all six sites. These local checks are separate from cloud certification and from the older app-specific browser suites below.

The separately preserved **23 October** app verification passed Mobile App Studio's 22 unit/8 browser tests and IncomeManager's 10 unit/3 browser tests; their standalone builds at that checkpoint were **0.1.2**. Those results do not count toward console coverage and were not rerun as part of the 24 October focused console changes.

The first full coverage attempt ran package tests but failed its final merge because the runner was edited during execution. Its failed log is preserved. The successful repeat used a frozen script copy and an independent disposable PostgreSQL instance; no application database was replaced or migrated.

### P1 continuation

**P1 started on 25 October at the owner’s explicit request, with P0 still open.** The previous sequencing recommendation was to finish P0 first; this continuation does not waive any release gate. Focused R0/P0 race checks, 34 release-control tests and the running-stack smoke check passed again. The earlier full report still contains failed smoke/E2E stages; a passing focused rerun does not turn that report green.

B13 now uses recent Temporal workflow **and** activity polling, with a 90-second observation window and a two-second shared lookup deadline. Missing, invalid, future-dated or stale timestamps cannot count as fresh. Partial lookup failure stays unknown. Busy workers may stop polling, so missing fresh polls does not prove a crash; recent polling does not guarantee task capacity or completion. Topology uses the same observation rules. Model-profile timestamps are no longer worker heartbeats. Device counts distinguish registrations from recent signed heartbeats and do not claim executable capabilities or tool authority.

The first B14 correction labels provider credentials as configured until tested and describes saved successful tests as historical observations, not live credit or quota checks. The dashboard avoids a “Ready” headline while checks need attention. That first checkpoint still left the broader Radar ticker, seeded/derived scoring and documentation review open; the R1 local-completion section below records the continuation. No provider request is made by the readiness check.

This is local implementation and verification, not B01–B12 closure or production certification. Evidence: `artifacts/r0-r1-20261025/report.html`.

## Use the restore checker safely

`restorecheck` is a separate executable included in the backend image. It does not run Goose, repair records, contact providers or replay workflows. It needs an approved read-all **recovery database role**; the restricted application credential must not silently return partial counts.

1. Prepare a maintenance window or an appropriate consistent snapshot. The source baseline and backup/restore point must represent the same quiesced data. Exact record counts are not a general proof of a live point-in-time recovery with ongoing writes.
2. Supply `DATABASE_URL` through a private environment or secret store, never a command-line password. Set `RESTORE_SOURCE_INSTANCE` to the approved source identity.
3. Run `restorecheck snapshot` and retain its JSON privately with the source image/schema and backup evidence.
4. Restore into a separate database whose name starts with `rori_restore_`. Set `RESTORE_EXPECT_DATABASE`, `RESTORE_BASELINE_FILE`, `RESTORE_POINT`, `RESTORE_SOURCE_INSTANCE` and `RESTORE_SOURCE_DATABASE` explicitly. The checker checks the target before scanning its tables and rejects clone-generated baselines and mismatched source/restore-point metadata.
5. Run `restorecheck verify`. Its success is **database structure/count inspection only**, with `recovery_certified: false` and the remaining checks listed.
6. Independently verify restored credential decryption, Temporal/application consistency, tenant denial and a real authenticated task. Measure time to the working service and actual lost durable work before asserting RPO ≤15 minutes or RTO ≤60 minutes.

Inventory v2 hashes policy definitions and inspects ordinary and partitioned relations across application schemas. Counts and policy hashes still cannot prove restored credential access, hosted authorization behavior or workflow recovery. Those remain independent recovery gates.

The cloud drill script has separate **clone** and **verify** phases. It requires explicit cloud-mutation/spend authorization, isolated target names, private networking and numeric secret versions. It never renames or repairs a live database automatically. Clone needs only clone-specific inputs; verification requires its own pinned image, credentials, baseline and private network. A cloned instance can retain source users and networking: rotate drill credentials and verify isolation before running checks. Do not execute it until the reviewed credentials, baseline, target and cost are approved.

## Deployment boundaries

- No GCP apply, paid infrastructure, public deployment, provider credit purchase or independent security engagement was performed for these local fixes.
- The current local development token remains a development convenience; production must disable bootstrap authentication.
- New multi-region vault-key configuration does not migrate existing cloud ciphertext automatically. Existing deployments need an explicitly tested forward re-encryption plan before changing key references.
- Organizations and memberships are global identity lookup/synchronization records. Typed administrator operations and signed WorkOS ingestion intentionally write them. Do not represent their application grants as read-only or claim they have private-table forced RLS. A separate identity-registry isolation audit remains mandatory.
- Source and migration rollback are different. Restore a compatible application revision; do not delete schema history or accepted work to make rollback appear successful.

## Managed database TLS and failover

Both SQL instances select the shared `GOOGLE_MANAGED_CAS_CA` hierarchy and reject unencrypted connections. Before staging, obtain each instance’s actual DNS name, configure private DNS resolution in its VPC, and store a `DATABASE_URL` using that name, `sslmode=verify-full` and `sslrootcert=/var/run/rori/database-ca/ca.pem`. API, worker, migration and recovery use explicit CA mounts; never replace verification with `require` to bypass a connection failure. See [Google’s server-identity setup](https://docs.cloud.google.com/sql/docs/postgres/configure-ssl-instance). Certificate names, trust chains and connectivity still require a real staging test.

Inactive regions no longer receive the load-balancer `allUsers` invocation grant. This configuration is not proof that old instances have drained: quiesce background writers, fence the former database, and verify that no stale worker can write before promoting or failing back. Secret versions and the actual writable database must agree with the operator’s attestation. Terraform state contains generated authentication material and requires encrypted, restricted remote storage before cloud use.

The recovery verify phase additionally requires `DRILL_DATABASE_CA_SECRET` and numeric `DRILL_DATABASE_CA_VERSION`; clone does not. Approval for spend and credential rotation remains separate.

## Remaining source and release work

- Confirm the passing console coverage gate in an exact-revision report. Do not weaken thresholds or exclude production source to claim a pass.
- Build and scan the pinned production and integration images, verify their actual contents and rehearse the protected image workflow. Source-contract tests are not container certification.
- Implement and rehearse the exact migration/canary/rollback path. Mock infrastructure plans do not test those effects.
- Review the global identity-registry authorization boundary beyond local membership protections, including signed IdP events and suspended memberships.
- Review and freeze the existing large working tree, verify Terraform-state access and publish immutable evidence from that exact revision.
- Prove old-region process/database fencing, DNS/certificate connectivity and that an approved read-all recovery role is available on Cloud SQL. Actual key access, workflow reconciliation and measured RPO/RTO remain deployment gates.

## Configure the approved image destination

A release administrator sets `RELEASE_IMAGE_REPOSITORY` in the protected GitHub **release** environment, for example `europe-west1-docker.pkg.dev/your-project/rori`. The workflow-dispatch image field must match it exactly. Other hosts, projects, nested namespaces, tags and digest suffixes are rejected. A missing destination blocks publication before Google credentials are acquired. The current workflow authenticates only to `europe-west1-docker.pkg.dev`; adding another registry needs a separately reviewed configuration change.

For local credential-free integration, Compose builds `paro:0.2-integration` with Docker target `integration-test`. The default backend target remains `production`. Do not use the test image as an API or worker release artifact.

## Next release gates

1. Confirm console coverage in an exact-revision report and close any remaining code-review findings.
2. Review and freeze source, migrations, routing and image/configuration versions.
3. Prepare a concrete staging plan and cost; obtain the required cloud, WorkOS and Temporal access and spend approval.
4. Run hosted identity, tenancy, recovery, canary/rollback, load/soak and independent security checks.
5. Admit invited beta users only after the exact release evidence passes.

For the full program see [production campaign](/docs/portfolio-production-readiness), [first deployed release](/docs/first-deployed-release), [session workers](/docs/subscription-workers) and [testing](/docs/testing).

### Official configuration references

- [Cloud Run CPU and billing settings](https://docs.cloud.google.com/run/docs/configuring/billing-settings): background CPU requires instance-based allocation; minimum instances keep capacity available.
- [WorkOS session verification](https://workos.com/docs/authkit/sessions): use the application's signing JWKS and validate actual session claims; the hosted contract still needs staging tests.

## Dependency security evidence

The initial 24 October production dependency audit reported one critical and two high-severity package findings. Patched versions are Next.js 16.4.3, sharp 0.35.5 and source-map-js 1.2.2. The development tree also needed Vitest/coverage 5.0.3, Vite 8.3.3 and Zod 4.6.6. A clean `npm ci` and fresh complete/production audits report zero known advisories. Earlier failed npm resolver attempts are preserved; the final lockfile was resolved with npm 11 and successfully installed with the existing npm client.

The original advisories include [Next.js cache RCE](https://github.com/vercel/next.js/security/advisories/GHSA-673q-mjm6-r5xr), [sharp's librsvg dependency](https://github.com/lovell/sharp/security/advisories/GHSA-wq5f-xc86-pv6w) and [source-map-js denial of service](https://github.com/advisories/GHSA-68fv-2mgg-jv7q). The report keeps the before/after advisory JSON. Old standalone bundles need rebuilding; changing the root lockfile alone never certifies an existing deployed app.

### Local candidate builds

Set `RORI_BUILD_DIR=.next-build-<version>` when building the console to keep its candidate output separate from the running bundle. The default remains `.next`. Citizen Scientist similarly accepts `SCIENCE_BUILD_DIR`; Mobile App Studio and IncomeManager use `STUDIO_BUILD_DIR` and `INCOME_BUILD_DIR`. Start only the verified standalone directory, copy its matching static assets, bind the intended project, retain the previous bundle for rollback, then verify sign-in and saved records. No migration is implied by rebuilding a website.

## R1 local completion — 25 October

The owner requested all remaining R1 corrections after the first bounded pass. B13 and B14 now have local regression coverage and visible limitations. Future-dated device/guest heartbeats no longer count as fresh in the mapper, Computer Agents or usage widget; the dashboard computer count uses recent heartbeats. Registered and bearer-authenticated identities are marked **Not attested**. The dashboard avoids claiming policy compliance from an absence of failures.

Decision confidence is no longer calculated from evidence counts, and command approvals no longer claim 100% confidence. Missing assessments display **Not assessed**. Shared registry notices explain heuristic trust/risk, evidence provenance, unsigned decision records, rule-based security, append-only audit boundaries, replay and budget limits. Explicit demo snapshots cannot inherit an operational label. The older table and notes above are historical evidence, not the latest R1 state.

Radar’s overview now shows the seed-data notice, the saved catalog ticker has no live pulse, and the summary counts revisions instead of asserting world stability or an invented previous baseline. Editorial confidence, source-independence limits and domain-template consequences are explained. Publisher feeds and science records remain separate. The new user guide is [Understand signals, scores and limits](understanding-signals.md).

Additional follow-up: the snapshot is capped at 100 records per collection. This is now documented; complete paged history and large-portfolio stress testing remain future work. No new production certification is claimed. Local evidence: `artifacts/r1-completion-20261025/report.html`. P0 remains open.

## History and certification continuation —26 October

Record History adds organization-scoped keyset pagination beyond100 entries across15 saved-record collections. Dashboards remain recent windows and link to complete history. Migration42 adds15 online indexes. A populated local restore-copy upgrade preserved105 table inventories and decrypted4 credentials with the existing local key without logging values. Local restore now refuses known native writers, validates archive decompression before database access, restores transactionally and restarts only previously running Docker services. Candidate build outputs and nested dependencies are excluded from source/image contexts.

These local results do not close P0 certification. See [Record History](record-history.md) and [Production certification](production-certification.md) for exact semantics, prerequisites and the still-blocking deployed/external tests. Dated evidence: `artifacts/history-certification-20261026/report.html`.
