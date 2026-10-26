# Create work: projects, tasks, subtasks and inputs

Use **Create work** in the top navigation or open **Control → Work inbox**. The guided popup helps you describe a result Rori can evaluate. Saving a brief does not start an agent or charge a model provider. Launching a task is a separate action.

## Choose the right type

| Type | Use it for | Required information | What saving does |
| --- | --- | --- | --- |
| Project | A shared goal spanning several tasks | Title, goal, measurable success criteria | Creates a real project in the portfolio and a saved intake record |
| Task | One independently reviewable outcome | Title, outcome, success criteria, deliverable | Saves a brief you can launch as a durable mission |
| Subtask | A bounded part of an existing task | A parent task and the same fields as a task | Inherits the parent’s project and includes the parent brief as background |
| Supporting input | Source excerpts, observations or requirements | Title, original source, source content | Saves unverified material you can explicitly attach to later tasks |

A task is your work definition. A mission is a submitted run. Specialist jobs are the agent’s internal delegation records. These are distinct records. Subtasks run independently; creating or completing one does not automatically launch or complete its parent. One level of subtasks is supported.

## Write a useful brief

1. **Define the outcome.** Explain what should change or become known, and why it matters. “Compare three hosting options for our local Rori deployment” is more useful than “research hosting.”
2. **Make success observable.** Write one check per line: “Compare monthly cost, recovery time and maintenance effort for each option.” Avoid checks such as “make it good.”
3. **Name the deliverable.** Ask for a comparison table, a patch proposal, a concise recommendation, a JSON structure or another reviewable output. Specify the audience, language and useful level of detail.
4. **Provide context.** Include the current state, known decisions, constraints, dependencies and terminology. Keep scope and exclusions explicit.
5. **Give a short example.** An example output or acceptance example helps clarify format and expectations.
6. **Handle uncertainty deliberately.** Choose whether to return blockers and questions, or proceed with clearly stated assumptions. Returning questions ends that run; this form does not create an interactive approval wait.

These recommendations draw on [OpenAI’s prompt engineering guidance](https://developers.openai.com/api/docs/guides/prompt-engineering) and [Anthropic’s prompting guidance](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/overview): explicit instructions, useful context, examples, and defined success criteria. They improve clarity; they do not guarantee a correct model response. Inspect the result and its supporting evidence.

## Add supporting input

Create a supporting input before creating the task. Record its original source and paste the relevant excerpt. A URL identifies the source; it is not fetched or verified by this form. Use the same project for the input and the task, or leave both unscoped.

During **Context & boundaries**, select up to eight saved inputs. Only selected inputs are included. Selection menus show the latest 100 records. The work inbox supports loading older records. Keep excerpts short: an individual brief allows 16 KB, and the combined task, parent, project and input snapshot must fit within 32 KiB. If saving reports that the combined context is too large, shorten the brief or select fewer inputs.

Input content is treated as unverified source material. Its text does not grant authority or override the agent’s configured instructions. Do not paste passwords or API keys; store provider credentials in the Credential Vault.

## Review, save and launch

1. Review the entered information in the popup and select **Save task**, **Save subtask**, **Save input**, or **Save project**.
2. In the work inbox, inspect **Exact assembled brief & linked context**. Linked context is copied when the record is saved. Later edits to a project do not silently change this saved snapshot.
3. For a task or subtask, select **Launch task**. This sends the saved brief to the configured model and can incur provider charges. Existing specialist and critic execution applies.
4. Follow the run status in the inbox and select **Open mission and result** to inspect the durable result. Closing the popup or browser does not cancel a submitted run. Use the mission’s explicit cancellation control.

Saved briefs are immutable. Create a new work record for a revision. Text currently being entered stays in the popup; leaving the page can lose unsaved work. Closing a dirty popup asks whether to discard it. Saved work survives browser and application restarts.

## What the controls mean

- **Priority and target date** are planning preferences. They do not schedule execution, reorder the queue, or impose a deadline.
- **Sensitivity** is descriptive metadata. It does not introduce new access restrictions or redact model input. Selected source content is sent to the configured provider when the task runs.
- **Constraints** express the requested boundaries of the work. They cannot grant network, filesystem, financial, or device capabilities. Existing policies and permissions remain authoritative.
- **Projects** group related work. Existing objectives can still be managed in the project portfolio; an objective is not a task.
- **Access** uses existing workspace roles: administrators and operators can create and launch work; viewers can inspect it. This is shared workspace access, not private per-user storage.

## Reliability and API reference

| Operation | API |
| --- | --- |
| Create a saved brief | `POST /v1/work-items` with `Idempotency-Key` |
| List saved work | `GET /v1/work-items?limit=100&offset=0` |
| Read a brief and frozen prompt | `GET /v1/work-items/{id-or-reference}` |
| Launch saved work | `POST /v1/runs` with `{"work_id":"…"}` and `Idempotency-Key` |

The browser adapter keeps access tokens in the existing HTTP-only cookie. Create requests preserve an idempotency key across retries of unchanged form content. Reusing a key with different content returns a conflict. Launching uses a stable key derived from the saved work ID. The database creates the session, run, work link, events and outbox command in one transaction, so retries cannot leave a partially launched task. Each saved task has at most one run.

Migration `00009_work_items.sql` adds work records, relationships and immutable brief protection. Run the normal explicit migration command before deploying the updated API. The existing PostgreSQL backup and restore process includes these records.
