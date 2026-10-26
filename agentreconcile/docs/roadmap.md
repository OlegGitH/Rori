# Roadmap

Ordered by how much each item reduces unresolved business operations and
investigation effort. Nothing here is committed to a date.

## Next (open-source core)
- Run the GitHub connector against a sandbox repository and publish the
  results; add a second real connector whose provider has native idempotency
  keys (for example a payments sandbox), to show the other side of ADR 0009.
- Generic operation types: adapter-defined payload schemas instead of the fixed
  `ticket.create` shape.
- Provider-side attempt fencing for connectors that support it: revoke an
  attempt ID so a late delivery is rejected. This turns "crash before dispatch"
  from manual review into proven non-application.
- Heartbeat-extended leases for long provider calls.
- A TypeScript client and an OpenAPI document generated from the handlers.
- Load testing and published laboratory throughput numbers, clearly labelled
  as laboratory measurements.

## Later (operator experience)
- Human approval inbox and evidence viewer (no dashboard is planned until the
  backend items above are done).
- Per-user approver identity (OIDC) instead of scope-only approval.
- Alerting templates for manual-review SLAs and ambiguity rates.
- Optional AI assistance that *explains* evidence and drafts investigation
  notes, never deciding outcomes or bypassing approval.

## Commercial ideas (not part of the open-source core)
Multi-organization management, hosted reconciliation workers, recovery policy
templates, compliance and audit exports, SLA reports, enterprise SSO, and
self-hosted enterprise support. The open-source core must stay fully useful on
its own.
