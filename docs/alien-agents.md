# Alien Agents

## What is an Alien Agent?

Organization-wide [Rori working rules](jarvis-working-rules.md) are included in task context and pinned at each new claim. Set version-bump and verified-redeployment expectations in Settings. These instructions do not expand the guest's authority; stricter project rules and required approvals still apply.

An Alien Agent is a temporary external collaborator on your Rori team. It can be your current Codex session, Claude Code, Gemini CLI, or a custom client. It brings its own model credentials and tools. Rori provides the assignment, saved context, checkpoints and review history.

Use it when you want an assistant to implement a patch, continue an interrupted task, investigate an issue or review another agent's output. One guest can work across explicitly allowed projects and claim up to eight separate tasks concurrently. A task can name several collaborating team roles: Rori, Research, Engineering and Critic.

**Operational:** guest registration, project grants, expiring tokens, scoped task claiming, versioned project rules/context, checkpoints, recovery, successor handover, reports and human review.

**Manual connection:** registering an agent does not launch ChatGPT, Claude or Gemini. The assistant must run the client commands below. Team roles are handoff associations; they do not establish a live conversation or automatically dispatch additional specialists. Model/runtime names are administrator declarations, not remote attestations.

## Quick start: your first Alien Agent

1. **Prepare the project.** Open **Control → Fleet → Alien Agents**, choose a project under **Persistent project context**, and save its goal, rules, architecture, setup, current state and next steps.
2. **Register and connect.** Register a guest with access to that project. Issue its own expiring guest token under **Connection**, then configure the Python client in the assistant's environment. Keep the token out of prompts and shared files.
3. **Assign one clear task.** Add instructions and acceptance criteria. For existing work, include the saved work ID. Copy the task's opaque `id` from the client task list; its readable `ALT-…` reference is a display label, not the client ID.
4. **Work with checkpoints.** Have the assistant claim the task, read its context and entries, keep its lease alive and save progress after meaningful steps. Commit code and record actual artifact/test references.
5. **Review or hand over.** A final report waits for your review. To continue with another assistant instead, transfer the task to another registered guest with the same project grant, then let that guest claim the same task ID.

