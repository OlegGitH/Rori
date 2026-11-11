# HTTP API (v1)

Base URL in the local stack: `http://127.0.0.1:8091`. All request and response
bodies are JSON. Every endpoint except `/healthz` and `/readyz` needs
`Authorization: Bearer <token>`.

## Authentication and scopes

Credentials are configured as SHA-256 hashes in `AR_CREDENTIALS_JSON`. The raw
tokens are never stored by the server.

```json
[{"tenant_id":"acme","name":"support-agent","token_sha256":"<hex>","scopes":["read","write"]},
 {"tenant_id":"acme","name":"oncall-operator","token_sha256":"<hex>","scopes":["read","approve","metrics"]}]
```

| Scope | Grants |
|---|---|
| `read` | `GET /v1/operations…` |
| `write` | register, reconcile, cancel |
| `approve` | `POST /v1/operations/{id}/approve` |
| `metrics` | `GET /metrics` |

A credential belongs to one tenant. Operations of other tenants respond `404`,
indistinguishable from nonexistent ones. Audit events name the actor by the
credential's `name`, or `credential:<first 8 hex chars of its hash>`.

## Endpoints

| Method and path | Scope | Success | Description |
|---|---|---|---|
| `POST /v1/operations` | write | `202` + `Location` | Register a logical operation. Registration is not execution. |
| `GET /v1/operations[?state=STATE]` | read | `200` | The newest 100 operations, optionally filtered by state |
| `GET /v1/operations/{id}` | read | `200` | Operation state |
| `GET /v1/operations/{id}/attempts` | read | `200` | Execution attempts |
| `GET /v1/operations/{id}/observations` | read | `200` | Verification evidence |
| `GET /v1/operations/{id}/decisions` | read | `200` | Reconciliation decisions with reasons |
| `GET /v1/operations/{id}/events` | read | `200` | Append-only audit events |
| `POST /v1/operations/{id}/reconcile` | write | `202` | Verify now (read-only; never dispatches by itself) |
| `POST /v1/operations/{id}/cancel` | write | `202` | Stop future dispatch |
| `POST /v1/operations/{id}/approve` | approve | `202` | Operator decision on a `MANUAL_REVIEW` operation |
| `GET /healthz` | — | `200` | Liveness |
| `GET /readyz` | — | `200` / `503` | Database reachable and schema at the embedded migration version |
| `GET /metrics` | metrics | `200` | Prometheus exposition |

## Register an operation

```http
POST /v1/operations
Content-Type: application/json

{
  "workflow_id": "support-agent",
  "idempotency_key": "run-42-create-ticket",
  "provider": "plain",
  "operation_type": "ticket.create",
  "correlation_id": "run-42",
  "payload": {
    "customer_reference": "104",
    "title": "Failed payment",
    "body": "Customer 104 reports a failed payment."
  },
  "deadline": "2026-10-25T12:00:00Z",
  "verification_policy": {"max_attempts": 3, "max_checks": 6}
}
```

| Field | Rules |
|---|---|
| `tenant_id` | optional; if present it must equal the credential's tenant (otherwise `404`) |
| `workflow_id`, `idempotency_key`, `provider`, `correlation_id` | `^[A-Za-z0-9_.:-]{1,128}$` (`correlation_id` optional) |
| `provider` | one of the configured providers (`native`, `plain`, `opaque`, `github`, `stripe`) |
| `operation_type` | `ticket.create`, or `refund.create` (provider `stripe` only). A type the provider does not accept is rejected with `400` |
| `payload` for `ticket.create` | `title` 1–512 bytes; `body` ≤ 16000 bytes; `customer_reference` 1–128 bytes; no refund fields |
| `payload` for `refund.create` | `payment_intent` matching `^pi_[A-Za-z0-9]{1,120}$`; `amount` 1–99999999 in the currency's smallest unit; optional `reason` of `duplicate`, `fraudulent` or `requested_by_customer`; no ticket fields |
| `deadline` | RFC 3339, in the future, at most 24h ahead; default 30 minutes |
| `verification_policy.max_attempts` | 1–3, default 3 |
| `verification_policy.max_checks` | 1–20, default 6 |

