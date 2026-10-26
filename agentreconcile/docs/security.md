# Security model

## Assets and threats

| Asset | Threat | Control |
|---|---|---|
| The ability to cause business effects | A caller makes the server act against arbitrary systems (SSRF) | Provider destinations are operator configuration only. Requests name a provider *key* from a fixed registry. Plain HTTP is accepted only for loopback lab hosts. Redirects are never followed. |
| | A caller triggers unintended repeats | Tenant-scoped idempotency, fenced claims, and retry rules that require evidence |
| Operation data of one tenant | Another tenant reads or modifies it | Every query includes `tenant_id` from the credential, never from the body. Foreign resources respond `404`. Tested for every endpoint in `TestTenantAndCredentialIsolation`. |
| Recovery authority | An agent credential approves its own risky retry | Approvals need the separate `approve` scope. The local stack issues the agent and the operator different credentials. |
| | A stale or replayed approval | `expected_version` must match the current version; each approval increments it; a redelivered approval gets `409` |
| Credentials | Disclosure through config, logs or evidence | Only SHA-256 hashes are configured; comparison is constant-time. Access logs record the route *pattern*, status and duration, never headers, raw paths or bodies. The demo verifies that no secret appears in container logs. |
| Audit history | Silent modification | Application code only inserts, and a trigger rejects `UPDATE` and `DELETE`. This is not tamper-proof against a database superuser. |
| Service availability | Oversized or malformed requests | 32 KiB body limit, unknown fields rejected, trailing JSON rejected, header-size and read/write timeouts on the server, bounded result sizes, bounded worker concurrency |

## Authentication

Bearer tokens, at least 24 bytes long, configured as `[{tenant_id, name,
token_sha256, scopes}]`. Scopes are `read`, `write`, `approve` and `metrics`.
There is no token issuance API in the MVP. Rotating a token means adding the
new hash, deploying, and removing the old one.

Unauthenticated endpoints are only `/healthz` and `/readyz`, and they reveal no
data. The worker's optional metrics listener requires a `metrics`-scoped token.

## Fault injection is gated

- `worker --crash-at=…` refuses to start unless `AR_ALLOW_FAULTS=true`.
- The fault harness refuses any database not named `agentreconcile_test`.
- Fault and ground-truth endpoints exist only on the synthetic ticket lab, and
  need the lab's bearer token.

## No shell, no arbitrary code

The API accepts one closed operation type (`ticket.create`) with a fixed
payload schema. Nothing accepts commands, scripts, URLs or templates.

## Data handling

- Payloads are stored in the journal (`operations.input`) and sent to the
  configured provider. They are not logged and do not appear in metrics.
- Evidence stores entity identifiers and SHA-256 payload fingerprints, not
  payload text. Operator attestation reasons are stored as written; operators
  should not put personal data in them.
- Metric labels are bounded: phase, provider key, outcome category, decision
  action. No operation, tenant or customer IDs.
- All tests use synthetic data. Nothing sends email, charges money or calls a
  production system. The GitHub live test must be explicitly enabled against a
  sandbox repository.

## Deployment recommendations

- Terminate TLS in front of the API. The server speaks plain HTTP and binds
  to loopback by default.
- Use a dedicated PostgreSQL role. The journal needs `INSERT/SELECT/UPDATE` on
  its tables; nothing needs `DELETE`.
- Give connectors minimally scoped provider credentials, such as a
  fine-grained GitHub token for one repository.
- Keep `AR_ALLOW_FAULTS` unset outside test environments.

## Reporting vulnerabilities

Until a public security contact is published, report privately to the
maintainers. Do not open a public issue.
