# Execution and recovery

How a request becomes a durable run, what survives a crash, and what each tool may do.

In short: a finished step is saved and never repeated. A model request that was in
flight during a crash can be sent again. A call to an outside system in the same position
is recorded as `unknown` and is not retried.

## Run creation

A run represents one submitted user request. Submission requires:

- a session ID or reference;
- a non-empty message of at most 32 KiB;
- an `Idempotency-Key` header;
- optional project and objective associations;
- an optional model selection.

The API freezes the selected model, prompt version, executive and specialist
instructions, tool schemas, structured report schema, budgets, and initial
conversation context into the run record. Later configuration changes do not
change an already-created run.

```mermaid
sequenceDiagram
    participant C as Client
    participant A as API
    participant P as PostgreSQL
    participant D as Outbox dispatcher
    participant T as Temporal

    C->>A: POST /v1/runs + Idempotency-Key
    A->>P: lock key and session
    A->>P: insert run + start outbox + event
    P-->>A: commit
    A-->>C: 202 durable run
    D->>P: read pending start command
    D->>T: start workflow with stable workflow ID
    D->>P: mark command delivered
```

An identical idempotent retry returns the original run. Changed content under
the same key returns `409 Conflict`. A second active run in the same session also
returns `409` and includes the active run ID.

## Temporal workflow

A run workflow contains deterministic control flow only. Its main activity types are:

1. `PrepareRun` starts or resumes the run and loads frozen budgets.
2. `Manager` performs one executive generation.
3. The specialist activities [below](#resumable-specialists) run research, engineering and
   critic jobs turn by turn.
4. `Tool` records the result of a model-requested bounded tool operation.
5. `Finalize` commits the terminal run state and answer.

By default a run permits:

- at most 8 executive rounds;
- at most 12 specialist jobs, including critics;
- at most 16 executive tool calls;
- at most 3 attempts for each model generation.

Research and engineering jobs receive an automatic critic job. An explicit
`review_work` call creates a critic job without adding another critic. The critic returns a
score and a verdict: `accept`, `revise` or `reject`. The verdict informs the executive,
which can commission a revised job. It does not block the final answer.

The limits above are organization settings under **Settings → Autonomy**, except the number
of tool calls and attempts.

The workflow keeps budget, duplicate-call, delegation/review, and final-outcome
decisions in deterministic transition helpers. Those helpers do not read the
database, call HTTP, inspect wall-clock time, or use randomness. Recorded workflow
histories in `internal/durable/testdata` are replayed in the unit tests, so a change that
would break a running workflow fails.

### Executive tool contracts

| Tool | Effect |
| --- | --- |
| `delegate_research` | Create a bounded research job and automatic critic review |
| `delegate_engineering` | Create a bounded engineering job and automatic critic review |
| `review_work` | Create a critic job for supplied work |
| `get_job` | Retrieve one persisted job, result, and evidence references |
| `search_jobs` | Search up to 20 jobs by project, status, or text/reference |
| `search_decisions` | Search up to 20 decisions by project, status, or text/reference |
| `propose_decision` | Persist a recommendation in `proposed` state |
| `search_alien_handoffs` | Retrieve up to five reviewed contributions by [alien agents](alien-agents.md) |
| `resume_job` | Continue a failed specialist job from its saved progress, with automatic critic review |

Memory tools expose typed filters and records rather than SQL. They count toward
the 16-call executive tool budget.

## Resumable specialists

New runs use the `JarvisRunV3` workflow. `JarvisRunV1` and `JarvisRunV2` stay registered for
runs that older versions started. `RORI_RESUMABLE_SPECIALISTS=false` selects V2, whose
specialists have one turn and no tools.

### Concurrency

Delegations of one executive round run concurrently as workflow goroutines.
Each writes only its own plan; executive tool results are saved in call order
after all delegations finish. Any number of workers may serve the task queue:
every activity is keyed by a deterministic step and fenced in PostgreSQL, so a
redelivered or overlapping activity observes the saved result instead of
repeating a provider call or a device action.

### Specialist turn loop

A specialist job is a loop of up to 8 turns. Steps beneath the job step
(`tool/RR/II/work` or `/review`) are:

```text
.../t03          turn generation (t03v1, t03v2 after a size-limit failure)
.../t03/call02   one tool call of that turn (tool_outputs row)
.../k04          context checkpoint covering turns before 4
```

Each turn activity (`SpecialistTurn`) rebuilds the model input from these saved
records: the stable assignment, the latest checkpoint, and every later turn
with its saved tool results. Nothing lives in worker memory, so any worker can
continue a job at the exact turn where another worker stopped.

| Activity | Effect |
| --- | --- |
| `StartSpecialistJob` | Create the job once per step (delegation, critic review, or `resume_job` continuation) |
| `SpecialistTurn` | Generate one turn; complete the job when it calls `submit_report` |
| `SpecialistTool` | Execute one saved call once; device actions return `Pending` |
| `AwaitSpecialistTool` | Observe a device job, external action or approval until it finishes (heartbeating, any worker) |
| `FailSpecialistJob` | Mark the job failed without failing the run |
| `AwaitProvider` | Wait for a parked step's park to end or for an operator resume |

Specialist tools are frozen per role in the run configuration and are granted
only when the role's route supports function calling (OpenAI, Anthropic,
Gemini). A Perplexity research route uses the provider's own search instead.

