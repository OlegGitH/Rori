# Browse complete saved history

Open **Observe → History**, or **Record history** on the
Command Center. Pages that show only recent records link here from
**About this data** under their title.

The dashboard intentionally loads a recent window of up to 100 records per
collection. Record History pages through the full matching collection, 25, 50
or 100 records at a time. There is no 100-record total cutoff and no need to
load the whole database into the browser.

## Find a record

1. Choose a **Collection**: projects, objectives, work items, sessions, runs,
   specialist jobs, results, evidence, artifacts, decisions, approvals,
   computers, computer jobs, signed receipts, Alien tasks or audit events.
2. Enter a title, message, reference or stable ID in **Search**. Text is matched
   literally; `%` and `_` are ordinary characters, not wildcard operators.
3. Optionally enter a **Project ID or reference** and a **Status**. These filters
   control this view; the dashboard project selector does not silently change it.
4. Choose **Apply filters**. The results heading names the applied collection.
5. Use **Older records** and **Previous** to navigate. The final page says
   **End of matching history**. **Inspect saved record** shows the persisted
   fields; **Related view** opens a project board, run activity or device view
   where that relationship is supported.

Changing filters starts a new traversal. **Start fresh** returns to the first
page with a new insertion boundary. A failed read shows an error and an explicit
retry; it does not silently substitute demo records or report an empty history.
Late responses from an old filter cannot replace the current results.

## What the boundary means

Each traversal keeps its original creation-time boundary. Newer records do not
push older entries off later pages. Equal creation timestamps are ordered by
stable ID, and event IDs retain their full integer precision.

This is a live database view, not an immutable export or backup. Records can be
updated while you browse; changing status/text can change whether a record
matches your filters. Refresh before acting on an old record. Project filters
follow saved parent relationships, not guessed associations from prose. Devices
are associated through their recorded project jobs; events match project/run
relationships. A status filter on a collection without that field returns no
matches.

Dashboards, portfolio aggregates and status boards remain recent-record views.
Use this screen for complete record inspection; it does not claim to turn their
charts or totals into an unlimited historical analysis. Session messages retain
their separate paginated session API.

## Access and data protection

The server derives the organization from the authenticated identity. Every page
uses the same PostgreSQL row-security context as ordinary record reads. A cursor
from another organization is rejected, and changing filters invalidates a cursor.
Cursors identify a position, not permission. Credentials, enrollment secrets,
raw provider checkpoints and arbitrary SQL tables are not exposed by this screen.

## API

`GET /v1/record-history/{collection}?limit=50&query=...&project_id=...&status=...`

The reply contains `resource`, `items`, `has_more`, `next_cursor`, `start_cursor`, `as_of` and
`limit`. Send the returned `next_cursor` as `cursor` with the same filters for
the next page. The `start_cursor` returns to the first page with the same insertion boundary. Stop when `has_more` is false. The page limit is 1–100. Unsupported
filters, duplicate parameters and arbitrary organization filters are rejected.
The existing `/v1` list endpoints remain array-shaped and retain offset paging.

Migration 42 adds online indexes for organization, creation time and stable ID.
Run the explicit migration command before promoting the new API. It adds no
customer fields or permissions and cannot remove saved records. If a concurrent
index build is interrupted, inspect index validity and repair it before retrying;
do not mark an invalid index successful or alter an applied migration.

## Alien task history

The Alien Agents board remains a recent 100-task overview. Its complete-history
link opens **Alien tasks** here. Migration 43 adds organization/agent cursor
indexes; run explicit migrations before deploying the changed API.

Guests use `GET /v1/alien/tasks/page?limit=25` with the same cursor envelope. Their
agent and organization come only from their credential. Peer-agent cursors and
query overrides are rejected. Owners use `/v1/record-history/alien_tasks`. Pages
contain metadata, not lease tokens, credential IDs or full task context. Use the
existing scoped protocol for an authorized task's context.

CLI: `python3 scripts/alien-agent.py tasks --page --limit 25`, then repeat with
`--cursor` and the returned value. Keep filters unchanged; stop at
`has_more=false`. The original `tasks` command remains a recent array.
