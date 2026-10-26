# Agent Plugin Studio

Agent Plugin Studio is a separate private Rori project for turning agent capability ideas into reviewed prompts, tracked implementation work and deployment plans.

Open the project card in **Rori → Project Overview**, then **Open website**. The local application runs at `http://127.0.0.1:3800`. Sign in with your Rori personal access token.

## What the studio provides

- Persistent plugin ideas, target hosts, problems, audiences and desired outcomes.
- Anticipated value, effort, risks, demand evidence and optional confidence judgments.
- Editable implementation prompts, frozen when a task is created.
- Three explicit execution lanes: task only, Rori planning run and Alien implementation handoff.
- An Agent work ledger with real work/run/handoff references and saved outputs.
- Proposed deployment stages, prerequisites, verification and rollback plans.
- Role-aware controls, project scope, idempotent retries and read-only viewer access.

The six starter cards are **unvalidated hypotheses**. No market demand, user adoption, income or measured confidence is implied. Target-host names describe the intended design; they do not prove compatibility with a host or install a plugin.

## Start with an idea

Choose **New plugin idea**. Describe the problem, audience, outcome and anticipated value. State what evidence exists; an honest “unvalidated hypothesis” is better than an invented demand score.

Choose a type: agent skill, MCP server, workflow plugin or connector. Select an intended host, estimate effort and risk, and list requested permissions. Requested permissions do not grant access.

Use **Deployment plan** to record prerequisites, delivery stages, verification and rollback. The idea is saved as an immutable, organization-scoped Rori input record. A revised concept should be saved as a new idea rather than silently rewriting the evidence behind an existing task.

## Review the implementation prompt

Click **Implement** on a card. Review or edit the prompt, optionally describe the repository and authorized workspace, and choose an execution lane.

| Lane | What happens | What it does not establish |
| --- | --- | --- |
| Task only | Saves a real Rori work brief | No model or worker is started; assign or run it from Rori when ready |
| Rori planning run | Starts the saved task through Rori’s configured model routing, Temporal execution and budgets | A plan is not an applied patch; this does not grant filesystem or deployment access |
| Alien implementation handoff | Queues a task for an active identity assigned to this project | Registration is not a live worker; actual execution requires a connected collaborator with existing workspace authority |

The prompt, source idea reference, selected lane and proposed deployment plan are frozen into the task. Opening the modal or saving an ordinary idea never makes a provider call. Selecting the API planning lane for research or implementation can consume API credit under Rori’s existing limits. Alien assignments use the collaborator’s separately signed-in client and account limits.

Paths and repository URLs are descriptions. They are not execution permissions, cloned repositories, connected tool gateways or new credentials. Use Rori’s Alien Agent configuration for actual workspace access.

## Follow work and recover safely

Open **Agent work** and use the real Rori links. A native completed run is labelled **plan ready**. Alien reports remain **awaiting review** until an authorized user reviews them. Neither state is labelled deployed.

The task is saved before execution is requested. If admission fails or the response is uncertain, **Retry saved task** reuses the saved identity and stable run/handoff operation key. Do not create another implementation to retry the same work. Keep a failed modal’s content unchanged when retrying; close it and start a new operation if you intentionally want a different prompt.

A task-only brief can be assigned from Rori’s Work inbox. The studio does not silently escalate that saved lane into model execution.

If a provider waits on credits, quota or budget, the ledger shows the saved run state and reason. Restarting the web process does not erase project ideas or work. It signs the browser out because opaque web sessions are held in server memory.

## Research and import proposals

**Research opportunities** defaults to **Alien Agent · signed-in local session**. Choose an active identity assigned to this project and enable its local session worker in Rori. This saves a real research task and Alien assignment without submitting a native provider/API run. Registration is not a live connection: inspect the worker heartbeat, current assignment and saved checkpoint. A stopped or exhausted worker will not execute a new assignment.

