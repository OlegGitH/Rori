# Portfolio completion and production readiness

**21 October 2026 · Current campaign · Status: local applications verified; production release blocked.**

This page holds the per-project task records for all **nine active Rori projects**; the [completion plan](/docs/completion-plan) orders them with the platform release and v1.0 work. Three archived acceptance fixtures are excluded. It supersedes old project inventories in the first-release and hosting design snapshots. A reachable website is not proof that its integrations, implementation tasks or production controls are complete.

## 22 October storage and recovery update

The owner freed disk space; verification measured **9.6 GiB free before checks**. Cold compilation and verification used some headroom; this is enough for the bounded local checks, not certification of production capacity.

Docker had remained stuck after its earlier disk-full failure. It was restarted without deleting application volumes. Redis had a corrupt append-only tail: the original data was privately backed up, repair was validated on a separate copy, and only **268 invalid trailing bytes** were removed from the affected log file. PostgreSQL, Redis and Temporal returned healthy. All nine project IDs, the saved prompt, prior handoff and paused verification queue were retained.

A separate finding showed that the two formerly provider-blocked runs had already failed on DNS errors on 21 October. Their saved history is retained. A regression test reproduced network errors being classified terminal; the fix preserves explicit authentication/billing failures and uses the existing bounded transport retry path. It does not reopen failed runs, reset attempt budgets or prove provider credit is available.

The patch is running locally in **API/worker 0.2.19**, with a rollback binary retained and schema 41 unchanged. After the fix, **806 Go race cases** passed, `go vet` passed, v1/v2 workflow replay tests passed, and **134 database-backed cases** passed across startup, state, durable activities and API tests. The initial full race run skipped 130 cases: 129 database-dependent cases were exercised separately against isolated PostgreSQL databases; one opt-in live Science feed test remains unrun. Counts include subtests. All nine apps passed authenticated local checks.

The scoped recovery contribution is **ALT-000054**, linked to **WRK-000143**, and remains subject to human review. No cloud deployment, provider purchase, live paid inference, budget change or acceptance of older handoffs occurred. Full cloud restore/RPO/RTO, multi-worker crash certification, load/soak and independent security gates remain open. The incident report is `artifacts/storage-recovery-20261022/report.html`.

## Open the control points

- [Project Overview](/project-overview): project websites, recorded versions and status.
- [Work inbox](/work): completion, verification and deployment work, grouped by project. Search the task references below.
- [Execution Queues](/execution-queues): the saved **Portfolio release verification** queue is paused.
- [Alien Agents](/alien-agents): actual worker heartbeats, assignments, checkpoints and reports.
- [Missions](/missions): native model results, provider waits and saved evidence.

## The task sequence for every project

**Complete the product → verify its exact artifact → prepare its isolated deployment → approve and deploy → verify and monitor.**

The campaign saves **33 real work records**: three per project and six platform release gates. Verification and deployment records are subtasks of their own project completion task. Their dependency IDs are preserved in their briefs. These are planning and acceptance dependencies, not a new automatic dependency scheduler.

| Project | Completion | Verification | Deployment preparation |
| --- | --- | --- | --- |
| [Rori v1.0](/projects/f77d9e17d8d21070920fb6a2d78a4724) | [WRK-000116](/work?selected=b26477f0a69ac86c7681f620e286660e) | [WRK-000117](/work?selected=8c5aba0cbbf5243c4afe4ba6cfe0ac4c) | [WRK-000118](/work?selected=1d9672af98a371976475af24bcb8f08c) |
| [World Future Radar](/projects/8b9d24302af7066ccbce1c9931ccbacb) | [WRK-000119](/work?selected=0e1eba518cb23c8ab5ac311e3be47fa9) | [WRK-000120](/work?selected=99400c502b07918513f3f50d351b3b64) | [WRK-000121](/work?selected=a43f284df1e5c1be6eff0a3c0e9b4937) |
| [Fly-Brain NeuroAI](/projects/ffbde33e9019959880cb364540a92eeb) | [WRK-000122](/work?selected=646f464f46ef853cdab4941fc7ad2f84) | [WRK-000123](/work?selected=ec9fc7ae1420b8a50f99f115cd647730) | [WRK-000124](/work?selected=cbeb82209923d4755a84144443f5a84e) |
| [Telegram Intelligence Inbox](/projects/da4ec734a43134907365d0b59dd0c65a) | [WRK-000125](/work?selected=4728bbba076df24d717ed1546ef0a145) | [WRK-000126](/work?selected=7bea4f3db4b3492d7d3eb9f04ac9bb26) | [WRK-000127](/work?selected=ddb5024a2a9c33129fd0b21a02b1313b) |
| [Investment Idea Lab](/projects/cfe863650a9029afec2ad4af604a8451) | [WRK-000128](/work?selected=e48680ba2a8c23979e493eec5f023d70) | [WRK-000129](/work?selected=9e9d2a002609c5dc95ae17cadf13a0a9) | [WRK-000130](/work?selected=3733c4f9eb0896a88f97d8332c0b599a) |
| [IncomeManager](/projects/b5f02ffa3199c55507cee085898adf6f) | [WRK-000131](/work?selected=db0145fd4888eb711c6d6d7c166458a8) | [WRK-000132](/work?selected=9da76eed743db7ffc7b16755ca9f83a1) | [WRK-000133](/work?selected=6a7cda91e9124331a34700e79d71ed01) |
| [Citizen Scientist Lab](/projects/91fe43f630f6d0b66b62f1304535b8d1) | [WRK-000134](/work?selected=91dd554784d144ff652a76486dbf1ab8) | [WRK-000135](/work?selected=5c7aed72e3e25b1863c02bb6f1e8f027) | [WRK-000136](/work?selected=919ba9a5738d9992140ea29255a0965c) |
| [Mobile App Studio](/projects/96fc39368b936db39dd60b9aa755ea2d) | [WRK-000137](/work?selected=58713282f58a01129920662949968df1) | [WRK-000138](/work?selected=965c2554317037cbefbd4228bc9d6532) | [WRK-000139](/work?selected=f03202f72e61292bc684ab39473767b2) |
| [Agent Plugin Studio](/projects/3c3a80478ecfe9919f081dde662b4c33) | [WRK-000140](/work?selected=864059ea7c4819b1ee74bf0038821d6a) | [WRK-000141](/work?selected=99a63181013182097c578279784d533f) | [WRK-000142](/work?selected=f7b10f112f919ca1e11c957bdf8fd662) |