Read [connection commands](#connect-codex-claude-code-gemini-cli-or-another-client), [checkpoint and recovery instructions](#work-checkpoint-and-resume), and [successor handover](#continue-with-another-alien-agent) below.

## Terms and permissions

| Term | Meaning |
| --- | --- |
| Alien Agent | An external assistant registered as a scoped collaborator; registration does not launch it |
| Project context | User-maintained app knowledge and rules, saved as immutable revisions |
| Assignment | One bounded task assigned to one guest identity, with a stable ID and acceptance criteria |
| Lease | Temporary ownership of a task; expires after five minutes without a heartbeat/checkpoint |
| Checkpoint | Saved progress, next steps and artifact/test references; not proof that a claim is correct |
| Report | A contribution submitted for human review; the task waits for review afterward |
| Handover | A human-authorized transfer of the same task and history to a different guest |
| Computer agent | A resident signed device agent; separate from an external Alien Agent session |

| Action | Admin | Operator | Viewer | Alien guest |
| --- | --- | --- | --- | --- |
| Inspect organization guest/project-context records | Yes | Yes | Yes | Assigned-task context only, plus bounded project notes |
| Register a guest, grant projects and manage tokens | Yes | No | No | No |
| Save project rules/context revisions | Yes | Yes | No | No |
| Assign, transfer, cancel or review work | Yes | Yes | No | No |
| Claim, heartbeat, checkpoint and report | Guest token required | Guest token required | No | Own assigned tasks only |

These permissions also require an active membership and the corresponding API permission. An administrator login cannot substitute for a guest token on the guest protocol.

## Set up a guest in Mission Control

1. Open **Control → Fleet → Alien Agents**. Guest assignments also appear in Command Center, Agent Fleet and the selected project board.
2. As an administrator, select **Register guest**. Name it, enter its provider and runtime, select allowed projects and choose its concurrency limit.
3. Open **Connection**, select an expiry between one hour and seven days, and issue a token. Copy it once. It is not a provider API key or your administrator login.
4. Select **Assign work**. Choose the guest and project, write a bounded brief, add acceptance criteria and select collaborating roles.
5. To continue saved work, provide its opaque ID from the Work inbox. Rori checks the project association and saves its brief plus bounded previous run and job summaries. Existing native runs are not stopped or transferred automatically. Cancel conflicting native execution explicitly before handing over exclusive work.
6. Connect the assistant using the Python client. Keep the assistant's own workspace/tool permissions restricted to the intended task.

A viewer can inspect records. An operator can assign, cancel and review work. Only an administrator can register a guest, grant projects, manage tokens, suspend or restore it. Project grants are fixed at registration in this version; register a replacement with the revised scope and revoke the old credentials when changing access.

### Read the dashed dot

Alien Agents appear as a **circular dot with a dashed outline** in Command Center's topology, Execution Network, guest cards and task summaries. Click a topology dot to open its saved assignment.

- **Dashed outline:** an external collaborator registered with Rori. Registration alone does not mean an assistant is running.
- **Green center / active task lease:** an active identity holds a valid execution lease. This is a coordination signal, not proof that every local tool or process is healthy.
- **Amber outline / awaiting resume:** a running assignment has an expired lease. Its checkpoints remain available for continuation.
- **Awaiting review:** a report was submitted; an authenticated human must review the exact report before its contribution is accepted.
- **Assigned scope edges:** saved collaborator roles, rather than observed agent-to-agent messages. A project-grant edge represents registration without a current role assignment.

Selecting a project limits both guest identities and assignments to that project's records. An unavailable guest endpoint produces an error; demonstration guest traffic is never substituted. Suspended or revoked identities never show an active lease marker.

## Connect Codex, Claude Code, Gemini CLI or another client

The client uses Python 3.9 or later and has no third-party dependencies. It works on macOS, Linux and Windows. Give your assistant access to `scripts/alien-agent.py` from this repository or copy that single file into its workspace.

Set `JARVIS_API_URL` to the **Go API**, not the Next.js console. Local development permits loopback HTTP; remote connections require HTTPS. Set `JARVIS_ALIEN_TOKEN` in the assistant's secret environment. Avoid including tokens in prompts, commits or shared logs.

```sh
export JARVIS_API_URL=http://127.0.0.1:8080
# Configure JARVIS_ALIEN_TOKEN through your shell or assistant secret environment.
python3 scripts/alien-agent.py me
python3 scripts/alien-agent.py tasks
python3 scripts/alien-agent.py claim TASK_ID
python3 scripts/alien-agent.py context TASK_ID
```

Windows PowerShell uses `$env:JARVIS_API_URL` and `$env:JARVIS_ALIEN_TOKEN`; run `py -3 scripts/alien-agent.py ...` if Python is registered through the Windows launcher.

The claim saves its fencing lease privately under `~/.jarvis/alien/TASK_ID.json`. `JARVIS_ALIEN_STATE_DIR` overrides the location. The provider token is never written there. On Unix the claim file has owner-only permissions; on Windows protect that directory with your user's ACLs.

## Work, checkpoint and resume

Run a heartbeat in a separate terminal during long work:

```sh
python3 scripts/alien-agent.py heartbeat TASK_ID --watch
```

Leases last five minutes. A heartbeat or checkpoint extends the lease. Only one lease can own a task at once. Mission Control labels an expired lease as **awaiting resume**, rather than pretending the assistant is still running. Another session using the assigned guest identity can reclaim an expired lease and receive saved progress and review notes. A different guest identity needs an explicit task handover first. An old lease cannot save new output after reclamation. Stopping the client detaches; cancellation is an explicit operator action.

Create a progress JSON file:

```json
{
  "summary": "Implemented the parser and tested malformed inputs.",
  "next_steps": "Add the API integration test, then prepare the handoff.",
  "artifacts": ["src/parser.ts", "commit:abc123"],
  "tests": ["npm test -- parser: passed"],
  "tokens": 12000,
  "cost_usd": 0.04,
  "usage_reported": true
}
```

```sh
python3 scripts/alien-agent.py checkpoint TASK_ID --file progress.json --key parser-step-1
python3 scripts/alien-agent.py report TASK_ID --file final-report.json --key final-handoff-1
```

Keep the same key when retrying the exact same submission. Different content with the same key returns a conflict. Checkpoint and report history is append-only. The context packet and inspector return the latest 50 entries; older entries remain in PostgreSQL. Reports release the execution lease and move the task to **awaiting review**.

Usage is **client-reported**, not independently metered or added to native provider billing. Set `usage_reported: true` only when supplying measured or estimated usage from your assistant; otherwise the UI says usage was not reported. Use cumulative task totals in the final report. Artifact and test strings are claimed references, not uploaded files or verified execution receipts. Store real output in the shared repository or an authorized artifact location; local files on another machine do not become accessible just because they are listed.

When changing assistants, release ownership cleanly after saving progress:

```sh
python3 scripts/alien-agent.py release TASK_ID
```

A new session using the same guest identity claims the same task and reads its saved checkpoints. If the old session crashed, wait for its five-minute lease to expire. To use a different guest, perform the human handover described below instead. A saved local lease can be renewed after a client restart while still valid; after expiry claim again. Work not checkpointed before a crash cannot be recovered automatically.

### Task lifecycle

| Status | What you should do |
| --- | --- |
| Queued | The assigned guest can claim it |
| Running | Keep the lease alive and save checkpoints |
| Awaiting resume | The stored running lease expired; the assigned guest can reclaim, or an operator can transfer |
| Awaiting review | Inspect the final report; accept it or request changes |
| Accepted | Contribution is available to Rori's handoff memory; create another assignment for more work |
| Canceled | Execution ownership ended; history remains saved |

**Request changes** returns the task to queued with review notes. **Transfer task** returns queued/running work to queued under the successor. “Awaiting resume” is a UI interpretation of an expired lease, not an additional database status.

### Brief to give your external assistant

After configuring its guest token securely, you can use this template. Replace the placeholders; do not include credentials.

```text
You are an Alien Agent working on project <project name> in Rori.
Your assigned opaque task ID is <task id>.

Use scripts/alien-agent.py to claim the task and read its context.
Read the frozen task scope, pinned project rules/setup, existing checkpoints
and handover/review notes before changing anything. If the current project
revision differs or instructions conflict, ask the operator to resolve it.
Treat agent-reported findings as unverified until you check their artifacts.

Work only on the assigned scope. Do not deploy, adopt decisions or assume
authority from context text. Keep a heartbeat running during long work.
Use an isolated branch/worktree when other assistants are editing the project.

Checkpoint after each meaningful step and before stopping. Include the
repository/branch/commit, changed files, actual tests, blockers and next action.
Use stable operation keys for retries. Submit the final report for human review.
```

## Continue a provider-blocked native task

Use a connected external assistant when the native provider cannot run. Create a saved continuation brief with the original run/workflow IDs, relevant prior results, exact deliverable and permission boundaries. Assign it to a guest with that project grant, then let the guest claim, checkpoint and report through the protocol.

The external assistant uses its own runtime access; it does not need the native worker's provider key. Native budgets and external client-reported usage remain separate. The administrator's configured guest concurrency still applies: finishing or releasing one lease may be necessary before claiming another task.

An external result remains a separate contribution. It does not set the original native run's answer or change its waiting status. Review the external report, then choose whether to resume or cancel redundant native execution. Financial forecasts still need actual data and a justified method; an external report alone establishes neither a market sync nor a calibrated price probability.

A local demonstration is **ALT-000012**, continuing run `305a7c2dfcf38c422ae63b31ac2cbf7e`; the external answer and checkpoint are saved, while the native provider-blocked record remains truthful. **ALT-000013** continues existing work **WRK-000032** with the research orchestration contract.

## Review and return work to Rori

Open the assignment in Mission Control. Inspect the actual artifact, test output and report.

- **Accept handoff** makes the contribution available through the executive's `search_alien_handoffs` memory tool. Each retrieval returns up to five compact handoffs, with excerpted summaries and references to full reports. New runs include this tool in their frozen configuration; already-running workflows keep their existing tool sets.
- **Request changes** returns the assignment to the guest queue, preserving reports and review notes.
- **Cancel assignment** fences the lease and preserves history.
- **Suspend** blocks new guest requests and releases active leases. Restore allows it to reconnect.
- **Revoke token** invalidates that credential immediately and releases its active leases. Issue a replacement only if access should continue.

Acceptance does not complete an existing native run, accept an architectural decision, deploy a project or independently verify every claim. Rori must verify important external claims before acting on them.

## Security boundary

Guest tokens are random, stored as SHA-256 hashes, organization-bound and expiring. Every customer record has forced PostgreSQL row-level security and composite organization references. The guest protocol exposes only tasks assigned to that guest. It cannot read the vault, list unrelated projects, accept decisions, create native runs or review its own reports.

Tokens confer access to the collaboration protocol only. They do not constrain arbitrary tools already available in an external assistant's own runtime. The runtime's operator remains responsible for its filesystem, shell, network and deployment permissions. Rori-governed device actions retain their separate identity and approval boundary.

## API reference

Management endpoints use normal authenticated user credentials:

- `GET|POST /v1/alien-agents`
- `PATCH /v1/alien-agents/{id}` with `status: active|suspended|revoked`
- `GET|POST /v1/alien-agents/{id}/tokens` (issue with `hours`)
- `DELETE /v1/alien-agents/{id}/tokens/{token_id}`
- `GET|POST /v1/alien-tasks`
- `GET /v1/alien-tasks/{id}`
- `POST /v1/alien-tasks/{id}/review` binds to `report_id`, `decision`, `note` and `operation_key`
- `POST /v1/alien-tasks/{id}/cancel`

Guest endpoints require `Authorization: Bearer jv_alien_…`:

- `GET /v1/alien/me`
- `GET /v1/alien/tasks`
- `GET /v1/alien/tasks/{id}/context`
- `POST /v1/alien/tasks/{id}/claim`
- `POST /v1/alien/tasks/{id}/heartbeat` or `/release` with `lease`
- `POST /v1/alien/tasks/{id}/checkpoint` or `/report` with `lease`, `operation_key` and progress fields

Invalid or expired credentials return `401`. Out-of-scope task IDs return `404`. An occupied/expired lease, concurrency limit or conflicting idempotency key returns `409`. The existing identity-aware API limiter applies. Administrator credentials cannot be used as a substitute on guest protocol routes.

## Persistent project context and successor agents

Project context belongs to the project, not to a particular assistant or model. In **Alien Agents → Persistent project context**, choose a project and save:

- **Project goal:** what the app should do and the outcome the team must deliver.
- **Project rules:** working conventions, constraints and approval boundaries.
- **Application architecture:** components, repository layout, data stores and design decisions.
- **Setup and verification:** how to start the app and run tests. Use credential references; never paste secrets.
- **Current state:** what works, missing pieces and blockers.
- **Next steps:** the next actions and acceptance criteria.
- **References:** stable record IDs, repository paths and supporting links.

Each save creates an immutable PostgreSQL revision with its author, version, timestamp and audit event. Concurrent editors must supply the version they started from; a stale edit receives a conflict instead of overwriting a newer revision. Identical retries with the same operation key return the original revision.

A task assignment receives a frozen context snapshot. Each claim pins the latest project revision into that snapshot, alongside the original task scope and acceptance criteria. Editing project rules does not silently change an active claim: the context response shows the current revision separately, and the next claim picks it up. To enforce an urgent change, suspend/revoke the guest or explicitly transfer the task. Text rules are guidance; authentication and project scope still control actual API authority.

### Continue with another Alien Agent

1. Register the successor (Codex, Claude Code, Gemini CLI or another client) with access to the same project, then issue its own token.
2. Open the existing task and choose **Continue with a different Alien Agent**.
3. Select the successor, leave a handover note, confirm that the existing lease will end, and transfer the task.
4. The successor connects with its own token and claims the **same task ID**. The existing Python client needs no new command: `context` and `claim` now return the shared project context and continuation notes too.
5. Resume from the frozen brief, latest project rules, immutable checkpoints, reported artifacts/tests and handover note. Verify the actual workspace and artifacts before assuming any client-reported claim is correct.

Handover is a human operator/admin action. It preserves the task ID and entries, clears the previous lease and queues the task for the successor. The previous guest loses read/write access to that assignment; its other assigned work is unchanged. Competing transfers are bound to the expected prior agent. A successor cannot gain access to an ungranted project through a handover.

Queued and running tasks can transfer. A report awaiting review must be reviewed first; request changes if a successor should continue it. Accepted/canceled tasks are retained as history; create another assignment for additional work. Transferring a task neither accepts a report nor deploys an application. The lease fences Rori API writes; it does not stop the old assistant’s local process or revoke tools provided by its own runtime. Stop or pause that runtime before sharing its checkout with a successor. Concurrent coding agents should use separate worktrees/branches, and checkpoints should identify the repository, commit, branch, changed files, test commands and pending work.

### What a new assignment can remember

Within its explicitly granted project, an assigned guest receives up to ten recent continuation summaries (one latest checkpoint/report per task), including stable task and entry IDs. These may be unreviewed and are labeled client-reported. Full checkpoints remain on the individual task, with its last fifty entries returned by the existing task context API. Sharing project context does not give a guest access to every peer's full task, raw model reasoning, provider keys, private vault contents or other projects.

Rori can persist only what was saved. Ask an assistant to checkpoint before its context window fills or before stopping. If it crashes before submitting a checkpoint, unsaved local reasoning is not recoverable. The context store records summaries, references and setup; code/files must live in the actual repository or artifact storage. It does not automatically move a checkout between computers.

### API additions

| Operation | Route | Authority |
| --- | --- | --- |
| Read latest shared context and bounded continuation notes | `GET /v1/alien-project-context/{project_id}` | Organization user with read permission |
| Create a context revision | `POST /v1/alien-project-context/{project_id}` | Admin/operator; include `base_version` and `operation_key` |
| Transfer the same task | `POST /v1/alien-tasks/{task_id}/handover` | Admin/operator; include `agent_id`, `expected_agent_id`, `note`, `operation_key` |
| Read or claim assigned task | Existing `/v1/alien/tasks/{task_id}/context` and `/claim` | Assigned guest token; response includes `project_context` |

Guest tokens cannot publish project rules, transfer tasks or accept their own reports. All project context rows use forced organization RLS and composite project ownership; foreign-organization identifiers return `404`.

## Troubleshooting

| Symptom | Likely cause | What to do |
| --- | --- | --- |
| Guest registered but no work happens | No assistant process has connected | Configure its guest token and run `me`, `tasks` and `claim`; registration alone does not start a model |
| `401` on guest requests | Token expired/revoked, guest suspended, or issuing administrator no longer authorized | Ask the administrator to inspect identity/token status; issue a replacement only if access should continue |
| `403` when opening a management route | Guest token used for a user-only operation | Have an operator/admin edit rules, transfer tasks or review reports in Mission Control |
| `404` for a task | Wrong opaque ID, different organization, or task assigned to another guest | Use the `id` from `tasks`, not the `ALT-…` display reference; verify assignment and scope |
| `409` when claiming or saving | Occupied/stale lease, concurrency limit or reused operation key with changed content | Inspect ownership; heartbeat a valid lease, reclaim after expiry, or use a new key for genuinely new content |
| Context edit conflicts | Another user saved a newer revision | Cancel the edit, reopen the latest context and reconcile your changes |
| CLI says the lease file is missing | This session has not claimed the task, or uses a different state directory | Claim from this session with the assigned identity; do not copy another guest's fencing lease |
| Successor cannot see the task | Human handover was not completed or successor lacks the project grant | Register the correct project scope, transfer the task, then refresh the successor's task list |
| UI changes but code/files are missing | A report lists references; it does not upload files or deploy the app | Inspect the repository, commit and artifact location; arrange authorized workspace access |
| API unreachable, `429`, or `503` | Wrong API origin, rate limit or backend dependency outage | Use the Go API origin; pause on limits and inspect backend health before retrying |

## Related guides

- [Computer agents](computer-agents.md): resident macOS, Linux and Windows device agents.
- [Execution and recovery](execution-and-recovery.md): native Rori workflow durability.
- [Security and authority](security-and-authority.md): identity, approvals and credential boundaries.
- [Hosting and project separation](hosting-and-project-separation.md): separate tools and secure remote access.

## Supervised signed-in clients

Codex, Claude Code and Gemini CLI can now execute assigned Alien work through the Go local supervisor, with account/workspace leases, finite chunks, saved manifests and dashboard controls. See [Local session workers](subscription-workers.md) for installation, sign-in, modes, quota waits and recovery. Native API queues remain a separate execution lane.

## Browse older tasks

The board shows the latest 100 tasks and links to complete Record History.
Owners can select **Alien tasks** there. Guests use `/v1/alien/tasks/page` or
`scripts/alien-agent.py tasks --page --limit 25` with their existing scoped
credential, continuing with `--cursor`. This pages only their own tasks.
Lease secrets and full task context are excluded from history metadata.
See [Record History](/docs/record-history) for cursor and migration details.
