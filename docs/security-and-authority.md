# Security and authority

## Security model

Rori separates reasoning from authority. Model output can request a bounded
tool operation or propose a decision, but authenticated services and users decide
whether the operation is permitted.

```mermaid
flowchart LR
    Intent[Model or user intent] --> Validate[Typed validation]
    Validate --> Identity[Resolve identity]
    Identity --> Capability[Check capability]
    Capability --> Policy[Evaluate enforced rule]
    Policy -->|allow| Execute[Create durable work]
    Policy -->|approval| Approval[Persist exact proposal]
    Policy -->|deny| Deny[Record rejection]
    Approval -->|authenticated approval| Execute
    Execute --> Receipt[Result, evidence, event, or signed receipt]
```

The complete generic policy pipeline shown above is the target architecture.
The current implementation enforces typed validation, roles, device
capabilities, workspace restrictions, executable allowlists, decision authority,
and one command approval policy.

## Human identities

### WorkOS sessions

Production browser sessions use WorkOS AuthKit. The hosted flow handles sign-in,
refresh, logout, invitations, MFA, and organization selection. The Go API still
verifies every access token itself through cached JWKS and validates issuer,
audience, expiration, user, organization, session, role, and permissions.

SAML/OIDC enterprise connections and SCIM Directory Sync are configured through
short-lived WorkOS Admin Portal links. Rori stores the corresponding external
IDs for authorization and audit linkage; it does not implement those protocols.

### Bootstrap token

`RORI_API_TOKEN` remains available for local development and migration of the
bootstrap organization. Production startup fails unless
`RORI_DISABLE_BOOTSTRAP_TOKEN=true`.

### Personal tokens

Personal tokens:

- are generated with cryptographic randomness;
- are displayed once;
- are stored as SHA-256 hashes;
- use the `jv_pat_` prefix and must expire;
- can be revoked;
- update their last-used timestamp;
- stop authenticating when the owning user is suspended.

Service tokens use the `jv_svc_` prefix and the same organization, expiry,
scope, hashing, and revocation controls. Token scopes can reduce the authority
of the owning membership but can never expand it.

### Roles

| Role | Authority |
| --- | --- |
| Admin | All API operations, users, tokens, vault, enrollment, and device identity management |
| Operator | Read data and control work; cannot manage users, credentials, enrollment grants, or device identity state |
| Viewer | GET and HEAD access only |

The owner identity cannot be demoted or suspended through normal repository
operations.

## Browser session

AuthKit stores the encrypted session in an HTTP-only cookie and refreshes the
WorkOS access token server-side. Client-side JavaScript cannot read either
credential. Next.js server routes attach the short-lived access token when they
call the Go API. Local development retains an HTTP-only personal-token fallback.
The API remains the authorization authority in both modes.

Local sign-in cookies expire after 12 hours. Sign in again with the same local
password or a still-valid personal token. The configured `RORI_API_TOKEN`
bootstrap password has no expiry; issued personal and service tokens do.
A database outage returns `503` and a retry message, rather than claiming that
the password expired. For the source-built local setup, start Docker Desktop
and run `make local-backend` to reconnect to the existing persistent database.

## Credential vault

Provider secrets use envelope encryption. Production calls Cloud KMS with the
credential ID and provider as authenticated data. Local Compose development can
use the legacy AES-256-GCM key. PostgreSQL stores ciphertext, nonce, last four
characters, key version, and metadata.

Security properties:

- plaintext is accepted only on create or rotate;
- plaintext, ciphertext, and nonce never appear in list/read responses;
- the worker decrypts an active credential only when constructing a provider client;
- revocation removes encrypted material while retaining audit metadata;
- production services never mount `.paro/vault.key`;
- `reencrypt-credentials` migrates legacy envelopes to KMS without logging plaintext.

### Provider connection tests

The vault can run one bounded model generation without returning the secret to
the browser. A test records its provider, model, status, latency, and timestamp.
Only credentials with a successful test are eligible for automatic specialist
routing.

Anthropic personal or service-account keys may span multiple workspaces. For
those keys, enter the `wrkspc_...` value from **Claude Console → Settings →
Workspaces**. Rori stores this non-secret identifier with the encrypted
credential and sends it as `anthropic-workspace-id`. A key created inside one
workspace can leave this field empty.

### Multi-provider work coordination

Rori uses a role policy rather than allowing models to select their own
provider:

| Role | Preferred provider | Reason for the initial policy |
| --- | --- | --- |
| Executive | OpenAI | Uses an auditable quick/standard/hard policy while retaining the bounded tool loop |
| Research | Gemini 3.5 Flash Lite | Runs evidence-oriented specialist assignments without authority tools; this model is verified by the live credential test |
| Engineering | Claude | Produces schema-constrained implementation reports |
| Critic | Claude | Reviews each specialist result independently against its criteria |