You can explicitly select **Rori planning run · API credit** instead. Existing clients that omit the lane retain their previous API behavior. The saved lane is frozen: a failed or unavailable Alien worker never silently falls back to API credit.

The research prompt asks for structured ideas with explicit evidence limits, requested permissions and release gates. This is not automatically live market research: freshness and retrieval depend on the tools actually connected to the selected run.

Completed, schema-valid **native API** research can expose **Save proposal as idea**. Alien research artifacts and reports are inspected through the linked Rori assignment; the native importer does not accept a failed run or an unaccepted Alien handoff. Proposal imports from Alien artifacts are not automated in this release. This operation reads the stored completed run, verifies the project relationship and records its provenance. It does not accept a decision or authorize implementation. Invalid or unstructured output remains inspectable as text; it is not silently imported.

## Understand deployment readiness

The **Deployment plans** tab is a collection of proposed gates. It does not display measured deployment success. Before releasing an actual plugin, establish:

1. A supported host/version and a tested plugin interface.
2. Explicit repository, tool, network and workspace permissions.
3. Versioned source, meaningful tests and an immutable build artifact.
4. Secure runtime configuration and any required signing or distribution account.
5. An exact approved deployment action, post-deployment verification and rollback.

No plugin marketplace upload, host installation, cloud purchase or publishing API is connected by this release. The studio itself is a local website; its availability does not prove any generated plugin exists or is installed.

## Storage, security and status

The app uses existing Rori APIs and PostgreSQL records. Every operation derives organization scope from the authenticated identity and fixes the project at server startup. The browser cannot supply a different organization or project filter. Idea records use `agent-plugin-studio/idea/v1`; implementation and research use separate versioned work sources. Existing Rori audit events record creation, submission and handoff actions.

Owner/provider keys are not copied into the app configuration or browser storage. A submitted personal token is held in server memory behind a random, HTTP-only, SameSite=Strict cookie. Remote origins require HTTPS; four-character temporary tokens are accepted only when both app and API origins are loopback. Roles are revalidated before every protected action.

The board refreshes every 30 seconds while visible. Failed refreshes retain clearly labelled saved data. It lists up to 500 project work records and up to 100 native runs; handoffs come from the existing project-filtered API result; missing old run state is shown as unavailable. This is a single-process local beta session store, not a multi-instance SaaS session system.

## Run and verify locally

From the repository root:

```sh
npm run build --prefix web/plugin-studio
python3 scripts/provision-plugin-studio.py
npm start --prefix web/plugin-studio
```

Provisioning saves the six starter hypotheses idempotently and writes only non-secret project/API/control origins to `web/plugin-studio/.env.local`. It does not start a provider run, create an account or mark a website deployed without verification.

```sh
npm run typecheck --prefix web/plugin-studio
npm test --prefix web/plugin-studio
npm run test:e2e --prefix web/plugin-studio
```

The browser suite uses an explicitly simulated backend and never spends provider credit. Actual local authenticated acceptance and restart evidence are recorded separately in the release report. `/health` reports that this web process serves requests, not that Rori, model providers or plugin deployments are ready.

See [Alien Agents](/docs/alien-agents), [execution queues](/docs/execution-queues), [working rules](/docs/jarvis-working-rules) and [usage widget](/docs/usage-widget).

## Session continuation verified on 22 October 2026

The owner selected local Codex and Claude subscription sessions to continue the failed Plugin Studio research **WRK-000115**. The original native run and its saved manager checkpoints, attempt ledger and API budget remain historical records. A new linked Alien assignment carries the exact deliverable and bounded source references. API token allowances and remaining API dollars are not subscription quotas.

The worker policy is one hour, one assigned task, at most two ten-minute chunks. Codex writes proposal artifacts; Claude performs a separate read-only review. Each report waits for human acceptance. See the operator report at `artifacts/alien-session-continuation-20261022/report.html` for actual outcomes and task references; a configured session is not proof of a successful request.
