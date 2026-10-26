# Mobile App Studio

Mobile App Studio is a separate, private website for your existing mobile apps and new ideas. Open its card in **Rori → Projects** or visit **http://127.0.0.1:3700** on this computer.

## What works now

- Save an app or idea, its audience, problem, solution, target platforms, constraints, planning budget, source links and optional repository/website.
- Select a registered, read-only Alien worker to assess a bounded snapshot of up to eight undecided ideas. The worker needs a pinned model, active project credential and exactly one project grant.
- Review real, saved scores, rationale, uncertainty and a proposed first implementation. These are model judgments, not validated market demand. Supplied source links are stored; this worker does not fetch them.
- Approve or reject the exact saved proposal as an authenticated operator or administrator.
- After approval, queue a real prototype task for a separately configured, edit-enabled project worker. Its report remains a reviewable handoff.
- Reopen the page after a restart: PostgreSQL retains ideas, decisions, assessments, task links and reports. Closing the page does not cancel work.

## First use

1. Sign in with your Rori token. It stays in an HTTP-only cookie, never local storage. Local bootstrap passwords are for local development only.
2. Choose **Add app or idea**. Describe a concrete problem and audience. Existing apps can have repository and application links; adding a link does not connect or grant access to that system.
3. Select iOS, Android, or Web/PWA. The initial default is iOS + Android. A planning budget of zero means not set and never grants permission to spend.
4. In Rori → Alien Agents, register a project-scoped worker using an official signed-in CLI. Keep assessment workers read-only. Configure a finite task/time budget and resume it explicitly.
5. Select it under **Agent recommendation → Assessment worker**, then click **Analyze & rank ideas**.
6. Open **Agent work** for the actual queued/running task and saved report. Offline, paused or quota-blocked workers may leave work queued; do not mistake a submission for completed work.
7. Review the recommendation. The priority score combines demand 25%, feasibility 25%, differentiation 20%, user value 20% and inverse risk 10%. Confidence is the model's estimate; no score guarantees success.
8. Choose **Approve idea** or **Reject proposal**. Approval binds to the assessment hash, not future revisions. Agent tokens cannot perform these decisions.
9. To implement, connect a worker with requested and administrator-allowed workspace-write access to the same project. Select it and queue the prototype. Do not grant access to credentials or unrelated workspaces.
10. Review the actual handoff, changed files and tests in Rori before accepting it. A claimed implementation is not a verified build or released app.

If multiple ideas are large, the assessment includes fewer than eight to stay within the task context limit. Its saved snapshot identifies exactly what was assessed. A new assessment is required for newer ideas; existing approval decisions remain attached to their original snapshot.

## What is not connected

**Native builds, store publishing, live market discovery and production app monitoring are not connected in this release.** The Release readiness tab displays these prerequisites explicitly. There is no automatic external deployment or purchase.

A future release pipeline must provide:

- A selected repository and explicit workspace authority.
- App identifiers, signing credentials held securely, and appropriate Apple/Google developer accounts.
- Actual signed build artifacts, automated tests and device verification.
- Privacy disclosures, store listing and account ownership checks.
- An exact release proposal, explicit authorization, immutable build reference and deployment receipt.
- Version, release-channel, crash-report and runtime monitoring integrations.

