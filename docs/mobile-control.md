# Mobile Mission Control

Manage Rori from your phone using the same website, account and saved records as your desktop. The first mobile version is a web app with home-screen installation metadata. A separate App Store or Play Store application is not required.

## Open the mobile workspace

Visit `/mobile` on your Rori website and sign in. You can also select **Mobile control** at the bottom of the full console's sidebar. The phone navigation bar is available throughout the signed-in console.

The local preview is `http://127.0.0.1:3000/mobile` on the computer running Rori. That address will not reach this computer from a phone: localhost always refers to the device opening it. For actual phone use, your operator must provide a reachable HTTPS address, such as a private hosted Rori instance or a protected private-network HTTPS endpoint. Remote hosting is a separate deployment step; this mobile change does not publish the server.

## What you can manage

| Area | Mobile workflow |
| --- | --- |
| Home | Inspect active runs, pending approvals, project totals, saved token usage and estimated cost |
| Projects | See development state, reported deployment state, version, orchestration, cost and website link; open the complete project board for logs, repository, objectives and delivery work |
| Work | Filter tasks and subtasks into planned, in progress, completed and needs attention; inspect the saved brief/result; explicitly confirm launch |
| Approvals | Inspect target, blast radius, exact saved payload and proposal hash; explicitly confirm approval or denial |
| Computers | Check registration, capabilities and last recorded heartbeat; administrators can confirm suspension or reactivation; open jobs and receipts in Computer Agents |
| More | Open every full-console module, including Alien Agents, security, models, budgets, credentials, settings, documentation and organization selection |

Mobile is another client of the existing backend. It does not grant extra authority. Viewer accounts remain read-only; task execution and approval require the current write permission; changing computer status requires administrator permission. The Go API remains the final authority for every request.

Project selection scopes projects, tasks, runs, approvals and saved usage. Computers are an organization-level fleet and explicitly remain unfiltered by project. The mobile work board displays the latest 100 saved work records; use the full inbox to load older records. Token and cost figures describe saved usage, not an independent live billing feed.

Project website and log links also need phone-reachable addresses. A saved `localhost` or `127.0.0.1` link will still point to the phone itself. Keep Radar, Fly-Brain and Telegram as separate applications; configure each project's approved hosted/private address when that application is deployed.

## Create and execute work

1. Choose a project or **All projects**.
2. Select **New work**. Choose a task, subtask, project or supporting input.
3. Define the outcome, measurable success criteria, expected deliverable, context and boundaries.
4. Review and save. Saving alone never starts an agent.
5. In the mobile work board, select **Launch** and inspect the frozen brief. Confirm launch only when ready to incur model costs.
6. Open the mission to inspect specialist work, results and errors. Closing your phone browser detaches; the durable backend continues submitted work.

To cancel active work, select **Cancel run**, then confirm. Cancellation takes effect at a backend checkpoint; an action already executing may finish. Existing results remain available. Global **Stop all runs** has the same existing console behavior and a separate confirmation; it is not an instant operating-system kill switch.

## Approve an action

Open **Approvals**, inspect the payload and target, and choose **Review approval** or **Review denial**. The confirmation shows the exact proposal and its hash. An approval authorizes that saved action only. It may immediately create executable device work.

The mobile controls refuse proposals without an exact payload, record ID or hash. If another operator already acted, the backend rejects or resolves the competing request according to its existing transaction rules. Refresh and inspect the saved result; do not assume a failed network response means the action was never received.

## Install on your home screen

**iPhone or iPad:** open the hosted HTTPS website in Safari, sign in, select Share → Add to Home Screen → Add. Launching the icon opens the mobile workspace.

**Android:** open the hosted HTTPS website in Chrome, sign in, and select Install app or Add to Home screen from the browser menu. If the browser offers an installation prompt, the **Install** button opens it. Otherwise, the button displays these instructions.

Browser names and installation options vary. The manifest, standard/maskable icons and Apple home-screen metadata are included. Zoom remains available, phone safe areas are respected, and controls have touch-sized targets. See the [Next.js PWA guide](https://nextjs.org/docs/app/guides/progressive-web-apps) for the platform installation model.

Installation does not install a computer agent on the phone. Computer agents remain separate registered programs on macOS, Windows or Linux.

## Connectivity, background work and notifications

The control-plane snapshot refreshes every five seconds while the page is visible (backing off to once a minute during an outage); saved work refreshes every ten seconds when visible. Returning to visible work or reconnecting refreshes its records. Phones may suspend background tabs, so these intervals are not background delivery guarantees. Use the last successful check time to assess freshness.

The page shows offline or stale state and disables its mobile mutations until a live snapshot checked within 15 seconds and the browser connection are available. It never substitutes demonstration records. A recent computer heartbeat means contact within two minutes, not proof that a command completed or that all tools work. Deployment states come from saved project records.

This release does not install a service worker, cache private API responses for offline use, queue offline changes, or provide push notifications. Reloading without a connection may not open the app. Background task execution belongs to the backend; reliable unattended execution still depends on the service-lifecycle and hosting gates in the [first deployed release plan](/docs/first-deployed-release).

## Accounts and organizations

Use the same organization sign-in and permissions as desktop. Hosted access uses the configured identity provider; any temporary local password is for development only. Browser authentication uses the existing server-managed session; provider API keys never need to be entered into the phone's mobile workspace.

Select **More**, then the organization selector when your account has multiple memberships. Switching refreshes the server session and reloads records for the new organization. Unsaved forms are not carried into the new organization. A membership without a hosted identity-provider organization cannot be switched through this selector.

## Deployment and acceptance checklist

Before providing mobile access:

- Configure a reachable HTTPS console origin, exact identity callback and allowed origins. Keep the Go API and databases private behind the console/server boundary.
- Validate login, session refresh, logout, MFA and organization switching at the actual hosted address.
- Exercise viewer, operator and administrator roles; two-organization isolation; competing approval decisions; revoked sessions; stale/offline views; task save/launch/cancel; device suspension; and reopening saved results.
- Test installation and portrait/landscape use on physical iOS Safari and Android Chrome devices, including the software keyboard, notch/safe area, accessibility and reduced motion.
- Confirm continuous backend progress while the phone is closed and successful reconnection after API/worker restart.
- Run the agreed release tests and hosting gates. Browser emulation alone is not physical-device or cloud certification.

Native applications, secure push notifications, live SSE delivery, and any carefully designed offline support can follow this first version without replacing its backend or organization model.