The verification queue contains only the nine verification subtasks. It uses concurrency **1** and pause-on-failure. It is intentionally held until implementation artifacts and a usable provider path exist. Native model execution can review or plan with its configured tools; it does not become a connected coding worker or deployed application.

## Actual implementation contribution

An explicitly bounded Codex session worker claimed **ALT-000053**, continuing **WRK-000114 — Project Health Sentinel** in Agent Plugin Studio. It delivered a private SDK-neutral Health Sentinel 0.1.0 library, with 12 deterministic tests independently rerun. Studio package/runtime 0.1.1 was built, restarted locally and checked against its saved data. The contribution is **awaiting review**; the worker is now stopped and its temporary token revoked. There is no live transport adapter, host integration or plugin deployment. Its workspace is `web/plugin-studio`, its mode is workspace edits, its admission window is one hour, its maximum task count is one, and it has at most two eight-minute chunks. It uses the existing signed-in official client. No API fallback, live network probes, publishing, purchases or cloud deployment are authorized.

Inspect its persisted task report and stopped worker state in Alien Agents. A completed report remains awaiting independent user review. Other completion tasks are staged and require their own scoped implementation assignment. Old worker deadlines, task budgets and pending handoffs have not been reset or accepted.

## Remaining product work

| Application | Completion boundary |
| --- | --- |
| Rori | Durable execution/context, truthful work state, production identity and tenant isolation, verified release artifacts and recovery/security/capacity evidence. |
| World Future Radar | Actual source freshness, Science and AI coverage, source references, evidence-backed impacts and clearly separated refresh/analysis results. A fetched headline is not an independently verified conclusion. |
| Fly-Brain NeuroAI | A useful private persisted workspace against its original brief, editing/import/export and multi-browser continuation. Public demo content must not silently become private user content. |
| Telegram Intelligence Inbox | Real bot/webhook delivery, version-bound classification, summaries, tags, model/usage evidence, folders, routing and queued processing. Manual imports do not verify Telegram transport. |
| Investment Idea Lab | Validated strategy rules, evidence-aware news impact, supported read-only market/account connections and safe paper-test workflows. Trading remains a separately approved capability. |
| IncomeManager | Validated opportunities, honest scenarios, reviewed implementation and real publication/payment integrations only under explicit authority. Estimated revenue is not a promise. |
| Citizen Scientist Lab | Source-backed studies, reproducible methods, provenance, real input handling and review. Synthetic examples are not completed experiments. |
| Mobile App Studio | Corrected demand research, approved ideas, implementation, preview, native build/signing and store-release contracts. Existing starter ideas are not automatically approved. |
| Agent Plugin Studio | The chosen plugin, host/interface compatibility, packaging and actual installation/release evidence. Starter cards are hypotheses; a saved prompt is not implemented code. |

## Platform production gates

