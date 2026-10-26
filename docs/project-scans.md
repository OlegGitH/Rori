# Project scan agents

## What they do

Open **Control → Projects & work → Project Scans** to manage small background
watchers. They read saved Rori records and publish timestamped reports.
These checks make no AI-provider calls: each scan uses **0 model tokens and
$0 model cost**. Normal application and database hosting costs still apply.

| Watcher | Checks | When it asks for attention |
| --- | --- | --- |
| Task watcher | Active runs, recent failed runs, stale runs, unstarted work, pending project-linked approvals | A run failed, a run has not changed for the configured duration, or approval is pending |
| Spend watcher | Saved input/output tokens and estimated model cost in the lookback window | Estimated cost reaches the per-project threshold, or tokens have no known price |
| Security watcher | Open security findings linked directly to the project, its runs, or specialist jobs | At least one finding remains open |

“No flags in checked records” describes only those checks. It is not a security
certification or website uptime result. These watchers do not fetch websites,
scan repository files, run builds, or install software on a computer.
Unlinked and organization-wide findings remain visible in Security Center.
Spending is an estimate from the current model rate card, not an invoice.

## Create and configure a watcher

1. Click **Add agent** beside the type of check you need.
2. Name it, such as “Radar task health”.
3. Select exactly the projects it should inspect. **Select active projects**
   copies the current project list; future projects are not included automatically.
4. Set the interval (5 minutes to 7 days).
5. For task and spend checks, set a lookback window (1 to 720 hours).
6. Set the stale-run duration or per-project cost alert threshold when applicable.
7. Enable **Run automatically**, or leave it paused for manual scans.
8. Save, then click **Scan now** to verify the configuration.

Administrators configure, pause, and remove watchers. Operators can request a
manual scan. Viewers can read configurations and reports. Every operation uses
the authenticated organization; projects from another organization cannot be
selected. Up to 20 watchers and 100 projects per watcher are supported.

## Read results

The watcher card shows its selected projects, schedule, last completion, and
whether a scan is queued or running. Reports refresh every five seconds.
Expand a report to see each project's observations, links to its project board,
and supporting record IDs where available. The history shows the latest 50
reports; use the watcher filter to narrow the list.

**Pause** stops future scheduled scans. A manual scan remains available.
An already-started scan finishes using its saved project selection and thresholds.
Configuration changes apply to subsequent scans. **Remove agent** disables the
watcher and fences off unfinished results, retaining earlier immutable reports.
Removing a project from a watcher does not delete the project or its work.

## Restart and concurrency

The API maintenance service checks due watchers every 15 seconds. PostgreSQL
stores configuration, targets, next-due times, frozen scan inputs, leases, reports,
and audit events. Each organization has independent forced RLS boundaries.

Concurrent replicas claim work with `FOR UPDATE SKIP LOCKED`. A 90-second lease
has a fencing token; an old worker cannot finalize after another worker reclaims
its scan. Each scan has a 45-second execution limit and a stable report ID.
After a crash or database outage, the same saved scan can be reclaimed once its
lease expires. Repeated manual requests coalesce into one scan. Completion,
report creation, schedule advancement, and the completion event commit together.

The watcher needs the API and PostgreSQL online. If the backend is unavailable,
the console shows a request error and retains its last loaded data. A scan pending
during an outage resumes after recovery; an outage is not a failed project check.

## API

| Method and endpoint | Purpose |
| --- | --- |
| `GET /v1/project-scans` | List configured watchers |
| `POST /v1/project-scans` | Create a watcher |
| `PUT /v1/project-scans/{id}` | Replace its editable configuration |
| `DELETE /v1/project-scans/{id}` | Retire it and retain history |
| `POST /v1/project-scans/{id}/scan` | Queue one manual scan; returns `202` |
| `GET /v1/project-scans/reports?agent_id={id}` | Read the latest 50 saved reports |

Configuration fields: `name`, `kind` (`tasks`, `spend`, or `security`), `enabled`,
`project_ids`, `interval_minutes`, `lookback_hours`, `stale_hours`, and
`cost_threshold_usd`. Unknown fields are rejected. Organization scope is implicit.
