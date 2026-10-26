# Execution queues: task chunks and time windows

Execution queues let you control how much saved work Rori may start. The queue, selected task order, start time, deadline and run links live in PostgreSQL. Admitted tasks continue through the existing Temporal workflows and saved model checkpoints.

Open **Control → Projects & work → Execution Queues**, or visit `/execution-queues`.

## Start with a small chunk

1. Create clear tasks in **Work inbox**, including their project, outcome, expected deliverable and success criteria.
2. Open **Execution Queues** and inspect each brief before selecting it. Selection order becomes execution order. A project filter helps narrow the list.
3. Select **Task chunk** for a finite group, or **Time window** for 1, 2, 3, 4, 5, 6 or 7 hours.
4. Leave concurrency at **1** initially. You may choose up to **3** active runs; organization, user and deployment capacity can impose a lower limit.
5. Leave **Pause new admissions after a failed or canceled run** enabled unless you explicitly want independent tasks to continue.
6. Click **Save paused queue**. Saving alone does not start a model or spend provider credit.
7. Review the saved selection, then click **Start queue**.
8. Follow actual run links, recorded token usage and cost. Closing the browser does not stop work.

For example, select three independent research briefs and start a chunk with concurrency 1. Rori starts the first, waits until it settles, then starts the second. It does not infer that a parent task is complete when a subtask finishes.

## What does the clock control?

A time window is an **admission window**, measured from the first start using the database clock. No new tasks start after that deadline. Already admitted runs may finish after the deadline.

| Control | New admissions | Active runs | Deadline |
| --- | --- | --- | --- |
| Start | Enabled | Execute under their native policy | Set once on first start |
| Pause queue | Held | Continue | Keeps counting |
| Resume | Enabled after checks | Retain checkpoints and budgets | Original deadline stays |
| Stop new tasks | Permanently stopped for this queue | Continue | Retained for history |
| Cancel active runs | Permanently stopped | Durable cancellation requested | Retained for history |
| Window expires | Stopped | May finish | Never extended automatically |

Pauses, provider throttling, outages and human approval waits consume wall-clock time. A seven-hour window does not promise seven hours of active model work. This release does not offer a hard kill at exactly the deadline. Cancellation is explicit, cooperative and durable; an already dispatched external request may still finish.

Unstarted tasks from a stopped or expired queue can be explicitly selected into a new queue. Their old selection remains visible. Launched work cannot be launched a second time: create a new continuation brief if a fresh run is needed.

## Eligibility and review

Only saved, unlaunched tasks and subtasks are eligible. Projects, supporting inputs, archived-project candidates and tasks already reserved in another open queue are excluded. Tasks covered by their own or their parent's Alien Agent assignment are excluded, including handoffs awaiting review or already accepted. Rori does not relaunch a completed contribution because its original brief still appears saved.

The candidate list shows up to 200 eligible records. Each queue contains 1–50 explicit selections; an organization may keep up to ten open queues. No tasks added to a project later are silently added to an existing queue. Queues are not recurring schedules.

With pause-on-failure enabled, failed or canceled runs hold remaining tasks. Resume acknowledges failures already present; a later new failure pauses the queue again. **Completed** means all selected runs reached a terminal state, not that every run succeeded or that a human accepted its results. Critic findings, unresolved blockers and decision proposals remain subject to their normal review rules.

## Provider waits, costs and limits

A `waiting_provider` run occupies an active slot. It does not cause duplicate submissions or reset generation attempts. Use its Mission page to inspect the reason and the existing provider-resume controls. Queue Resume controls admission of pending tasks; it does not reset or resume every child run.

Queue admissions also use the existing distributed user and organization run-submission rate limits. An exhausted submission quota leaves the next item pending for a later scan; unavailable Redis prevents new admissions.

Each task freezes its model routing, tools, prompts, context and limits when admitted. Existing successful steps are reused on retries. Existing organization daily/monthly limits, per-run token/money limits, provider leases and finite workflow budgets remain binding. This release does not introduce an additional aggregate queue spending cap. Review organization budget settings before running a long window.

Recorded tokens and cost come from saved completed provider attempts. They can include estimates or unpriced calls and are not a provider invoice. Disconnected or unreported requests, manual credential tests and external Alien runtime usage are not inferred as zero-cost verified usage.

A queue grants permission to start only the selected native briefs under the creator's current organization role. It does not grant shell, trading, deployment, device, network or approval authority. Viewer and Alien guest credentials cannot create or control queues. The creator must retain an active administrator/operator membership. This is a persistent operator instruction, not a browser session: signing out alone does not stop it. Use Pause, Stop or cancellation to revoke the running instruction.

## Recovery and concurrency

The API scheduler scans saved running queues approximately every ten seconds, admitting at most one ordered task per queue per scan. PostgreSQL serializes queue controls, deadline checks, concurrency checks and run creation. A stable per-task operation key prevents a repeated scan or competing API replica from duplicating the run. The selected entry, run, audit events and Temporal start outbox are committed together.

After an API restart, the scheduler finds existing queues. After worker or Temporal interruption, the native workflow continues from its saved execution history and checkpoints. A provider request whose result was never saved can execute again; this is different from replaying an already saved response. Outages do not reset the queue deadline or native budgets.

Admission configuration, capacity or budget conflicts pause the queue with a visible instruction to inspect the underlying records. Infrastructure failures leave it saved for a later scan. No provider key is stored in a queue.

## Native versus Alien execution

Execution queues launch Rori's existing native agent workflows. Supervised signed-in Codex, Claude Code and Gemini clients use the separate [local session-worker lane](subscription-workers.md) under Alien Agents. An engineering brief can investigate, reason and use only its configured tools. Creating a queue does not launch a Codex, Claude Code, Hermes or OpenClaw process on your computer.

Alien Agents remain explicitly connected external collaborators with project-scoped tasks, durable checkpoints and human-reviewed handoffs. The Go session-worker supervisor can launch supported local CLIs after installation, sign-in and explicit worker enablement; registering a guest or starting a native API queue alone does not launch it. Existing device jobs retain their exact-action approval requirements. A native planning result must not be presented as a deployed website or applied source patch.

## API

All routes require the existing bearer authentication and derive organization scope from that principal.

| Route | Purpose |
| --- | --- |
| `GET /v1/execution-batches` | List saved policies, ordered items, durable run states and recorded usage |
| `GET /v1/execution-batches/eligible` | List eligible saved tasks with project labels |
| `POST /v1/execution-batches` | Save a paused queue; requires `Idempotency-Key` |
| `POST /v1/execution-batches/{id}/start` | Start a paused queue and establish its original deadline |
| `POST /v1/execution-batches/{id}/pause` | Hold admissions atomically |
| `POST /v1/execution-batches/{id}/resume` | Continue pending work under the original policy |
| `POST /v1/execution-batches/{id}/stop` | Close admissions without canceling active work |
| `POST /v1/execution-batches/{id}/cancel-active` | Stop admissions and enqueue native run cancellations |

Create body: `title`, `mode` (`chunk` or `window`), `hours` (0 for a chunk, otherwise 1–7), `concurrency` (1–3), `pause_on_failure`, and ordered unique `work_ids` (1–50 opaque IDs). Identical retries of a creation key return the same policy; changed content conflicts. The body cannot set an organization, run link, model credential or approval.

Schema 35 adds forced-RLS queue and selection records with organization-composite foreign keys. Existing `JarvisRunV1`, `JarvisRunV2`, `JarvisRunV3` and device workflow definitions are unchanged.
