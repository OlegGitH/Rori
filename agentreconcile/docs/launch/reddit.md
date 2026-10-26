# Reddit drafts

## r/golang

**Title:** AgentReconcile: fenced leases, SKIP LOCKED and a pure decision function to stop AI agents duplicating API actions

I built a Go service for a narrow problem: an agent's API call times out, and
nobody knows whether the effect happened. Go-specific details some of you
might find interesting:

- Work claiming uses `FOR UPDATE SKIP LOCKED` plus a lease and a fencing counter
  that is checked on every write. No PostgreSQL transaction spans provider I/O.
- Transparent `net/http` replays are disabled (`req.GetBody = nil`), and
  `httptrace.GotConn` is used to prove that a request never left the process.
  That is the only transport error treated as safe to retry.
- The reconciliation decision is a pure function, tested as a table of
  rules (stale evidence, an incomplete lookup, a fingerprint mismatch,
  contradiction, and so on).
- Process-crash tests build the binary, `os.Exit` at named boundaries, restart,
  and assert the provider's real side-effect count. The suite runs under
  `-race`.

Stack: net/http, pgx, goose, slog, OpenTelemetry. Feedback on the concurrency
model is very welcome (docs/architecture.md).

## r/LocalLLaMA / r/AI_Agents

**Title:** Stop your agents from double-creating tickets when tool calls time out

If your agent's tool call times out, retrying can duplicate the action, and
reporting failure can be wrong. AgentReconcile is a small self-hosted service
(Go + Postgres, no LLM needed) that your agent registers actions with. It
verifies with the target system what actually happened and retries only when
that is provably safe. When it can't tell, it says "unknown" and asks a human
instead of guessing. It has Python and Go examples, and the demo runs with
`make demo`. All results so far are from a synthetic test provider, so I'm
looking for people who want to try it against real APIs.
