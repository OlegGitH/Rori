# Security and authority

Rori separates reasoning from authority. A model can ask for something. Typed checks, roles,
capabilities and people decide whether it happens.

Rori is pre-1.0 and has had no independent security audit. Read the
[limitations](#current-security-limitations) before you connect a computer that matters.
Report vulnerabilities [privately](https://github.com/OlegGitH/Rori/security/advisories/new).

## Human identities

### Local sign-in

The Compose installation uses tokens. `RORI_API_TOKEN` is the first administrator's token. It
does not expire. Create personal tokens, then set `RORI_DISABLE_BOOTSTRAP_TOKEN=true`.

### WorkOS sign-in

The console and the API can use WorkOS AuthKit for hosted sign-in, invitations, MFA and
organization selection. The API verifies each access token itself: signature, issuer,
audience, expiry, user, organization, session and role. `RORI_ENV=production` requires this.
It has automated tests, but it has not been proven with a real production tenant.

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

The browser holds an HTTP-only cookie that page scripts cannot read. The console's server adds
the token when it calls the API. A local session lasts 12 hours. The API authorizes every
request.

## Failed sign-ins

One token may fail 20 times a minute. One public address may fail 300 times a minute. Further
attempts are refused before any database work. Private addresses have no address limit,
because the console calls the API from one.

## Credential vault

Provider keys are encrypted with AES-256-GCM and the key in `.paro/vault.key`. A managed
deployment can use Cloud KMS instead. PostgreSQL stores the ciphertext, a nonce, the last four
characters and metadata.

Security properties:

- plaintext is accepted only on create or rotate;
- plaintext, ciphertext, and nonce never appear in list/read responses;
- the worker decrypts a key to call a provider, and the API decrypts it to test it;
- revocation removes encrypted material while retaining audit metadata.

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

`command.run` takes a list of arguments and starts one executable without a shell. The computer
checks its own allowlist: an entry is a bare name found through the agent's trusted `PATH`, or
an exact absolute path. The process gets a small set of environment variables. At the timeout
the whole process group is killed; a program that starts its own session can outlive it.

The command runs with the rights of the agent's account and is **not** confined to the
workspace. See [computer agents](computer-agents.md#what-approval-does-not-do).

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

A database administrator can still change them. There is no signed hash chain.

## Runtime protections

### Memory firewall

Every tool result, including computer file reads and provider search results,
is screened before it re-enters a model's context. Rules detect injected
instructions (instruction overrides, role hijacks, chat-template tokens, tool
coercion, exfiltration requests) and credentials (private keys, cloud and
provider API keys, bearer tokens). The organization chooses the mode: `off`,
`flag` (the model sees a warning and a finding is recorded), `redact`, or
`block`. Recognized credentials are stripped in every mode; rule matching can miss unknown credential formats. Finding excerpts are redacted by the same rules; no match does not prove that content holds no secret. The default mode is `flag`.

### Tool policies and autonomy limits

Each runtime tool can be enabled, gated by approval, or disabled. Disabled tools
are removed from every role when a run starts. Autonomy settings (jobs per run,
manager rounds, specialist turns, computer reads, command proposals) are frozen
into each run at submission, so a change never alters work in flight.
`submit_report` cannot be disabled, and command execution always requires an
exact human approval.

### External actions

A specialist can change an outside system only by calling an MCP tool whose contract an
administrator pinned. Every request is journalled before it is sent, and is sent at most once.
It needs an approval of the exact request, unless an administrator exempted that tool. An
outcome that nobody could confirm is recorded as `unknown`, is never retried and is never
reported as done. The model cannot choose the server address. See
[external actions](execution-and-recovery.md#external-actions).

Calls to MCP servers carry no authorization header, so servers that need credentials are not
supported yet. Private and loopback addresses are refused, like for all outbound requests.

### Egress allowlist

Enforcement is **off** in a new installation. Turn it on under **Settings → General**.
When enforced, every outbound request an organization workload makes must
match an allowed host (`*.example.com` matches subdomains). This covers model providers, credential tests, MCP, notification
channels, webhooks, GitHub reads, supply-chain lookups and pages that a specialist reads.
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

These rules do not cover WorkOS key retrieval, the CLI and connector calling the API,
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

### Supply chain

The supply-chain scan checks the Go modules compiled into the server against OSV.dev when you
start it. It covers known advisories only.

## Current security limitations

**Not verified**

- No independent security audit or penetration test.
- The managed cloud deployment, WorkOS with a real tenant, regional recovery and sustained load
  have not been proven.

**Authority**

- Three broad roles, with no permissions per project.
- One person is enough for an approval, and an operator can approve work that they started.
- One fixed command policy, with no general policy engine.
- The critic's verdict does not block anything.

**Computers**

- Approved commands are not sandboxed.
- The workspace deny list covers known secret file names only.
- The computer agent binaries are not signed.

**Detection**

- The memory firewall and the sentinel use rules. They will miss some prompt injections, some
  secrets and some abuse. The firewall only flags by default.
- Trust and risk numbers are rule-based indices, not probabilities.

**Data and browser**

- Prompts, and the files an agent reads, go to the model providers you configure.
- Audit events are append-only for the application, not proof against a database administrator.
- The console sends a Content Security Policy, but it allows inline scripts and styles.
- Browser changes rely on same-origin checks and SameSite cookies.
- MCP servers that need credentials are not supported.

See also the [threat model](threat-model.md).

## Platform administrators

Managing organizations is separate from administering one. Only a platform administrator can use
`/v1/platform/*`. The organization role `admin` never opens it, and service tokens and guests are
refused. See [organizations and roles](tenancy.md).
