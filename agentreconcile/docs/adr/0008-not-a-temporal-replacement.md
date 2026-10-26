# 0008 — AgentReconcile does not replace Temporal

**Status:** accepted

## Context
Durable-execution engines (Temporal, Restate, AWS Step Functions) make
*workflow code* survive crashes by replaying it deterministically. Their
activities still run with at-least-once semantics: an activity that calls an
external API and times out is retried, and whether that is safe remains the
developer's problem.

## Decision
AgentReconcile focuses on that remaining problem for individual business
actions: identity, evidence, uncertainty and safe recovery. It is called over
HTTP from any runtime: plain agents, LangGraph nodes, Temporal activities, or
cron jobs. It does not schedule workflows, hold workflow state or run user
code.

## Alternatives
- **Build a workflow engine.** A huge scope, already well served by existing
  tools.
- **A Temporal-only library.** Excludes the many agents that don't run on
  Temporal.

## Trade-offs
Users of a workflow engine run two systems. The integration is small: one
activity registers the operation and polls for the result, and the
idempotency key comes from the workflow and step IDs.