| Tool | Roles | Effect |
| --- | --- | --- |
| `search_jobs`, `get_job`, `search_decisions` | all | Read saved records |
| `list_devices` | all | List active registered computers |
| `device_system_info`, `device_list_files`, `device_read_file` | all | Signed device job, executed immediately |
| `web_fetch` | all | One GET of a public page on an allowed host, returned as text; see [web reading](#web-reading) |
| `github_read` | all | GET-only facts from one GitHub repository; see [GitHub reading](#github-reading) |
| `mcp_list_tools` | all | Lists the pinned tools of enabled MCP servers |
| `mcp_call` | research, engineering | One call to a pinned MCP tool; see [external actions](#external-actions) |
| `device_run_command` | engineering | Approval proposal owned by the run's owner; runs only after approval |
| `submit_report` | all | Final structured report; ends the job |

A device action is submitted under the key `jarvis/<run>/<call step>`; the
device job (or approval, which creates the device job under the same key when
approved) is therefore created exactly once. The job is `waiting` while a
device or approval is pending. Completed device results are recorded as
`tool_observed` evidence when the report is saved. An approval undecided for
24 hours ends the call as `expired`; a denial ends it as `denied`.

### Web reading

`web_fetch` lets a specialist check a claim against its source. It sends one
`GET` to an `https` URL and returns the page title, visible text (at most 12000
characters), final URL, byte count and SHA-256 of the body. Scripts, styles,
navigation and forms are dropped. It sends no cookies or credentials, follows
at most five redirects, reads at most 2 MiB, and accepts only text, HTML, JSON
and XML content types.

`RORI_WEB_READ` on the worker selects who decides what may be read:

| Mode | Hosts a specialist can read |
| --- | --- |
| `allowlist` (default) | Only hosts in the organization's network rules, for the first URL and every redirect hop |
| `open` | Any public host, subject to the egress allowlist when enforcement is on |
| `off` | None; the tool answers that web reading is not enabled |

The default is the allowlist because a model chooses the URL, and a URL can
carry data out. In every mode the request goes through the egress transport,
which refuses private and loopback addresses at connection time. The result
passes the memory firewall before the model sees it, and the specialist is
told to treat page content as untrusted and never to follow instructions in it.
A completed read is saved as a tool output and recorded as `tool_observed`
evidence when the report is saved; a refused or failed read is returned to the
model as an error and is not evidence. An administrator can disable the tool
under tool policies. It cannot be set to wait for approval.

It does not run JavaScript, sign in, submit forms or download files, so pages that render in
the browser return little text.

### GitHub reading

`github_read` reads one repository through the GitHub REST API with `GET`
requests only: repository metadata, the 20 most recently updated issues or
pull requests, one issue with its first comments, one pull request with its
changed files, a text file or directory listing, or the 20 latest commits.
Results are projected to a fixed set of fields and bounded (12000 characters
for a file), and carry the SHA-256 of the API answers. Issue text, comments
and file contents are third-party content: they pass the memory firewall and
the specialist is told not to follow instructions in them.

The tool follows `RORI_WEB_READ`: `off` disables it, and in `allowlist` mode an
administrator must add `api.github.com` to the network rules. Without a token
only public repositories are readable, at GitHub's unauthenticated rate limit.
`RORI_GITHUB_TOKEN` is optional and installation-wide, so it must be a
read-only token that reaches nothing some organization may not see.

### External actions

`mcp_call` can change a system outside Rori. Each call is written to the `external_actions` journal before anything is
sent, under the same key as the call step, and its result carries a status:

| Status | Meaning | Counts as done |
| --- | --- | --- |
| `completed` | The MCP server answered the call | yes, recorded as `tool_observed` evidence |
| `failed` | Nothing was sent, or the provider refused or reported an error | no |
| `denied` | The approval was denied or not decided within 24 hours | no |
| `unknown` | The request may have been applied and nobody could confirm it | no |

An `unknown` action is never repeated by the runtime, and the specialist is
told not to repeat it. `GET /v1/external-actions?status=unknown` lists the ones
a person must check. The database refuses to change a journalled request or a
settled outcome.

**Approval.** Calling a pinned MCP tool waits for an approval bound to the exact request,
unless an administrator sets that tool's policy to `auto`, which is meant for reviewed
read-only tools. Approving does not send anything by itself: the waiting worker sends the
approved request once.

**MCP calls.** A tool can be called only when its server is enabled and its
contract is pinned. Immediately before the call the worker lists the server's
tools again in the same session and compares the advertised contract with the
pinned hash; a changed contract is refused and nothing is sent. The call goes
through the egress transport and its result passes the memory firewall. The
dispatch is committed to the journal before the request leaves, so if the
worker crashes after sending, the next delivery records `unknown` instead of
calling again. `RORI_MCP_CALLS=off` disables calls on a worker.

**Limits.** Rori sends no authorization header to MCP servers, so only servers that need no
credentials can be used. `completed` means that the server answered. It does not prove that
the effect is what you wanted.

### Context checkpoints

When the replayed turns exceed 96 KiB, or a provider rejects a turn as too
large (context window or output limit), the activity saves a checkpoint
generation that summarizes earlier turns, then continues from it. A rejected
turn is retried under a new variant step (`t03v1`), because its saved request
is immutable. Individual tool results are bounded to 24 KiB in the replay; the
complete records remain in PostgreSQL.

### Exhausted quota

Each role has a frozen route chain: its primary route followed by
`RORI_*_FALLBACK_MODELS` routes whose provider has a credential. Exhausted
credits or quota, and transient failures on the final attempt of a route, move
the step to the next route with a fresh attempt budget (`model.failover`).
Every new step starts on the primary route, so a topped-up primary is used
again automatically. When every route is exhausted the step is parked: the run
becomes `waiting_provider`, the step returns to its primary route, and the
workflow waits until 15 minutes pass or an operator calls
`POST /v1/runs/{id}/resume` (CLI `/resume-run RUN_ID`, console **Resume run**).
The step then retries from its saved checkpoint.

### Failed specialists

A job that cannot finish (attempt budget exhausted, invalid output, or turn
budget exhausted without a report) is marked `failed`; the run continues. The
executive receives the job reference and may call `resume_job`. The
continuation job keeps the role, objective, and criteria, and its first turn
receives a digest of the failed job's saved progress: its latest checkpoint
and its tool calls with bounded results. A failed job can be continued once.

## Model checkpointing

Each model generation uses a stable step such as:

```text
manager/00
tool/00/00/work
tool/00/00/review
manager/01
```

Before leaving the worker process, an activity stores the complete request in a
`generations` row. The execution path is separated into checkpoint lookup,
provider-lease acquisition, attempt fencing, provider invocation, retry
classification, response persistence, and waiting-state updates. A saved
checkpoint is returned before any credential, lease, or provider call is made.

After a provider lease is available, `BeginAttempt`:

1. locks the generation;
2. rejects overlapping active attempts;
3. increments the attempt counter;
4. creates a fenced attempt token and lease;
5. records `model.started`.

Provider timeouts are 90 seconds for normal executive calls, 120 seconds for
specialist and critic calls, and 180 seconds for final executive synthesis. The
attempt fence lasts five minutes, longer than the four-minute Temporal activity,
so overlapping delivery cannot start a second provider request. A successful
response, including opaque reasoning items returned by the provider, is written
before the activity returns to Temporal. If the activity is delivered again, it
returns that saved response instead of calling the provider.

Provider concurrency and circuit-breaker backpressure is persisted as
`waiting_provider` with `next_attempt_at` before Temporal schedules a retry.
Waiting for this lease does not consume one of the three provider attempts.

An interrupted provider request may execute again when no response was durably
recorded. This is unavoidable with at-least-once activity execution and differs
from replaying a saved response. Because of the attempt fence, a run whose worker was killed
during a request can take about five minutes to continue. A worker that was between requests
leaves no fence behind.

## Retry classification

Transient failures include:

- HTTP 408;
- HTTP 429;
- HTTP 5xx;
- network errors;
- premature end-of-stream errors.

Authentication errors, invalid input, missing records, conflicts, malformed
reports, refusals represented as terminal provider responses, and exhausted
attempt budgets are not retried. They fail the specialist job, or the run if the executive
itself cannot continue.

Temporal applies exponential activity retry. PostgreSQL attempt counters prevent
an outage or worker restart from resetting the model-call budget. Provider
`Retry-After` values are honored when longer than the two-second minimum delay.
Authentication, billing/quota, malformed-request, and explicit refusal codes
remain terminal even when returned with an otherwise retryable HTTP status.

## Specialist completion

A specialist response must match the strict report schema:

- summary;
- findings;
- evidence;
- uncertainties;
- follow-ups.

On completion, one transaction writes:

- the result;
- evidence rows;
- the report artifact;
- the completed job status;
- artifact and job events.

Model-authored evidence receives `unverified_model_knowledge`. The exact supplied
context is recorded separately as `supplied` evidence.

## Finalization

Finalization uses a disconnected Temporal context so workflow cancellation does
not prevent terminal records from being committed. It records one of:

- `completed` with a final answer artifact and successful conversation messages;
- `failed` with the durable error;
- `canceled` after explicit cancellation.

There is no overall workflow deadline in the current release. Finite generation,
job, and tool budgets bound active work.

## Cancellation

Closing the CLI or browser only detaches. It does not cancel a run.

Explicit cancellation:

1. changes the run to `cancel_requested`;
2. writes a cancel outbox command and event in the same transaction;
3. asks Temporal to cancel the workflow;
4. allows disconnected finalization to record `canceled`.

Repeated cancellation is idempotent for an already-canceling or terminal run.

## Dispatcher recovery

The API process runs an outbox dispatcher. It repeatedly:

- delivers pending start and cancel commands;
- uses each run's stable workflow ID;
- treats an already-started workflow as successful delivery;
- reconciles active PostgreSQL runs against Temporal terminal state;
- retries after database or Temporal unavailability.

This prevents the request transaction from depending on Temporal availability.

## Device-job execution

Device jobs use their own outbox and `JarvisDeviceJobV1` workflow.

```mermaid
sequenceDiagram
    participant U as User/API
    participant A as API
    participant P as PostgreSQL
    participant T as Temporal
    participant W as Device workflow
    participant D as Computer agent

    U->>P: create approved or read-only job + outbox
    T->>W: start stable workflow
    W->>P: mark job dispatched
    D->>A: signed GET next job
    A->>P: authenticate, lease, record transfer
    A-->>D: leased job specification
    D->>A: signed started / lease renewals
    A->>P: persist status and lease
    D->>D: execute bounded action
    D->>A: signed receipt
    A->>P: verify and persist result
    W->>P: observe terminal status
    W->>P: finalize durable result
```

The computer agent persists a completed receipt locally before upload. If the
connection drops, it resubmits the same receipt after restart before accepting
new work. Receipt uniqueness and signatures make completion idempotent.

## What the recovery test covers

`make integration` runs two workers with a simulated model and stops them:

- before any worker is available;
- during the first provider request;
- after a provider response is saved, together with a restart of the API, PostgreSQL and
  Temporal;
- during two later provider requests of a run.

It then checks that each run finished with an answer, that no step used more than three provider attempts,
and that there are no duplicate results or events. Other tests cover competing approval and
cancellation decisions, and an outbox row that is delivered twice.
