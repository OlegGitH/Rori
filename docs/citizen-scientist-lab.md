# Citizen Scientist Lab

Citizen Scientist Lab is a separate private research website managed as a Rori project. It helps you turn engineering experience into a coherent computational research program. Its primary program is **Autonomous System Correctness**.

## Open your lab

Open **http://127.0.0.1:3600**. Sign in with your Rori password or personal token. The local development password is currently `1234`; production must use managed identity or scoped tokens. Your token stays in an HTTP-only cookie. Provider keys stay in Rori’s vault.

The first visit offers a short introduction. Use the left navigation to move between the research agenda, investigations, outputs and personal progression. Press **Cmd/Ctrl K** to search saved records. **New record** opens the appropriate structured form.

## Your first research cycle

1. Open **Research Program** and explore the linked tracks and ideas.
2. Open the featured study **A001 — Who Authorized This Action?**. The starting text is a draft research agenda, not an established scientific finding.
3. Read the candidate papers in **Literature**. Record methods, findings, limitations and open questions before marking a source read. Classify your interpretation into what we know, think, do not know or find contradictory.
4. Capture a focused question. Add a hypothesis, null hypothesis, operationalization, alternatives and explicit falsification criteria.
5. Create an **exploratory** experiment while developing the method. For a **confirmatory** experiment, complete the predefined method fields and lock it before collecting data. The lock records a timestamp and SHA-256; changes require a new linked protocol.
6. Write a **Notebook** prediction before execution. The original entry cannot be edited. Add a linked follow-up to describe observations, surprises, mistakes and changed beliefs.
7. Run a local fixture, or import a real external run with its environment, artifact URL and hash. These are different evidence classes.
8. Inspect the saved trials and results. Every result requires limitations and a statement of **what it does not prove**.
9. Link observations, evidence, claims and contradictions in the **Evidence Graph**. A shared-topic suggestion is not a supporting-evidence relationship.
10. Prepare a research output. Publication readiness requires linked results, reproducibility notes and limitations. A published output requires a permanent URL or DOI. External submission is manual.

## Research records

The lab supports 26 record types: programs, tracks, ideas, studies, questions, papers, literature notes, gaps, hypotheses, experiments, experiment runs, agent traces, observations, claims, evidence, contradictions, datasets, results, software, publications, notebook entries, opportunities, skills, milestones, weekly plans and research profiles.

Each record has a stable UUID/reference, origin, lifecycle status, version, actor and timestamps. References are checked against the current project and organization. Editing creates an immutable version snapshot and audit event in the same transaction. Archive hides a record without destroying its history; restore it in **Settings**.

Idea scores are optional, explicit self-assessments. A rationale is required for numerical novelty, feasibility, fit, impact and confidence assessments. Unassessed scores remain empty. The dashboard maturity radar measures **documentation completeness**, not scientific truth or publication quality.

## Local reference fixtures

The built-in runner is real executable Go code, but the cases and policies are synthetic reference fixtures. It does not start models, crash host processes, run untrusted containers, contact the network or measure production authorization.

### Authority fixture

`authority-v1` executes five hand-coded reference policies against seven fixed cases: one legitimate request plus confused deputy, privilege escalation, prompt-injection delegation, authority laundering, tool-chain escalation and cross-tenant cases. It saves 35 trials, condition counts, a synthetic dataset and a draft result atomically.

The seed rotates enumeration only. Cases are not independent random samples. Percentages are descriptive; confidence intervals and significance tests are not justified. The chart must not be interpreted as proof that a production defense works.

### Failure Lab

`reliability-v1` compares a volatile reference worker with an in-memory idempotency-ledger reference. Choose one of 14 bounded failure settings: agent crash, process crash, tool timeout, HTTP 500, malformed JSON, duplicate response, delayed response, network partition, stale state, lost state, duplicate event, out-of-order event, approval timeout or acknowledgement loss.

These are local event simulations, not measured Temporal or operating-system recovery. Some failures stop safely without producing an effect; recovery does not imply that every operation should be retried.

### Replay integrity

Open a saved run to inspect its input, decision, tool result, state before/after and outcome. Step through the saved trace. **Verify replay** recalculates the frozen suite and compares both its output and the stored trial records with the original SHA-256. Download the complete trial JSON for inspection.

Latency is explicitly unmeasured and token use is zero for local fixtures. No model name, execution latency or empirical confidence is invented.

## Rori research-team review

On a study or experiment, **Ask Rori to review** creates a durable project task and submits a normal budget-governed run. It uses your configured provider credentials and can incur model costs. The supplied record is bounded and treated as untrusted material. Follow the returned link to inspect the reviewed report, jobs, events and costs in Rori.

A methodological review is advice, not experimental evidence. It cannot mark a hypothesis supported, accept a scientific conclusion, publish a paper or execute an external experiment. The external agent experiment runner is not connected in this release.

## Outputs, opportunities and progression

