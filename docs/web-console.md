# Web console

The console runs at `http://127.0.0.1:3000`. It has five areas: **Work**,
**Agents**, **Trust & security**, **Observe** and **Settings**. Press ⌘K to find a
page. Use the project selector at the top to limit most pages to one project.

What you see comes from saved records. The page refreshes every five seconds while
its tab is visible. If the backend is unreachable, the last records stay on screen
and are marked as offline.

## Plan work

A **project** groups related work. A **task** is one result you can review. A
**subtask** is part of a task. A **supporting input** is text you attach to later
tasks, such as an excerpt or a requirement.

Use **Create work** or **Work → Work inbox**. A good brief has:

1. **An outcome.** What should be known or changed, and why.
2. **Checks you can observe.** For example "compare monthly cost and recovery time
   for each option", not "make it good".
3. **A deliverable.** A table, a patch proposal, a short recommendation.
4. **Context.** Current state, decisions already made, and what is out of scope.

Saving a brief does not start anything and costs nothing. **Launch task** starts a
run. A saved brief cannot be edited; create a new one to change it. A brief holds up
to 16 KB, and with its attached inputs up to 32 KiB. A URL in a brief is not opened
for you.

Priority, target date and sensitivity are notes. They do not schedule, order or
restrict anything.

## Runs

**Work → Runs → Missions** lists runs with their jobs, reviews, routes and answer.
**Launch mission** starts one without a saved brief. Closing the browser does not
stop a run. **Cancel run** does, at the next checkpoint; an action that is already
executing may still finish.

A run in `waiting_provider` is paused, for example because credit ran out. Fix the
cause and choose **Resume run**.

## Execution queues

A queue starts saved tasks for you, in an order you choose, one to three at a time.
Find it under **Work → Runs → Execution queues**.

- A **task chunk** runs a fixed list of 1 to 50 tasks.
- A **time window** starts new tasks for 1 to 7 hours after you first press
  **Start queue**.

The window limits when tasks *start*. A task that has started may finish later, and
a pause does not extend the window. By default the queue pauses after a failed or
canceled run. **Stop new tasks** lets active runs finish. **Cancel active runs** also
stops those.

A completed queue means that every run ended, not that every result is good. Queues
have no spending limit of their own; the [budgets](model-providers.md#budgets) apply.

## Approvals

**Work → Approvals** shows each proposal with its target, exact content, policy and
SHA-256 hash. Read the content before you approve. An approval covers that request
only, and it may start at once. If an agent is waiting and nobody decides within
24 hours, its request expires.

## Decisions and evidence

Agents can propose a decision. Only a person can accept, reject or replace one, under
**Trust & security → Evidence & decisions**.

**Agent Court** lists the critic's verdicts. Uphold one, or overturn it with your own
score. The [model steward](model-providers.md#model-steward) learns from your score.

## Security pages

**Trust & security → Security** shows findings, incidents, quarantine, the memory
firewall, tool risk and the supply-chain scan. **Resilience lab** runs time-limited
outage drills and red-team campaigns. A drill affects live routing, and a campaign
spends money up to the limit you set, at most $20. See
[runtime protections](security-and-authority.md#runtime-protections).

## Project scans

**Agents → Project scans** runs small watchers over saved records. They use no model
and cost no tokens.

| Watcher | Flags |
| --- | --- |
| Task | Failed runs, runs without progress, approvals that wait |
| Spend | Estimated cost over a limit, usage without a price |
| Security | Open findings linked to the project |

Choose the projects and an interval from 5 minutes to 7 days. "No flags" covers only
these checks. Watchers do not read your code or test your website.

## Notifications in the console

**Work → Notifications** collects approvals, failures, security events and budget
warnings. You can mute categories for yourself. **Event timeline** shows all recorded
events. To send events elsewhere, see [notifications](notifications.md).

## Working rules

Under **Settings → General**, an administrator can save standing instructions, for
example a review checklist. New runs and new alien-agent claims receive them. They
are guidance for the model. They grant nothing and enforce nothing. Do not put
secrets in them.

## History, traces and replay

**Observe → History** pages through all saved records. Other pages show at most the
latest 100 of each kind. **Traces** shows a run's events in order. **Replay** rebuilds
a run from its records; it does not call the model again. **Audit** shows events and
signed device receipts.

## On a phone

Open `/mobile`. You can check runs, start work, decide on approvals and suspend a
computer, with the same account and rights. Add it to the home screen from the
browser menu.

A phone cannot reach `127.0.0.1` on your computer. Publish the console over HTTPS
first; see [remote access](operator-guide.md#remote-access). There are no push
notifications and no offline mode. Changes are disabled while the page is offline or
its data is old.

## How to read the numbers

- **Cost** is an estimate from recorded tokens and prices, not an invoice.
- **Budget** is a limit you set, not credit you own.
- **Trust and risk** are indices from fixed rules, not probabilities.
- A **critic score** is a model's opinion.
- **Accepted** means a person adopted a decision, not that its claims are true.
- `unverified_model_knowledge` is a claim nobody checked. `tool_observed` came from
  a real read or command.
- **Online** means a heartbeat in the last 90 seconds, not that commands will work.
- **No findings** means no rule matched.