[Expo EAS Build](https://docs.expo.dev/build/introduction/) can produce native binaries. [EAS submission](https://docs.expo.dev/deploy/submit-to-app-stores/) uploads builds to stores; upload and store release are separate steps. The studio does not currently call either service.

## Concurrency and recovery

Each scan is a durable Alien task with a frozen idea snapshot and hash. Scans are bound to the selected worker and retain its original chunk/time bounds. Only one assessment can be active per project. Duplicate operation keys reuse the existing work; changed payloads conflict.

Multiple idle project workers can share a signed-in account. An account lock and workspace lock are acquired before a chunk starts; only one local chunk uses an account at a time. Database leases and original task budgets still apply. This does not increase a provider's subscription allowance. A configured, compatible fallback may transfer a task while retaining its original budget and context.

Completed reports are imported by organization-scoped maintenance. Invalid JSON, invented source references, wrong snapshot hashes and claimed live research are rejected. The raw report remains inspectable. Recommendations do not become accepted Alien handoffs or approved ideas automatically.

## API and storage

All routes derive organization scope from the authenticated principal:

| Route | Purpose |
| --- | --- |
| `GET /v1/projects/{id}/mobile-studio` | Saved ideas, scans, project workers and release-connection status |
| `POST .../mobile-studio/ideas` | Validated, idempotent idea intake |
| `POST .../mobile-studio/scans` | Queue a bound read-only assessment |
| `POST .../mobile-studio/ideas/{idea}/decision` | Approve/reject an exact proposed result hash |
| `POST .../mobile-studio/ideas/{idea}/implement` | Queue a single approved, workspace-scoped implementation |

Migration 41 adds forced-RLS tables `mobile_ideas` and `mobile_scans`, organization-composite relationships and scoped operation keys. State changes and audit events commit together. Accepted proposals are immutable through this API. Historical Alien task/report/checkpoint records remain authoritative.

## Run locally

1. Start PostgreSQL, Redis, Temporal, the Rori API and worker.
2. Run migrations explicitly with the administrative initialization command; requests never modify schemas.
3. Set `STUDIO_PROJECT_ID`, `JARVIS_API_URL` and `JARVIS_CONTROL_URL` in `web/mobile-studio/.env.local`. No provider secret belongs in this app.
4. From the repository root run `npm run dev --prefix web/mobile-studio`.
5. Visit port 3700 and sign in. `/health` confirms the web process is serving; it does not prove native builds or the backend are healthy.

`npm run typecheck --prefix web/mobile-studio` and `npm test --prefix web/mobile-studio` verify the app's contracts. See the saved feature report for the real integration and browser verification performed on this delivery.

### Production build on the local machine

The first delivery also verifies and runs the Next.js standalone production build on port 3700. This is a local website deployment, not an App Store release.

Build with `STUDIO_BUILD=1 npm run build --prefix web/mobile-studio`. Copy `.next-build/static` into `.next-build/standalone/mobile-studio/.next-build/static`, then run the generated `server.js` with `STUDIO_PROJECT_ID`, `JARVIS_API_URL`, `JARVIS_CONTROL_URL`, `PORT=3700` and `HOSTNAME=127.0.0.1` set. The generated server is under `web/mobile-studio/.next-build/standalone/mobile-studio/`.

Stop the existing web process before replacing a running release. Preserve PostgreSQL volumes; restarting this web process must not erase ideas or assessments. For remote hosting, configure HTTPS, private access and secure cookies as part of the deployment review.

## Source-backed demand research

Open **Demand research** in the studio header, or visit `/research`. This is separate from the quick idea assessment: demand, feasibility and confidence are different measures.

The current November 2026 study groups thirteen opportunities into five categories. It preserves the original three starter ideas and compares them with new candidates. Source notes, geographic scope, timing assumptions, competitors, validation experiments and stop criteria are visible in the website.

A second pass challenges the initial shortlist. It uses the same provider/model, so it is explicitly not independent verification. A verdict of `needs_revision` means the original shortlist is not approved for building. Follow the recommended validation action before choosing a prototype; no study automatically authorizes interviews, purchases, implementation or release.

Research records come from project-owned references to saved Alien tasks and their immutable reports. The website verifies the project association, source packet, report structure, original-idea mapping, score ranges, source IDs and research dates before displaying results. A malformed or mismatched record is shown as needing inspection rather than silently accepted. Opening or refreshing the page never triggers model execution.

Current evidence gaps include unavailable app-store charts, no keyword-volume time series, no customer interviews and no willingness-to-pay measurements. US holiday forecasts do not establish Polish demand. Numerical scores remain model judgments, including after a second review.
