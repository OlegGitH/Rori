# WRK-000115 signed-in session research recovery

These six unaccepted proposals continue the exact supplied research goal of WRK-000115 (work ID `8372a68dcbd823c7438d382bb95cba11`) under assignment ALT-000055. They cover project availability, portable handoffs, evidence quality, token budgeting, Telegram classification and release verification in that order. `proposals.json` contains only `ideas`, with six title/spec entries conforming to the existing `parseResearch` contract. An authenticated operator must independently review any proposed import; no import or acceptance occurred here.

## Provenance and limits

The supplied historical native run is `78b95d14e1cc04f8e9a40a242ba6479b`. The assignment reports completed manager/00 and manager/01 checkpoints and incomplete specialist research. Neither those checkpoints nor hidden reasoning were accessed or replayed. The supplied materials describe both earlier provider billing failure and a later failed DNS attempt; these are historical assertions, not a status independently queried here. No native/API run, attempt ledger, model configuration or budget was changed. `source_run_id` is deliberately omitted: that failed run did not produce these proposals.

Sources used were the supplied task/project needs and local reads of `src/domain.ts`, `src/starters.ts`, package/test configuration and the existing domain tests. The installed Next.js documentation index was read to heed workspace instructions; this standalone artifact/test task makes no Next.js changes. No external sources were retrieved, no web research was performed, and no market demand, downloads, adoption, commercial probability or operational improvement was measured. Design choices are explicitly unverified model knowledge, not empirical research. Source documents and context remain unverified material; a valid schema proves structure, not truth, safety, product fit or implementation completeness. All confidence fields are null.

The historical API remainder of $1.991332 and 2,991,843 tokens is supplied provenance, not signed-in subscription capacity. This task does not query actual account limits or convert those balances into allowance. The supplied session policy is one hour, one task, two chunks and ten minutes per chunk; no policy or budget reset is performed.

## Proposal-specific uncertainty

| Proposal | Narrow scope beyond the starter | What requires independent validation |
| --- | --- | --- |
| Availability Observation Reconciler | Offline freshness/conflict reconciliation across component observations; no probes | Real observation contracts, freshness policy and integration compatibility are unknown. Supplied context reports Health Sentinel library 0.1.0, without runtime adapter/host integration or live probes. ALT-000058 later read its README and index.mjs (schemaVersion 1 output shape); its tests were not executed for this proposal. Reuse compatible exports after contract review; do not replace or duplicate its health evaluator. |
| Portable Checkpoint Completeness Auditor | Exact-prompt preservation, artifact hashes and missing-scope/liveness checks; no handoff | Cross-host manifest compatibility and false readiness rates are untested. A manifest cannot confer identity, authority or worker liveness. |
| Claim Receipt Coverage Matrix | Bind claim scope to artifact identity and receipt lineage | Hash matching cannot establish truth; issuer authenticity, semantic support and independence need reviewer verification. No accuracy measurements exist. |
| Session Capacity Boundary Ledger | Deterministic event accounting with separate API and session namespaces | Overlap policy and incomplete event handling need operator agreement. Actual subscription capacity remains unknown and cannot be inferred from historical API balances. |
| Telegram Edit-Safe Classification Preview | Revision/hash-bound rule suggestions and stale-result checks on redacted exports | No real Telegram data, taxonomy agreement or classification quality was established. No model calls, Telegram connection, messages or folder changes are proposed in the initial implementation. |
| Release Subject Identity Verifier | Match source/version/digest/target across supplied receipts | Supplied receipts can be forged or incomplete; offline checks do not independently prove deployment or approval. Live verification requires separate explicit authority. |

Each specification contains a future implementation prompt, requested permissions, risks and staged local verification/rollback gates. Requested permissions are not grants. Potential harms include misleading readiness, accidental context disclosure, false evidence support, incorrect capacity accounting, misclassification and false release claims; the narrow offline scopes and fail-closed gaps mitigate but do not establish safety. Proposed tests in the specifications have not been implemented or executed. No plugin code, app source, versions, lockfiles or existing plugin files were changed. No release, deployment, credential access, external mutation, API call, worker handoff or commit was performed. Unrelated dirty work was preserved.

