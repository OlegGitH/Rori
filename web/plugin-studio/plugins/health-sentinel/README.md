# Project Health Sentinel 0.1.0

Private SDK-neutral ES module, associated with WRK-000114 / ALT-000053. This is a reviewable library, not a deployed plugin or an installed host integration. No MCP protocol, tool registration, Rori adapter or compatibility with any agent host is implemented or claimed. Studio container version: 0.1.1.

## Configuration and observations

Import `observe` from `./index.mjs`. Supply an explicit project identifier, exact permitted HTTPS origins and at most 16 targets. Each target has a unique `id`, `kind` (`serving`, `backend`, or `provider`) and absolute `url`. Paths are explicitly configured endpoints; queries, fragments, URL credentials, non-443 ports and HTTP are refused. Never supply secret-bearing URLs or identifiers. Origins must be canonical origin strings without a trailing slash. Allowlisting is necessary but never overrides address safety. Private/local endpoints and all IPv6 addresses are intentionally unsupported in this first release.

```js
const evidence = await observe({
  projectId: 'explicit-authorized-project',
  allowedOrigins: ['https://health.example'],
  targets: [{ id: 'web', kind: 'serving', url: 'https://health.example/health' }],
  timeoutMs: 2000,
  maxBytes: 8192,
}, { resolve: approvedResolver, request: approvedTransport });
```

There is no implicit network transport. The example hostname is descriptive and grants no permission. Defaults: 2 seconds per target (including DNS), 8192 response bytes. Hard maxima: 10 seconds, 65536 bytes, 16 targets, 32 origins. Targets execute sequentially once without retries; worst configured duration is 160 seconds plus local processing. Timeout returns even if an adapter ignores cancellation, but only a conforming adapter can stop its underlying resources. The optional `now()` clock supports deterministic fixtures; production hosts must provide a trustworthy clock and treat evidence as a point-in-time observation with their own freshness policy.

Output has `schemaVersion: 1`, plugin version, project scope, ISO timestamps and individual observations. Errors contain sanitized codes, never response bodies or adapter error messages. HTTP 2xx proves only `serving`. Backend and provider endpoints must separately return a 2xx JSON object with `schemaVersion: 1`, `authenticated: true`, and `ready: true`. False authentication/readiness and HTTP failures are unhealthy; policy refusals, transport errors and malformed responses remain unknown. Missing dependencies are explicitly unobserved, with no inferred aggregate green status. One target's success never attests another target or dependency. Stored `online` flags do not satisfy the contract.

## Mandatory host adapter boundary

The library cannot sandbox injected executable functions. Both adapters are trusted host code and must be reviewed before integration:

- `resolve(hostname, {signal})` returns 1–16 IPv4 address strings for that exact hostname. Every returned address must pass the conservative public-address check. No network is performed by this module itself.
- `request({url, method, redirect, signal, addresses, maxBytes})` performs exactly one GET to a supplied, pinned address. It must never resolve again or connect elsewhere, must verify normal HTTPS certificate/SNI against the URL hostname, honor cancellation, disable proxy/environment credential lookup, omit cookies and ambient authentication, and refuse redirects before following them. It must limit streamed bytes before buffering (including decompressed bytes), and bound headers/connections. It returns `{status, url, redirected:false, body}` where `url` is the effective URL and body is a bounded UTF-8 string. The module also checks the reported URL and byte count, but those checks cannot undo a redirect or excessive buffering by a broken adapter.
- The host may attach a separately approved, endpoint-scoped read-only identity inside its adapter. This library never discovers, reads or stores credentials. A successful JSON authentication claim is an endpoint assertion, not independent proof of valid credentials, provider billing, funded routing, inference success or model availability. Review each endpoint's semantics; do not implement a paid provider probe to manufacture readiness.
- The host must enforce actual project/organization ownership, permissions, exact endpoint approval and bounded invocation frequency before calling this function. A projectId is an output label, not an authorization mechanism. Transport and DNS adapters must have their own conformance tests against isolated fixtures before use.

## Validation, integration and rollback

Run `npm run test:health-sentinel` from the studio, or `node --test plugins/health-sentinel/index.test.mjs`. All plugin tests use injected fixtures, including timeout, failed auth, redirects, malformed responses, unsafe addresses, allowlist refusal and missing dependencies. No live endpoint is contacted.

Before any release: human review of this contribution; implement and validate the pinned/cancelable/bounded adapter; review health endpoint and identity semantics; authorize exact scoped endpoints; choose and validate host compatibility; run isolated contract/smoke tests; approve an exact versioned release and deployment target separately. No publication, installation, migration or deployment has occurred. There is no new schema or persistent state. Existing studio ideas/work are not read or modified by the plugin.

For an approved staged release, first load the library with synthetic adapters in the intended host, then validate the separately approved read-only endpoint integration and timestamp/failure rendering before enabling scheduled use. Retain exact artifact versions, adapter test results and approval records. No current runtime wiring is enabled. Rollback: disable its host invocation/schedule, unload the module and restore the prior reviewed artifact (or remove this directory for this first version); retain observations and task/audit records under host retention policy. Do not delete persisted studio work. Restore studio package/runtime metadata together if rolling back the whole 0.1.1 batch.
