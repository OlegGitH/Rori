# 0005 — Leases with fencing; recovered dispatches verify first

**Status:** accepted

## Context
Workers crash, pause (GC, VM migration) and lose network. A lock with expiry
alone is not enough: a paused worker can wake up after its lease expired and
write a stale result over a newer one.

## Decision
- A claim sets `lease_owner`, sets `lease_until` from the database clock, and
  increments a monotonically increasing `fence`.
- Finishing a step re-locks the row and requires the same fence, the same owner
  and an unexpired lease. Otherwise it fails with `ErrStale` and changes
  nothing. Operator actions also increment the fence.
- A row whose lease expired in `DISPATCHING` is claimed for **verification**.
  Its open attempt is marked `abandoned` with transport `ambiguous`. It is
  never re-executed directly.
- The provider timeout must be at most half the lease.

## Alternatives
- **Heartbeat-extended leases.** Useful for long calls, but more moving parts.
  Our calls are bounded by the provider timeout instead.
- **Retrying expired dispatches directly.** This is the classic duplicate bug.

## Trade-offs
After a crash, recovery waits for the lease to expire (15s by default). That
is latency, not incorrectness. Tests drive lease expiry explicitly, both
in-process and with real process crashes.