Unknown fields, trailing data after the JSON object, and bodies over 32 KiB are
rejected with `400`. Provider destinations cannot be supplied in a request;
they come only from server configuration.

Response (`202 Accepted`):

```json
{
  "id": "4f21a6c3-0538-4f29-8358-36f2dfc27b59",
  "tenant_id": "acme",
  "request": { "...": "normalized request as stored" },
  "request_fingerprint": "9c1e…",
  "state": "READY",
  "attempts": 0,
  "verification_calls": 0,
  "version": 1,
  "deadline": "2026-10-25T12:00:00Z",
  "created_at": "…", "updated_at": "…",
  "cancel_requested": false,
  "recheck_only": false,
  "additional_read_checks": 0
}
```

### Idempotency behaviour

- The identity is `(tenant_id, idempotency_key)`, enforced by a unique
  constraint.
- `request_fingerprint` is the SHA-256 of the normalized request, including
  the key, workflow, provider, payload, policy, deadline and correlation ID.
- Same key and same fingerprint: the existing operation is returned (`202`),
  whatever its current state. No new work is created.
- Same key, different fingerprint: `409` (`idempotency key belongs to a
  different request`).
- Two requests that merely look similar but use different keys are two
  operations. Payloads are never deduplicated by content.

**Retrying from an agent:** resend the identical request with the same key.
This is always safe; it can never cause a second dispatch.

## Approvals

Approvals apply only to operations in `MANUAL_REVIEW`, and only if
`expected_version` equals the operation's current `version`. They need the
`approve` scope.

```json
{"action": "retry", "expected_version": 9, "reason": "provider support confirmed no ticket exists"}
```

| `action` | Effect | Requires |
|---|---|---|
| `recheck` | One more read-only verification. Never dispatches. | — |
| `retry` | One more dispatch, with a fresh verification budget | `reason`; no cancellation pending; attempts below `max_attempts`; deadline not passed |
| `attest_completed` | → `COMPLETED`, with `operator_attested` evidence | `reason`, `provider_entity_id` |
| `attest_not_applied` | → `CONFIRMED_NOT_APPLIED` (or `CANCELLED` if cancellation was requested) | `reason` |

A retried operation is verified like any other. If the operator was wrong and
the effect existed after all, verification finds two entities and reports
`DUPLICATE_DETECTED`.

## Errors

All errors have the form `{"error": "<message>"}`.

| Status | Meaning |
|---|---|
| `400` | Malformed JSON, unknown fields, invalid values, unknown provider, invalid approval |
| `401` | Missing credential, or the credential lacks the required scope |
| `404` | Operation does not exist or belongs to another tenant |
| `409` | Idempotency conflict, stale `expected_version`, or an action not allowed in the current state (for example reconcile during `DISPATCHING`, or approve outside `MANUAL_REVIEW`) |
| `503` | Database unavailable |

## Audit events

Events are append-only, with timestamps and the actor. Types:
`operation_registered`, `operation_ready`, `execution_claimed`,
`attempt_started`, `provider_response_received`, `attempt_became_ambiguous`,
`verification_performed`, `duplicate_detected`, `retry_authorized`,
`manual_approval_received`, `operation_reconciled`, `user_reconcile`,
`user_cancel`. Event data never contains credentials. A request payload
appears only in the operation record, never in logs.

## Examples

```sh
H="Authorization: Bearer $AR_API_TOKEN"
curl -s -H "$H" "http://127.0.0.1:8091/v1/operations?state=MANUAL_REVIEW"
curl -s -H "$H" http://127.0.0.1:8091/v1/operations/$ID/observations
curl -s -X POST -H "$H" -d '{}' http://127.0.0.1:8091/v1/operations/$ID/reconcile
curl -s -X POST -H "Authorization: Bearer $AR_OPERATOR_TOKEN" \
  -d '{"action":"attest_completed","expected_version":9,"reason":"seen in provider console","provider_entity_id":"TICKET-7582"}' \
  http://127.0.0.1:8091/v1/operations/$ID/approve
```

The CLI wraps the same calls: `agentreconcile operations list --state=MANUAL_REVIEW`,
`operations inspect ID` (the operation plus all evidence), `operations reconcile ID`,
`operations cancel ID`, and `operations approve ID --action=… --version=N --reason=…`.