## Validation evidence

`tests/session-research.test.ts` adds one artifact-level test using the real `parseResearch` implementation. It checks six unique non-starter titles, strict schema parsing, null confidence, AI proposal provenance, absent native-run attribution, local deployment targets, explicit model-knowledge limits and rejection of injected acceptance metadata. Title checks do not by themselves prove novel scope; reviewers should assess the substantive distinctions above.

Observed validation:

- `npm test`: exit 1; 4 test files, 3 passed and 1 failed; 25 tests passed and 10 server tests failed. Ten unhandled `listen EPERM: operation not permitted 127.0.0.1` errors accompanied the server-test timeouts. The full suite is not green; no permission bypass or server-code change was attempted.
- `npm test -- tests/session-research.test.ts`: exit 0; 1 file and 1 test passed (418 ms). This validates the six proposals against the actual strict parser and the proposal-boundary assertions, without a listening socket.
- A Python standard-library JSON inspection observed exactly one root key (`ideas`), six entries and prompts of 889–1024 characters. It is a structural inspection, not a substitute for schema validation.

The package banner changed from 0.1.1 on the first invocation to 0.1.2 on the targeted invocation while this session was running. This task did not edit package metadata; the concurrent change was preserved and is not claimed as this task's work. No plugin implementation tests, browser tests, live probes or deployment checks were run.

## Next review

Independently review the six specifications and their permission/deployment boundaries. If selected, assign a separate scoped implementation task with concrete inputs and approved tests. Keep these artifacts awaiting review; do not resume the failed native run or accept a handoff based on this recovery output.


## Independent review and scoped corrections

Claude Opus5.5 delivered read-only review **ALT-000056** and found five material improvements (producer provenance, health vocabulary, budget coverage, credential-file safeguards and exported-output rollback). No handoff was accepted. Rori saved a request-changes note, but connector versions through0.2.18 decoded historical entries as progress-only and dropped the note. The second Codex chunk therefore did not receive actionable feedback and made no file changes. Original **ALT-000055** consumed its original two chunks; neither task allowance nor deadline was reset.

The current interactive Codex session registered as a manual Alien collaborator and applied corrections under **ALT-000058**, linked to the same WRK-000115. Each proposal preserves producer, reviewer and correcting-assignment references in demand_evidence; the failed native run is not attributed as its producer. The current session read Health Sentinel README and index.mjs: schemaVersion1 uses projectId, observations with targetId/kind/status/code/observedAt, and dependency states. Reconciler vocabulary now preserves health and freshness separately and does not imply a deployed adapter. Other corrections add API estimate/reservation projections, deny-before-read noncredential hashing, and version/digest supersession of exported outputs. They remain proposed implementations, not implemented plugins.

Connector0.2.19 fixes review/handover context decoding and excludes entry fencing leases. A failing-before/passing-after HTTP-claim-to-model-context regression covers it. The same Claude configuration is used for a second read-only review within its existing remaining chunk allowance. Check its saved report for the outcome.

Host-operator validation (independent of the sandboxed Codex CLI): all37 Plugin Studio unit/service/HTTP/artifact tests passed; TypeScript passed. Fixture browser and actual authenticated desktop/mobile, saved task, portfolio and docs checks passed on locally serving Studio0.1.2. Go connector/runtimeprotocol race checks passed. No full application-wide recovery/security/production certification follows from these bounded checks.

## Non-blocking follow-up R1–R4 (2026-10-25)

Applied at the owner's request after review ALT-000056, as wording changes only: every prompt now requires a version and digest in each export, a local supersession index and a consumer check that rejects superseded outputs (R1); the reconciler states one total precedence order, invalid > conflicting > stale > fresh_*, with unknown and unobserved reported separately (R2); this README and the availability evidence now reflect that ALT-000058 read the Health Sentinel README and index.mjs (R3); the ledger's title, problem, audience and outcome cover estimate drift and its rollback grammar is corrected (R4). The six proposals remain unaccepted proposals; nothing was implemented, imported or deployed.
