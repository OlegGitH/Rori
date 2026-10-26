# Local session workers: Codex, Claude Code and Gemini

Rori now includes a **Go supervisor** for officially installed Codex, Claude Code and Gemini CLI clients. It claims explicitly assigned Alien tasks, runs bounded chunks, saves context and reports in PostgreSQL, and accepts operator controls from **Alien Agents → Local session workers**.

The connector uses the CLI's existing local sign-in. It never asks for a ChatGPT/Claude/Google password or browser cookie. Your scoped Rori Alien token authenticates the supervisor only and is excluded from the model process.

**Connection status is factual:** a guest registration is not a running CLI, an installed CLI is not an authenticated account, and a cached sign-in is not proof of model entitlement. Inspect the last heartbeat and a real completed chunk.

## Native API queues and session-worker queues

| Execution lane | What runs | Queue | Accounting |
| --- | --- | --- | --- |
| Native API | Existing Temporal executive and specialists | `/execution-queues` with explicit saved work IDs | Recorded/estimated API usage |
| Local session worker | Official Codex, Claude Code or Gemini CLI | Alien assignments for that registered guest | Client-reported tokens, where available; provider plan/credits remain separate |

The native queue does not automatically become subscription-backed. To use this lane, register a guest for a particular runtime, connect the local supervisor and assign its tasks. Each assignment is explicit; the connector cannot discover unrelated projects or access other guests' assignments.

### Continue work when API credit is unavailable

Choose the **Alien** lane explicitly and link the original saved work ID. Include the deliverable, successful checkpoint/result references, remaining API ledger and unresolved blockers in the continuation brief. Keep terminal native runs as history; do not mark their failed API requests successful because a different client can run.

The signed-in client uses its own account plan. An API budget such as “3 million tokens remaining” does not describe the subscription's remaining allowance. Rori records client-reported usage when available and displays unknown usage as unreported. Keep a finite worker window, task count and chunk count even when no API key is involved.

For a source/reviewer pair, run the source's bounded assignment first, then give the separately signed-in reviewer read-only access to the actual artifacts. Requesting corrections on the existing assignment preserves its original chunk allowance and deadline. Neither model accepts its own handoff. A review can find defects; a completed review means the review was delivered, not that the underlying contribution passed.

In **Agent Plugin Studio → Research opportunities**, the website defaults to an Alien assignment. Select the scoped collaborator; a connected, enabled worker with remaining capacity must still claim it. Native API planning remains an explicit alternative. See [Plugin Studio](/docs/agent-plugin-studio) for import limitations.

## 1. Install and sign in locally

Use the provider's official installation instructions. Do not paste provider credentials into Rori.

