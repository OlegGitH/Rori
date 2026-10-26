# Mock ticket service

The synthetic external provider used by tests, the demo and the examples. It is
part of the main binary:

```sh
AR_DATABASE_URL=… AR_TICKET_TOKEN=<24+ chars> agentreconcile mock-ticket   # listens on 127.0.0.1:8092
```

In the Compose stack it runs as the `ticketlab` service. It stores tickets in
its own `ticketlab` schema, in its own transactions. AgentReconcile reaches it
only over HTTP, exactly as it would reach a real provider.

It serves three providers with different guarantees: `native` (idempotent),
`plain` (lookup plus a request ledger) and `opaque` (no lookup). See
[docs/connectors.md](../../docs/connectors.md#synthetic-ticket-lab) for the
endpoints and fault modes.

[faults.sh](faults.sh) shows each fault mode against a running service.
