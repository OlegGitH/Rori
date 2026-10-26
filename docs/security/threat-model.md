# Rori private beta threat model

## Security objective

An agent may reason freely, but every action is evaluated inside one authenticated organization and cannot exercise authority it was not granted. The private beta blocks release on unresolved critical or high findings.

## Trust boundaries

1. **Browser to edge:** WorkOS AuthKit provides the interactive session and MFA. Cloud Armor limits coarse abuse. The Go API validates the access token again.
2. **CLI and automation to API:** organization-scoped `jv_pat_` and `jv_svc_` credentials are hashed with SHA-256, expire, carry scopes, and can be revoked.
3. **Computer agent to API:** Ed25519 identity, timestamp, nonce, and body signature bind each request. Enrollment binds a device permanently to one organization.
4. **API to PostgreSQL:** every private operation starts a transaction and sets `jarvis.organization_id`. Forced RLS and composite tenant foreign keys provide a second boundary.
5. **API/worker to Redis:** Redis owns distributed request limits and will own provider leases and circuit state. Execution mutations fail closed during Redis failure.
6. **Worker to Temporal Cloud:** v2 histories carry `{organization_id, run_id}`. v1 stays registered only for legacy histories.
7. **Worker to model providers:** only the worker receives provider credentials. Credentials use Cloud KMS authenticated encryption and never enter logs.
8. **Build to runtime:** CI produces scanned images, SBOMs, provenance, and signatures. Runtime service accounts are separate from deploy and recovery identities.

## Primary threats and controls

| Threat | Control | Verification |
|---|---|---|
| Cross-organization object read/write | Forced RLS, implicit principal scope, composite FKs, 404 behavior | Two-organization repository/API audit |
| Forged or replayed WorkOS session | RS256/JWKS, strict issuer/audience/expiry/session/org claims, cached key rotation | JWT fuzz and emulator suite |
| Forged webhook or event reordering | HMAC timestamp window, durable event ID, idempotent upserts and placeholders | Duplicate, stale, invalid, out-of-order tests |
| Stolen PAT/service token | Hash-only storage, mandatory expiration, scopes, revocation, audit | Revocation and expiry tests |
| Device impersonation or replay | Ed25519 signatures, short timestamp tolerance, unique nonce, tenant-bound identity | Device protocol fuzz/integration suite |
| Prompt requests unauthorized work | Bounded tool schema, policy/approval boundary, immutable receipt/evidence chain | Authorization matrix and adversarial prompts |
| Provider throttling causes duplicate work | Durable checkpoints, maximum three attempts, stable request ID, `Retry-After` | 429/crash/replay tests |
| Provider/credential outage cascades | Redis concurrency leases, model circuit breaker, waiting status | Fault-injection and load suite |
| Secret disclosure | Secret Manager, Cloud KMS, no plaintext logs, bounded provider errors | Secret scan and migration audit |
| SSRF through provider base URL | HTTPS-only endpoints; loopback exceptions limited to tests | Endpoint validation/fuzzing |
| Restore weakens isolation | saved digest, forward migrations, reconciler, post-restore RLS and counts | quarterly isolated restore drill |
| Privileged administrator abuse | role checks, exact audit actor, immutable events, short admin portal links | grey-box admin tests and audit review |

## Penetration test scope

Test two organizations and all three roles across browser, API, CLI token, device, webhook, provider endpoint, and cloud configuration surfaces. Include IDOR, RLS bypass, SSRF, signature replay, session fixation/logout/refresh, privilege escalation, rate-limit bypass, prompt/tool authority expansion, and restore configuration. Retest all remediated critical/high findings before invitations.