| Work | Gate | Required evidence |
| --- | --- | --- |
| [WRK-000143](/work?selected=f3e712e9c0b7a863c4c4833aeaa17480) | Restore bounded provider execution | Inspect the exact acceptance criteria in Work inbox; no gate passes from a plan alone. |
| [WRK-000144](/work?selected=69d331d687a22f1c4bcea4b4cf60084e) | Certify production identity and tenant isolation | Inspect the exact acceptance criteria in Work inbox; no gate passes from a plan alone. |
| [WRK-000145](/work?selected=17b4f936e4440c99bec1d9f9f7ff3f0a) | Create reproducible immutable release candidate | Inspect the exact acceptance criteria in Work inbox; no gate passes from a plan alone. |
| [WRK-000146](/work?selected=7ed47fe81e0e735e54322c027d5672da) | Prove backup restoration and durable recovery | Inspect the exact acceptance criteria in Work inbox; no gate passes from a plan alone. |
| [WRK-000147](/work?selected=3f3ef73c66e3de3f1452f8a98a32a429) | Certify private release security and capacity | Inspect the exact acceptance criteria in Work inbox; no gate passes from a plan alone. |
| [WRK-000148](/work?selected=fdb4504cc658f27ca592dbfee42fbb09) | Prepare hosting and spend approval package | Inspect the exact acceptance criteria in Work inbox; no gate passes from a plan alone. |

Release requires all of the following:

1. **Functional:** required user journeys complete against real saved records; fixture/demo material is identified.
2. **Identity:** private HTTPS, correct organization/project access, strong production identity, expiry/revocation and tested roles. The local temporary `1234` bootstrap credential is not a production credential; production must reject development bootstrap authentication.
3. **Persistence:** durable application records, migrations, credentials, jobs, context, results and audit events; tested restore into an isolated environment.
4. **Execution:** version-compatible Temporal replay/crash recovery, idempotency, budgets, provider waits, cancellation and lease fencing.
5. **Application isolation:** separate service/hostname, secrets, access policy, cookie scope, health contract, release and rollback for each app. Several local Node apps use in-memory browser sessions; horizontal deployment needs a shared session design or an explicitly constrained single instance.
6. **Release:** a curated reviewed source revision, required quality/coverage gates, immutable image/artifact hashes, schema compatibility, SBOM/provenance and rollback. Do not package an unidentified dirty working tree as a certified release.
7. **Operations:** logs, metrics, alerts, backup/restore, bounded storage, measured capacity, a tested recovery procedure and explicit operator ownership. RPO ≤15 minutes / RTO ≤60 minutes remains a gate until measured.
8. **Security:** authorization/RLS audit, dependency/secret/image scanning, negative-path tests and no unresolved critical/high findings. Full managed-beta certification also needs isolated load/24-hour soak and independent penetration testing.
9. **Authority:** concrete hosting plan, credentials, DNS authority and expected spend approved before provisioning or public exposure. No purchases, live trading, social publication, marketplace upload or external write follows automatically from this campaign.

## Current blockers and the next safe action

- **Native API capacity:** the last actual tests still showed APINex HTTP402 billing and OpenAI exhausted credit. On22 October the owner selected signed-in Codex/Claude Alien sessions for continuation. ALT-000055 generated the saved WRK-000115 proposals; ALT-000056 independently reviewed them; ALT-000058 applies review corrections. This verifies the separate session lane, not API credit restoration. Native failed run histories, models, ledgers and the paused verification queue remain unchanged. See `artifacts/alien-session-continuation-20261022/report.html` and [session workers](/docs/subscription-workers).
- **Storage:** the initial21 October audit measured about **2.1 GiB free**; after user cleanup and bounded22 October checks the host had about **5.9 GiB free**. Do not build large release images or perform database restores here. Prepare isolated CI/build and restore capacity. Do not delete user files or data volumes to make a gate appear green.
- **Source control:** the checkout contained **528 changed/untracked paths** at audit. Curate review boundaries without auto-committing unrelated work.
- **Review:** **52 earlier Alien handoffs** were awaiting review before the new implementation assignment. A report is evidence to inspect, not approval.
- **Hosting:** cloud credentials, domain/host choice, release exposure and spend approval remain external dependencies. The next deployment milestone is a private hosted pilot; it does not silently certify the full managed multi-tenant beta.

## Running, stopping and resuming

Use the explicit per-task execution lane. Do not start all saved work merely because it is visible in the inbox. A worker registration is not an active process, a successful plan is not a patch and a patch is not a deployment.

Use **Pause** or **Stop** on the session worker for local coding; use native run cancellation for Temporal work. Pausing a verification queue does not cancel a separate worker. Preserve saved task IDs, context, attempts and budgets when continuing. Another worker needs its own explicit project/workspace grant.

See [execution queues](/docs/execution-queues), [session workers](/docs/subscription-workers), [hosting rollout](/docs/hosting-rollout-plan), [working rules](/docs/jarvis-working-rules) and [testing](/docs/testing). The persisted audit input is [WRK-000149](/work?selected=783c4661ffcaec1c92c3021b3852cafb). The local report is `artifacts/production-readiness-20261021/report.html`; command logs and machine-readable campaign records sit alongside it. Check the report timestamp and exact test scope before relying on it.

## Current P0 hardening

The owner requested all release P0s. [P0 release hardening](/docs/p0-release-hardening) tracks B01–B12, the actual patches/tests, the broadened coverage failure and the certification still required. Work WRK-000152 and Alien assignments ALT-000059/60/61 are saved in Rori. The production decision remains blocked until the release evidence passes.