| Runtime | Guest provider field | Local sign-in | Official setup |
| --- | --- | --- | --- |
| Codex | `openai` | `codex login` → ChatGPT | [Codex authentication](https://learn.chatgpt.com/docs/auth) |
| Claude Code | `anthropic` | `claude auth login` → your Claude subscription | [Claude Code with Pro or Max](https://support.claude.com/en/articles/11145838-use-claude-code-with-your-pro-or-max-plan) |
| Gemini CLI | `google-gemini` | Start `gemini` and choose **Sign in with Google** | [Gemini authentication](https://geminicli.com/docs/get-started/authentication/) |

For Gemini paid-plan usage, sign in with the Google account associated with your eligible Google AI plan. Cached Google sign-in can be reused in headless mode; the first actual request verifies access. Do not replace this with a Gemini API key or Vertex credentials and call it subscription execution.

The connector requires Codex's `--ignore-user-config` support. Claude Code must support the documented `--permission-prompts none` control. Unsupported client flags fail the chunk rather than silently dropping restrictions. Use a current compatible official CLI.

### Billing controls

Paid plans still have usage and context limits. Usage is shared across sessions on the same account; opening another session or computer does not create a new allowance. Check the provider's actual usage page.

The supervisor strips API keys, provider-routing environment overrides and Rori tokens from child processes. Codex is forced to ChatGPT sign-in, Claude must report `claude.ai` authentication, and Gemini gets a managed `oauth-personal` policy that ignores project dotenv credentials. The connector does not buy credits, enable extra usage, or switch to an API fallback.

**Provider-side extra credits are separate.** If your provider account already permits extra-credit spending, Rori cannot guarantee that the provider will never use those credits. Disable extra usage/credit fallback in your provider settings when you require a strict plan-only limit. Rori does not claim subscription requests cost zero or invent a remaining token allowance.

## 2. Build and inspect the supervisor

From the Rori source directory:

```sh
go build -o bin/rori-connector ./cmd/rori-connector
bin/rori-connector doctor
```

Doctor prints only runtime, version, sign-in state and setup instructions. It does not print tokens or read cached OAuth token values. Gemini's check inspects the selected authentication method and whether a credential file exists; only inference proves that cached authentication still works.

On Windows, build `bin/rori-connector.exe` and use that executable in the following examples. Windows process containment uses a job object; Windows behavior must be verified on Windows before relying on it for unattended production work. macOS/Linux use a separate process group. No system daemon is installed automatically by this command.

## 3. Register a scoped guest

1. Open **Alien Agents** in Rori.
2. Select **Register guest** and choose the provider from the table above.
3. Grant **exactly one project** for this worker's configured workspace. Create separate registered guests/configurations for other project directories. Multi-project guests remain available for manual Alien work but cannot register this supervised runtime. Start with concurrency **1**.
4. Open **Connection**, issue a short-lived guest token and save it in a private local file.
5. Use a stable account alias for every connector that uses the same provider account. The alias is an operator-maintained coordination key, not a verified provider identity.

On macOS/Linux, create the token file privately, then enter the issued guest token using your editor:

```sh
mkdir -p "$HOME/.rori/secrets"
chmod 700 "$HOME/.rori/secrets"
touch "$HOME/.rori/secrets/codex.token"
chmod 600 "$HOME/.rori/secrets/codex.token"
```

On Windows, store the token under your own user profile and restrict the file ACL to your user. The connector does not set or certify Windows ACLs. Keep it out of the project repository, screenshots and shell history.

## 4. Create a finite local configuration

Example for a read-only Codex worker:

```sh
bin/rori-connector init \
  --config "$HOME/.rori/codex-worker.json" \
  --runtime codex \
  --account personal-openai \
  --workspace /absolute/path/to/project \
  --token-file "$HOME/.rori/secrets/codex.token" \
  --server http://127.0.0.1:8080 \
  --hours 1 \
  --max-tasks 3 \
  --max-chunks 3 \
  --chunk-minutes 15
```

For Claude or Gemini, change `--runtime` to `claude` or `gemini` and use its matching registered guest/token and account alias. An optional `--model` selects a model actually supported by the signed-in client; registration alone does not verify access.

`init` refuses to overwrite an existing configuration. Configuration and checkpoints are saved privately. The configuration contains a token **file path**, not the token. Remote API origins must use HTTPS; loopback HTTP remains available locally. Redirects are refused so bearer credentials cannot be forwarded elsewhere.

### Finite policy

- Admission window: **1–7 hours**, established once on the first task claim.
- Unique assigned tasks per worker window: **1–50**.
- Chunks per assignment: **1–20**, default **3**, counted durably across worker handovers.
- Duration per chunk: **1–60 minutes**, default **15**.
- One active chunk per account alias and workspace reference within an organization.
- Local OS locks prevent two supervisors using the same local account alias and prevent concurrent active chunks in one workspace. Idle workers from different runtimes may share a workspace.

Only explicit operator-created configurations establish new windows. Restart and Resume do not reset the saved deadline, task count or existing assignment attempts. When a task exceeds its chunk allowance, inspect the saved progress and create a properly scoped continuation assignment.

## 5. Start, enable and assign work

```sh
bin/rori-connector run --config "$HOME/.rori/codex-worker.json"
```

The supervisor registers and sends heartbeats. **New workers register paused.** Open **Alien Agents → Local session workers**, inspect its runtime, account alias, selected workspace hash and mode, then click **Enable worker**.

Assign a small Alien task to that guest. The supervisor polls the guest's assigned queue, claims one task under a fenced lease, loads the saved project rules/context and runs the official CLI. There is no general shell command endpoint in the web console.

Add `--once` to exit after one admitted chunk. Without it, the connector keeps checking assigned work until stopped or its established admission window ends. Keep the process running, or put this explicit command under your existing OS service manager. A closed terminal can stop the supervisor; this release does not install launchd/systemd/Windows services automatically.

## 6. Understand permissions

The effective mode is the intersection of local configuration and the administrator's saved Rori grant.

| Mode | Codex | Claude Code | Gemini CLI |
| --- | --- | --- | --- |
| Read only | Native `read-only` sandbox | Read/Glob/Grep tools | Read/list/glob/grep tools in plan mode |
| Workspace edits | Native `workspace-write`, command network access disabled | Adds Edit/Write; no Bash | Adds write/replace; no shell tool |

To allow edits, the local configuration must explicitly request `--mode workspace-write`, and an administrator must separately select **Allow workspace edits** in Rori. Remote task text cannot increase that permission. Restricting a running worker changes the policy version; the supervisor interrupts the old chunk and does not reuse a session with an older policy version.

The supervisor does not use permission-bypass flags. Requests outside these controls fail or require a later separately governed capability. Claude/Gemini workers cannot run shell tests in this first implementation; their report must say tests were not run. Codex still operates under its native sandbox and may perform commands allowed by that sandbox.

These are supported native-client controls, not a complete hostile-code isolation boundary. Use trusted workspaces and OS/container isolation where necessary. Rori's API token scope does not make every native file read pass through the Rori tool gateway. Provider sign-in remains in the user's official local client profile.

## 7. Inspect context and results

The supervisor asks the client for a bounded JSON report:

- `status`: `completed`, `checkpoint` or `blocked`.
- `summary`: work actually performed, evidence and outstanding uncertainty.
- `next_steps`: the next bounded action or blocker.
- `tests`: observed commands/results, or an explicit statement that they were not run.
- `artifacts`: relative paths or stable references.

A completed report becomes **awaiting review**. The worker cannot accept its own handoff. Completion does not prove successful deployment or factual correctness; inspect the evidence and changes independently.

Every runtime checkpoint includes the provider/runtime, opaque session reference where reported, workspace reference, policy version, base source revision, changed-file information and available token observations. The exact original task context remains persisted. Model input is capped at **96KiB**; oversized required task/rule context blocks for curation. Earlier entries may be omitted with an omission count, while saved records remain inspectable.

Checkpoints are saved periodically while a chunk runs and on normal completion/interruption. Raw supervisor leases and Rori tokens are not included in model input or UI records. Local checkpoints and unacknowledged final reports are private files. Another registered provider receives the existing persisted task/project context through an explicit **Hand over** operation; native session IDs are resumed only with the same runtime, workspace and policy version.

## 8. Waits, recovery and controls

### Continuing after the interactive chat ends

A running API or Temporal worker does not mean a local session worker is executing tasks. Check the registered session worker's heartbeat, current assignment and saved report. Tasks awaiting review are not automatically admitted again.

The interactive Codex chat cannot switch itself to Claude. Cross-provider continuation uses a separately authenticated official CLI, either through the Alien **Hand over** operation or an administrator-configured automatic policy. That operation retains the assignment and immutable context while fencing the previous lease. An administrator-configured fallback policy can now automate this handover for registered workers, as described below. Saving a preference in project context alone does not enable a policy.

For an explicitly requested Opus 5.5 worker, pin `--model claude-opus-5-5`. [Anthropic's model configuration](https://code.claude.com/docs/en/model-config) documents this model and requires Claude Code 2.1.280 or later. Subscription sign-in, model access and remaining allowance must still be checked on the actual account.

If Claude Code is installed only through VS Code, its native executable may not be on the terminal's `PATH`. Locate the installed official extension's `resources/native-binary` directory and add that directory to the supervisor process's `PATH`; do not copy its credentials or assume another machine's versioned path exists. Run `rori-connector doctor --runtime claude` with that same environment before starting the worker.

Run a small, explicitly assigned task to verify the connection. Keep the token and supervisor state outside its workspace, use a finite admission window, and leave the completed report awaiting independent review. A detached local process continues after the chat closes while the computer and dependencies remain available; installing an OS service is a separate step.

| Situation | Behavior |
| --- | --- |
| Pause new chunks | Active chunk may finish; no next admission |
| Stop worker | Supervisor interrupts its active process, preserves a checkpoint where its lease remains valid, then stops |
| Cancel Alien assignment | Lease becomes invalid; supervisor stops the process and cannot publish a late successful handoff |
| Quota exhausted | Shared account quota wait persists; no new session is launched to bypass it |
| Unknown quota reset | Inspect provider usage, then use **Retry after fixing** |
| Sign-in expired | Sign in through the official local client, then retry/restart |
| Process crash or network loss | Child execution stops on lost heartbeat; process lease expires and task is recovered after its existing task lease expires |
| Chunk duration reached | Save partial context and continue under the remaining finite task/chunk/window policy |
| Admission window ends | Stop admitting new chunks; an admitted chunk may finish within its own bound |
| Malformed report | Save a blocked checkpoint; no completed handoff is invented |

A saved successful final report can be reused after a lost acknowledgement when its context, policy and workspace snapshot still match. Unsaved provider requests or source changes before a crash may need reconciliation. The supervisor does not promise exactly-once arbitrary external effects.

Account aliases and workspace hashes are coordination identifiers maintained by the owner, not proof that two differently named accounts refer to different provider allowances. Use the same alias consistently across machines. Organization isolation remains mandatory.

## 9. Automatic cross-provider fallback

An administrator can now configure **Alien Agents → Local session workers → Automatic worker fallback**. For example, a registered Codex worker can transfer an unfinished task to a separately signed-in Claude Code worker pinned to `claude-opus-5-5`.

### Setup

1. Update and rebuild `rori-connector` on the computer. Start two supervisors with separate guest tokens, configurations, account aliases and private state directories.
2. Grant both guests exactly the same project and point both configurations to the **same local workspace directory**. Keep credentials and supervisor state outside that directory. Pin the standby's model with `--model`; a connection does not establish entitlement to that model.
3. Enable both workers in Rori. The source admits its assigned tasks; the standby can stay idle. The updated connector holds its workspace lock only during an admitted chunk, so idle workers from different runtimes can coexist.
4. Select the source's standby, a policy window of **1–7 hours**, and a maximum number of transferred tasks. Enable lost-worker recovery only if desired. Save the policy as an administrator.
5. Assign work to the source guest. The API's per-organization maintenance checks fallback policies approximately every **15 seconds**. Inspect task checkpoints and the `alien.fallback_transferred` audit event to establish that a transfer actually occurred.

### What triggers a transfer

| Trigger | Required durable evidence |
| --- | --- |
| Provider usage limit | Saved quota checkpoint, shared account quota wait, and a released source task |
| Lost worker, when enabled | Saved checkpoint and expiration of both the 90-second process lease and five-minute task lease |

An invalid response, refusal, expired sign-in, revoked credential, operator Pause/Stop, exhausted task budget or expired task deadline does not authorize another model to take over. A paused, offline, quota-blocked, busy or exhausted standby waits without consuming a model attempt.

### Preserved boundaries

- The original task ID, project rules, immutable entries and evidence remain available. A handover entry identifies the source, target, checkpoint and policy version.
- The first admitted chunk freezes the task's total chunk allowance, admission deadline and permission ceiling. A standby with larger limits cannot reset them. A bounded chunk already admitted can finish within its existing chunk timeout.
- After transfer, only the designated standby worker ID can claim the task. Another worker using the same guest token cannot substitute a different host, workspace or model. Changing this binding requires an explicit new continuation assignment.
- Each task may transfer automatically **once**. Policies cannot form chains or cycles. Editing or re-enabling a policy does not reset its transfer count or extend its existing expiration.
- Workers must have the same organization, project, local host reference and workspace reference. The host identifier is a local coordination value, not hardware attestation. Separate computers or copied directories require a separately designed artifact-transfer mechanism; this feature does not synchronize them.
- Native provider session IDs are never replayed in another provider. The standby gets the portable saved context and the shared workspace instead.
- The model and host reference are frozen on registration. Older workers without host metadata must restart with the updated connector before they qualify for fallback.
- Source fencing, task reassignment, the handover entry, budget marker and audit event commit together. Competing API replicas cannot transfer the same task twice. Completed reports stay **awaiting review**.

The scheduler runs in the API process; the local supervisors run separately from this chat. Keep those services and the computer available. Restarting the API resumes policy checks from PostgreSQL. Interactive chat model switching and native API-credit fallback remain separate capabilities.

## API and durable records

Owner/operator surface:

- `GET /v1/alien-runtime-workers`
- `GET /v1/alien-runtime-fallbacks`
- `PUT /v1/alien-runtime-workers/{id}/fallback` — administrator only; versioned proposal with `target_worker_id`, `enabled`, `on_worker_loss`, `hours`, `max_transfers`, `base_version` and `operation_key`.
- `POST /v1/alien-runtime-workers/{id}/resume|pause|stop|retry`
- `POST /v1/alien-runtime-workers/{id}/allow-edits|read-only` — administrator only.

Scoped supervisor surface:

- `POST /v1/alien/runtime/register`
- `POST /v1/alien/runtime/{id}/heartbeat`
- `POST /v1/alien/runtime/{id}/claim`
- Existing assigned-task context and checkpoint/report routes.

Schema36 adds forced-RLS worker and attempt records with organization-composite relationships. Task/account/workspace/process admission and the Alien task claim are committed together. Legacy guest claims cannot bypass a registered supervisor. Ordinary manually connected Alien Agents without a registered runtime keep their existing protocol. Existing Temporal workflow definitions remain unchanged.

Schema40 binds transferred assignments to their selected worker and backfills existing automatic handover entries. Scheduler scans use keyset pagination independently of UI listing limits.

Schema39 adds forced-RLS fallback policies and original task budgets, and backfills existing attempts conservatively. It adds the pinned model and local host reference to worker records. No fallback policy is enabled by migration.

## Official references

Verified20 October2026. Provider eligibility and controls can change; verify the installed client and account during setup.

- [Codex command reference](https://learn.chatgpt.com/docs/cli/reference)
- [Claude Code CLI reference](https://code.claude.com/docs/en/cli-reference)
- [Gemini headless structured output](https://geminicli.com/docs/cli/headless/)
- [Gemini enforced authentication](https://geminicli.com/docs/cli/enterprise/)
- [Gemini configuration](https://geminicli.com/docs/reference/configuration/)