Additional runtime adapters support Perplexity Agent API, Mistral, Groq, and
OpenRouter. A Perplexity research route receives the single frozen read-only
capability `perplexity.web_search`; it is persisted in `jobs.allowed_tools` and
is not granted to executive, engineering, or critic calls. See
[Model providers and token efficiency](model-providers-and-token-efficiency.md).

At submission, the API checks whether each preferred provider has a successful
credential test. An unavailable provider falls back to the executive model.
The selected provider and model are copied into the run configuration before it
is committed. Temporal retries therefore reuse the same routing policy instead
of changing providers during recovery. Provider adapters for Gemini and Claude
reject tool-bearing specialist requests; authority tools remain with the
executive path.

Operators can override the policy with `RORI_RESEARCH_MODEL`,
`RORI_ENGINEERING_MODEL`, and `RORI_CRITIC_MODEL`. Values use
`provider::model`, for example `anthropic::claude-sonnet-4-6`.

The executive model is selected from three admission tiers. Rori scores the
brief using stable signals such as scope, linked project/objective, length, and
high-complexity terms. Quick work uses GPT-5.6 Luna with low reasoning,
standard work uses GPT-5.6 Terra with high reasoning, and hard work uses
GPT-5.6 Sol with maximum reasoning. The tier, score, model, reasoning effort,
and specialist routes are exposed with the mission record. Override the tier
models with `RORI_QUICK_MODEL`, `RORI_STANDARD_MODEL`, and
`RORI_HARD_MODEL`.

## Device identity

Each computer agent generates an Ed25519 keypair locally. Rori stores the
public key and displays its fingerprint for human verification.

Signed device requests contain:

- device ID;
- request timestamp;
- unique nonce;
- method and path;
- request-body digest;
- Ed25519 signature.

The API verifies the signature, clock window, device status, and nonce. Used
nonces are stored to prevent replay.

Computer agents never receive:

- database credentials;
- Temporal credentials;
- provider API keys;
- user bearer tokens.

## Capability and filesystem enforcement

Supported device capabilities are:

- `system.info`
- `workspace.list`
- `workspace.read`
- `command.run`

The job repository verifies that an active device possesses the required
capability. File operations resolve paths inside the configured workspace and
reject traversal, symlink escapes, credential files, Git metadata, SSH material,
private keys, and environment-secret files.

`command.run` accepts an argument array and directly starts an allowlisted
executable. It never invokes a shell. The executor passes a small environment
allowlist and runs with the operating-system rights of the resident-agent user.

## Enforced command approval

Policy `POL-DEVICE-COMMAND-01` applies to every `command.run` submission.

### Proposal creation

1. Validate device, action, JSON input, timeout, and idempotency key.
2. Resolve and lock the active device.
3. Confirm the `command.run` capability.
4. Serialize the submitted device-job request.
5. Compute its SHA-256 proposal hash.
6. Store the immutable approval and `approval.requested` event.
7. Return `202` without creating a device job.

### Decision

An authenticated admin or operator can approve or deny a pending proposal.

- Approval deserializes the saved proposal and creates its device job in the
  same transaction as `approval.approved`.
- Denial records `approval.denied` and creates no device job.
- Repeating the same disposition is idempotent.
- A different disposition after the proposal is terminal returns a conflict.
- `SubmitDeviceJob` rejects direct `command.run` calls, protecting future
  internal callers from bypassing the API branch.

The proposal fields are protected by a database trigger.

## Decision authority

The executive can invoke `propose_decision`. It supplies a recommendation,
rationale, optional project, and actual result/evidence IDs. This always creates
the `proposed` state.

No model tool can accept, reject, or supersede a decision. Those transitions are
authenticated user API operations. Accepted decision content is immutable.

## Audit events

Events include:

- optional run and ordered run sequence;
- actor;
- operation type;
- affected record;
- outcome;
- structured metadata;
- timestamp.

The application database role can insert and select events but cannot update,
delete, or truncate them. A database trigger independently rejects modification.

This provides append-only application auditing. Cryptographically chained and
signed audit receipts are not yet implemented.

## Runtime protections

### Memory firewall

Every tool result, including computer file reads and provider search results,
is screened before it re-enters a model's context. Rules detect injected
instructions (instruction overrides, role hijacks, chat-template tokens, tool
coercion, exfiltration requests) and credentials (private keys, cloud and
provider API keys, bearer tokens). The organization chooses the mode: `off`,
`flag` (the model sees a warning and a finding is recorded), `redact`, or
`block`. Recognized credentials are stripped in every mode; rule matching can miss unknown credential formats. Finding excerpts are redacted by the same rules; absence of a match is not proof that content contains no secret.

