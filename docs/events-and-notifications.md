# Events and notifications

Rori's **Event Timeline** (`/activity`) follows recorded work across projects. The **Notification Center** (`/notifications`) selects important events from the same durable history. Open the bell in the top bar for your unread count and five recent unread notifications.

## Follow a task

1. Save a work brief. Its **WRK reference** identifies the submitted work.
2. Launch it. The timeline records the run ID and task-start events.
3. A specialist receives a **JOB reference**. Its starts and outcomes appear in the same run history.
4. Each durable model request records the selected provider/model and non-secret credential reference before the request is made.
5. After a saved response, the completion event shows reported input/output tokens and saved cost. Failures, capacity waits, approvals and final outcomes remain inspectable.

External collaborators use **ALT references**. Assignment, claim and handoff events include the readable Alien task reference and project. A submitted handoff is **Awaiting review** until an authorized human accepts it; a report is not automatic acceptance.

Click a **Run ID** to filter the timeline to that run. Project references link to the project board. Work and specialist IDs remain visible for correlation. Event IDs are stable; per-run sequence numbers preserve the execution order within a run. The combined timeline sorts by event ID and is not a global wall-clock ordering guarantee across concurrent transactions.

## Credentials are different from model tokens

An **API credential** authorizes the request. It is not consumed like a model token. The event row may show a saved vault label and credential record ID, or `environment:provider`. It never displays the key value, encrypted envelope, prompt, raw provider response or arbitrary event payload.

**Model tokens** measure the provider-reported input and output. A started model attempt means the request was admitted and saved before invocation; a crash can occur before the provider receives it. Before a response, Rori can show a **reserved cost estimate**; it cannot know final consumption yet. After a response, it shows saved priced cost or a clearly labeled conservative estimate. An interrupted or failed request can still consume provider quota without returning a token report.

Exact credential provenance is recorded for new durable generations starting with this release. Older records without that field show **Credential provenance not recorded**. Current credentials are never substituted into historical records. Vault labels are displayed from current metadata; the saved credential ID is the stable reference.

Credential tests and external/Alien Agent activity do not automatically provide metered usage through this generation path. Their recorded events still appear, but missing consumption stays unknown. Provider quota and account-wide billing remain separate; see [API guide and usage](api-selection-and-usage.md).

## Important event categories

| Category | Examples |
| --- | --- |
| Tasks | Work saved/launched, run and specialist starts/outcomes, computer tasks, Alien Agent assignment/claim/handoff |
| Providers | Model request starts and completed usage |
| Approvals | Human approval requested, approved or denied |
| Security | Recorded findings, incidents, quarantine and credential/token lifecycle changes |
| Attention | Failed events, quota/capacity waits, route failover, budget thresholds and rate-limit rejection |

All five categories are enabled initially. Historical important events are included in your initial unread backlog. **Notification preferences** lets you mute categories for yourself in the current organization. Muting does not delete events or stop execution. The all-events timeline continues to show the recorded history.

## Reading and delivery

- Mark one event read, or use **Mark loaded events read** for the current page (maximum 50 events in the UI).
- Read state and preferences persist in PostgreSQL for each user and organization. Another user's inbox is unaffected.
- Repeated reads are safe. Audit events remain append-only; marking read changes a separate receipt.
- Mission Control polls every **15 seconds while open**. New visible important events can produce a grouped in-app notice. Initial history does not generate a burst of notices. Older backlog entries revealed by marking events read do not count as new notices.
- When browsing older pages, select **Newest** to resume polling that page. The bell continues polling independently.
- If the backend is unavailable, the UI shows an error and treats retained counts as stale. Committed history is retrieved after reconnection.

This release provides **in-app notifications**. Email, Telegram delivery, browser push and mobile push are not configured. Closing the browser does not stop tasks; reopen the notification center to retrieve the saved event history. Polling notices are a convenience; the durable inbox is the record of events, including events committed later by another worker.

## Filter and inspect

Filter by project ID/reference, run ID or exact event type such as `model.completed`. Use **Unread only** to inspect unread rows. **Older events** uses bounded pagination; **Newest** returns to current activity. Search filters are scoped to the authenticated organization; another organization's identifiers do not expose records.

The timeline contains **committed Rori events**. It cannot infer operating-system activity or external actions that have not been instrumented and recorded. Viewing or refreshing it makes no model requests.

## API and access

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/v1/event-feed` | Sanitized event history, unread count and caller preferences |
| PUT | `/v1/notifications/preferences` | Save caller's enabled categories |
| POST | `/v1/notifications/read` | Mark up to 100 visible event IDs read idempotently |

Feed filters are `limit` (1–100), `before` (event ID), `project_id`, `run_id`, `type`, `notifications=true` and `unread=true`. Event IDs are JSON strings to preserve large integer IDs exactly.

All three member roles may read events and manage their own attention state. Personal notification mutations do not grant execution authority. Neither user ID nor organization ID is accepted from mutation bodies. Alien guest credentials cannot read the organization-wide feed.

The database enforces organization and user scope on notification tables. New model attempts retain a non-secret credential reference in application state; Temporal workflow definitions and activity boundaries are unchanged.