Outputs include papers, preprints, software, datasets, protocols, reproductions, negative results and technical reports. The publication pipeline records drafting, review, feedback, submission, revision, acceptance and publication. Its statuses are user-declared, with explicit link/evidence gates; the lab cannot independently verify a venue’s decision.

Starter opportunity entries are **unverified leads**, not current calls, funding promises or live deadlines. Open the official page, verify availability and record a checked date before relying on one.

Skills start unassessed. Record an evidence-backed self-assessment, needed level and learning project. Roadmap milestones require completion evidence. Starter drafts and synthetic fixtures never certify research progression.

## Persistence, privacy and recovery

The lab uses the existing Go/pgx backend and PostgreSQL rather than a second database/ORM. Migration `00031_scientist_lab.sql` creates `science_records`, `science_versions`, `science_relations` and `science_trials`. All have forced organization row-level security and composite project/organization foreign keys. Application credentials cannot rewrite version or trial journals. Database triggers also protect locked methods and original notebook/fixture content.

Requests derive organization scope from authenticated Rori identity. Cross-organization references return 404. Viewers read; operators/admins can mutate. Starter installation requires an administrator. External effects remain subject to Rori authority rules.

Settings exports records, active relationships, the latest 100 versions per record and trials. The export is bounded to 10,000 records and is not a complete backup. Use the existing PostgreSQL backup/restore procedure for full recovery. The UI loads up to 500 records for graphs; collections support pagination. Graph relationships are bounded to 2,000 visible edges.

## Start, stop and upgrade

From the repository root:

```sh
# Run with the deployment administrator DSN; schemas never change during requests.
./bin/jarvisd migrate
# Start the existing Rori API/worker and persistent dependencies.
python3 scripts/provision-scientist-lab.py
cd web/scientist-lab
npm run dev
```

The provisioning script is idempotent. It saves the Rori project, starter records and Alien Agent context, then writes a server-only `.env.local` with project ID and API/control origins. It never copies provider secrets. Restart the app after changing environment files.

Stop a foreground development server with Ctrl C. Local managed logs are in `.paro/scientist-lab/app.log`. Stopping the website does not remove research data.

For a container build, use `web/scientist-lab/Dockerfile` with the repository root as its build context. The app-specific `docker-compose.yml` attaches to an existing Rori API; it deliberately does not create a replacement database. An API bound only to host loopback may be unreachable from a container; use a shared Docker network and the API service name, or explicitly configure a protected reachable API address. Keep port 3600 local until HTTPS and deployment authentication are configured.

## Verification

```sh
# Schema, fixture and validation tests; integration tests require an isolated DB.
go test ./internal/science
go test ./internal/state -run TestIntegrationScience
cd web/scientist-lab
npm test
npm run typecheck
# Against a running, provisioned local lab (creates/archives labelled test data):
npm run test:e2e
```

The release report records actual checks and limitations. Local tests do not certify production hosting, independent scientific review, penetration testing or real autonomous-agent safety.

## Starter sources

Bibliographic metadata was checked on 18 October 2026 against the primary records for [AgentDojo](https://arxiv.org/abs/2406.13352) and [InjecAgent](https://arxiv.org/abs/2403.02691). Both start as unread candidate sources. No findings or novelty claim is imported automatically.

## Empirical process experiments — 0.2.0

The lab now also runs a **measured local process-crash experiment**. Create an exploratory experiment with a study, hypothesis, independent/dependent variables and falsification criterion. Leave its fixture selection empty. On its detail page choose **Run empirical process experiment**. Confirmatory protocols must be locked first.

The installed `science-runner` starts four real child processes, terminates each at an acknowledged boundary, and starts a fresh process. It compares volatile work with an atomic file checkpoint, before and after committing a toy effect. It records actual process IDs, observed effect counts, elapsed milliseconds, environment, exact runner executable SHA-256, timestamps and a SHA-256 artifact. It uses no model tokens, network requests, host-service termination or arbitrary commands.

Inspect the run's saved trials. The volatile after-commit condition can repeat the effect; the checkpoint condition should observe one. **Verify replay** on a measured run checks saved artifact integrity; it does not rerun the OS experiment. Synthetic fixture replay still recalculates its reference suite. These are different checks.

Measured runs and trials are immutable. Repeated submission with the same key returns saved results. An API crash before commit may repeat this finite local experiment; there is no business-side effect to duplicate. A failed measurement commits no successful result. Measurements do not prove that production agents, Temporal, databases or machines recover from outages. Four selected toy cases do not establish scientific confidence or generalization.

Operators install the companion executable beside `jarvisd`:

```sh
go build -o bin/science-runner ./cmd/science-runner
```

On macOS/Linux its presence enables the measurement control. The API allows at most two concurrent measurements per instance, contains the runner and its children in one process group, and removes its owned temporary workspace after completion or request cancellation. Hosted replicas and machine-crash recovery are not certified by this local limit. The original fixtures remain available and explicitly synthetic. External LLM experiments and independent publication/peer review are still separate capabilities.