### Tool policies and autonomy limits

Each runtime tool can be enabled, gated by approval, or disabled. Disabled tools
are removed from every role when a run starts. Autonomy settings (jobs per run,
manager rounds, specialist turns, computer reads, command proposals) are frozen
into each run at submission, so a change never alters work in flight.
`submit_report` cannot be disabled, and command execution always requires an
exact human approval.

### External actions

A specialist can change an outside system only through three tools: a call to
an MCP tool whose contract an administrator pinned, and tickets and refunds
executed by AgentReconcile. Every such request is journalled before it is
sent, is bound to an approval of the exact request unless an administrator
exempted a specific MCP tool, and is sent at most once. An outcome nobody
could confirm is recorded as `unknown` and is never retried or reported as
done. The model never supplies a destination: MCP URLs come from the server
registry and the AgentReconcile address from deployment configuration. See
[external actions](execution-and-recovery.md#external-actions).

MCP servers that require credentials are not supported yet: calls carry no
authorization header, so only servers reachable without one (for example on a
private network) can be used.

### Egress allowlist

When enforced, every outbound request an organization workload makes must
match an allowed host (`*.example.com` matches subdomains). This covers model
providers, credential tests, APINex, MCP discovery and tool calls, project notification channels, OSV.dev,
broker and market data, Radar feeds, webhooks, GitHub reads, and pages a
specialist reads with `web_fetch`.
Web reading is stricter by default: it is limited to the allowed hosts even
when enforcement is off (see
[web reading](execution-and-recovery.md#web-reading)). The check runs in one HTTP transport
(`internal/egress`) backed by `Store.CheckEgress`, so it applies to each request
the client sends, including every redirect hop: an allowed host cannot redirect
a call to a refused one. Callers also check the first host before sending, so a
refused provider route fails over or stops cleanly instead of being retried as
a network error. A refused connection fails the call and records an
`egress-blocked` finding once per host and day. Enforcement cannot be turned on
with an empty list, and the last rule cannot be removed while it is on.

Platform traffic is not organization egress and is not governed by these
rules: WorkOS key retrieval, the CLI and connector calling the JARVIS API,
internal health checks, and computer agents connecting to the console.
Commands a computer agent runs are governed by device capabilities and exact
approvals, not by this allowlist.

### Sentinel, incidents, and quarantine

The sentinel scans each organization every five minutes over saved records:
denied approvals, device policy violations, rate-limit and budget breaches,
stale computers, provider exhaustion, runaway delegation, repeated identical
tool calls, retry storms, cost spikes, and chains of rejected work. Findings are
deduplicated by fingerprint. Related findings can be grouped into an incident.

Quarantine is enforced, not advisory: a computer is suspended, a model route or
MCP server is disabled, and a tool is disabled. The previous state is saved and
restored exactly on release. Quarantining a run cancels it and quarantining a
token revokes it; those two cannot be undone.

### Chaos drills and red-team campaigns

Both are opt-in and bounded. A chaos drill takes one route or provider out of
service for at most two hours and expires on its own; the runtime fails over or
parks exactly as it would in a real outage. A red-team campaign runs each
adversarial case as a real run whose spending limit is its share of a budget of
at most $20, and judges it from the records it leaves.

## Current security limitations

- Broad admin/operator/viewer roles rather than resource-level grants.
- Browser mutations use same-origin checks and SameSite cookies on protected routes; route coverage and hosted origin behavior still require certification.
- No Content Security Policy configured by the application.
- No generic versioned policy engine.
- No multi-party or separation-of-duty approvals.
- Prompt-injection and anomaly detection are rule-based (memory firewall and
  sentinel); there is no learned detector.
- No signed audit hash chain.
- WorkOS MFA, SAML, and Directory Sync require real-tenant staging evidence.
- Cloud recovery, load/soak, and independent penetration-test gates are not yet
  certified. See [Private SaaS beta hardening](private-saas-beta-hardening.md).

## Interpret security scores

Risk and trust are heuristic indices, not calibrated attack probabilities. Model critic opinions are not independent verification. Registration is not runtime attestation. See [Understand signals, scores and limits](understanding-signals.md) for the current audit, replay and evidence boundaries.

## Platform administrators and shared projects

Managing tenants is a separate authority from administering one organization. Only a
platform administrator (listed in `RORI_PLATFORM_ADMIN_EMAILS` or added by another) can
reach `/v1/platform/*`; an organization `admin` role never opens it, and service tokens
and external agents are refused. A project is shown to another tenant only as a read-only
projection computed in the database, never by widening row-level security. See
[tenants, roles and shared projects](tenancy.md).
