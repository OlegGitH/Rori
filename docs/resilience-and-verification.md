# Resilience and verification

## Dashboard observations

The console checks saved records every five seconds and readiness every 30 seconds
while the tab is visible. A hidden tab stops checking and catches up as soon as it
is shown again. While the backend keeps failing, the record checks back off
(5, 10, 20, 40, then every 60 seconds) so open consoles do not hammer a recovering
backend; one successful check returns to every five seconds, and choosing refresh
checks at once. A slow observation finishes before another timer poll starts. Choosing refresh
cancels an older read, and leaving the page cancels its outstanding requests.
Each observation has a 20-second deadline. An outage preserves existing records
with an unavailable indication; a later successful check restores connection
status. This affects page observations, not the durable execution of your tasks.

## Work inbox navigation

Creating work from the global button opens the saved record even when the Work
inbox is already mounted. The page follows the selected record in the route,
clears a different detail panel while loading and ignores responses from an
older navigation. This prevents a previous brief from appearing under a new
work link. Saving a brief still does not launch it; execution is explicit.

## Outbound connection ownership

Per-operation HTTP clients release their idle connection pools after feed checks,
provider tests, market reads, MCP discovery and webhook delivery. Closing the
guarded pool leaves a caller's original transport intact. Organization rules,
checked destination addresses, TLS verification and request budgets still apply.

## Clean checkout type checks

Each Next application generates its route/environment declarations before
running TypeScript. Generated `next-env.d.ts` files and old candidate paths are
not source inputs. A clean checkout no longer depends on an earlier local build
for type checking.

## Running verification

`make test-all` produces an HTML report and complete stage logs. The full
inventory includes the console, Radar, Fly-Brain, Inbox, the five other project
web applications and AgentReconcile. Browser stages need their documented test
servers; database/Temporal tests need Docker. Never point mutation suites at a
production workspace. Use isolated databases and mock providers.

Each stage has a finite deadline (`--stage-timeout` on the report command). A
timeout is a failure, and cancellation terminates that stage's process tree.
The JSON/HTML keeps bounded output while the complete log remains on disk.
`artifacts/test-reports/latest.html` opens the actual run directory so evidence
links stay valid. Coverage, browser fixtures and mock contracts do not certify
cloud recovery, paid provider capacity or production security.

The root backend Docker context includes only its Go source, module files and
configuration. Backups, environment files, local keys and unrelated application
artifacts are excluded rather than sent into runtime build layers.

The integration Compose overlay fixes every model role to the local mock, clears
other provider API credentials and uses separate test-image tags. Unless you
explicitly request reuse, the script builds both API/worker and mock images.
Image-building recovery checks now refuse to start below 20 GiB free;
prebuilt-image runs require 2 GiB. This is a capacity guard, not evidence that a
run passed. Use an isolated runner for the full matrix on small machines.

The Go coverage target includes the race detector and a fresh database per
package. The full report retains failures; rerun a corrected stage before
claiming the revision passes.

## Local cache recovery on 31 October 2026

Docker Desktop's normal restart timed out. After reopening the stuck application,
PostgreSQL and Temporal recovered, but Redis reported an invalid append-only
file. The original Redis data was backed up privately before any repair. An
isolated copy passed the integrity check and a separate Redis startup test.
The repair removed a corrupt 271-byte tail; commands in that tail could not be
recovered. This was not a lossless restore.

The original volume received only the repaired incremental file, after checking
that no agent runs or device jobs were active and stopping API/worker writers.
Redis returned PONG and the API recovered. All 21 project IDs remained, and the
native queue stayed paused. Original backup and recovery evidence remain under
private operator storage. PostgreSQL records were not restored or reset.

Cloud hosting remains on hold. The saved deployment-planning window is
2–8 November 2026; this local refactor does not authorize provisioning or spend.
