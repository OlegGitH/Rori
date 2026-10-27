# Identity boundary audit

**27 October 2026 · Source review and local tests · Hosted identity certification pending.**

Rori checks the presented credential and the local organization membership. An
identity-provider claim does not grant access to another organization's data.
This audit explains the implemented checks and remaining deployment tests.

## How a request receives authority

1. The browser's HTTP-only session passes through the console's server-side API
   adapter. CLI/service clients use expiring bearer tokens. Devices and Alien
   collaborators use their separate signed or scoped protocols.
2. `internal/api/auth.go` verifies the credential. For WorkOS, the signed session
   is checked before `Store.ExternalPrincipal` resolves the external user and
   organization against active local records.
3. The local membership determines the role. WorkOS permissions and token scopes
   can reduce that role through intersection. If WorkOS omits permissions, the
   local role supplies them; the approved provider configuration must match this.
4. Route authorization applies admin, operator or viewer restrictions. Alien
   credentials reach only `/v1/alien/`; user credentials cannot use that guest
   protocol. Administrative token and credential operations require additional
   authority.
5. Middleware sets the organization from the authenticated principal. Repository
   transactions set PostgreSQL's organization context. Query parameters do not
   choose an arbitrary organization.

The environment bootstrap token is a development mechanism. Production startup
rejects it. Never copy the temporary local sign-in into hosted secrets.

## What the tests establish

| Boundary | Local test source | Practical limit |
| --- | --- | --- |
| JWT signature, issuer, audience, expiry, organization and session | `internal/identity/workos_test.go` | Local signing fixture, not a real WorkOS tenant |
| Webhook integrity and freshness | Identity unit and fuzz tests | Hosted delivery and secret rotation remain untested |
| Duplicate and out-of-order membership events | `internal/state/workos_integration_test.go` with isolated PostgreSQL | Conflicting equal-timestamp events and live directory mappings need provider acceptance tests |
| Membership suspension and administrator changes | `internal/state/auth_tenancy_integration_test.go` | Hosted browser/API/device matrix still required |
| Roles and token scopes | `internal/api/server_unit_test.go` and application role matrices | Not an independent penetration test |
| Foreign identifiers | RLS, history and Alien integration tests | Audit actual deployed credentials and every service too |
| Database authentication outages | `internal/api/auth_outage_test.go` | Does not prove cloud failover |

The dated release report says which suites were actually rerun. A source
reference alone is not a passing result.

## Hosted checks before invitations

- Configure invitation-only organizations and require MFA for all interactive
  users. The Go verifier does not independently prove an MFA challenge from its
  current JWT fields; hosted policy and session tests are essential.
- Exercise login, refresh, logout, invitations, organization switching, SAML/OIDC
  connections and Directory Sync with real identities in two organizations.
- Confirm issuer, audience and JWKS configuration; rotate signing keys and
  webhook secrets; test unavailable signing-key infrastructure.
- Establish and measure the revocation window. The API checks JWT expiry and
  active membership, but does not introspect every session with WorkOS on every
  request.
- Verify directory event mappings. Unknown signed events are retained for
  idempotency; they do not automatically implement new provisioning semantics.
- Inspect forced RLS, the restricted runtime database role, privileged functions,
  service accounts, public endpoints and cross-organization inference surfaces.
- Complete independent grey-box testing and retest all high/critical findings.

The accurate status remains **locally tested identity implementation; hosted
identity not certified**. See [production certification](/docs/production-certification)
and [release execution](/docs/release-execution).
