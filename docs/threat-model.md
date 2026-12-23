# Threat model

This page lists what Rori tries to protect, from whom, and how. It is written by the project and
has not been checked by an independent reviewer. Known gaps are in
[security and authority](security-and-authority.md#current-security-limitations).

## What Rori protects

- Provider keys and user tokens.
- The computers that run an agent.
- One organization's data from another organization.
- The rule that a command or outside change happens only as a person approved it.

## Who might attack

- Someone on the network without an account.
- Someone with a stolen token or a stolen device key.
- A member of one organization who tries to reach another.
- Text that an agent reads: a web page, an issue, a file, a tool description.
- A model that asks for more than it was given.

Out of scope: an attacker who controls the host, the database superuser or the vault key, and a
person who approves a harmful command after reading it.

## Trust boundaries

1. **Browser to console.** HTTP-only cookie, same-origin checks, Content Security Policy.
2. **Console, CLI and automation to API.** Bearer tokens, stored as SHA-256 hashes, that expire,
   can be narrowed by scopes and can be revoked.
3. **Computer to API.** Ed25519 signature over the method, path, time, nonce and body.
4. **API and worker to PostgreSQL.** Each transaction names an organization, and forced row-level
   security filters private tables.
5. **Worker to providers and tools.** One outbound transport that refuses private addresses and can
   enforce an allowlist.
6. **Tool result to model.** The memory firewall screens it.
7. **Model to action.** Typed tools, frozen grants, exact approvals.
8. **Rori to computer.** The computer applies its own allowlist and workspace rules.

## Threats and controls

| Threat | Control | What remains |
| --- | --- | --- |
| Read or change another organization's data | Forced row-level security, organization-bound keys, `404` for foreign IDs | A bug in the policies or in a privileged database function |
| Stolen user token | Hash-only storage, expiry, scopes, revocation, limits on failed sign-ins | It works until it is revoked. The first `RORI_API_TOKEN` does not expire |
| Forged or replayed device request | Signature, short time window, single-use nonce | A stolen device key works until you revoke the computer |
| Model asks for unauthorized work | Fixed tools, grants frozen per run, approvals | A person can approve something harmful |
| A command differs from what was approved | Immutable proposal, SHA-256 hash, job created from the saved proposal | Files that the command reads can change after approval |
| Prompt injection in content | Rules in the memory firewall, instructions to the model, no authority from text | Rules miss new forms. Injected text can still bend an answer |
| Data sent out through a URL | Host allowlist for page reads, optional allowlist for all outbound requests | An allowed host can receive data |
| Outside action happens twice | Journal before sending, stable keys, no retry of `unknown` | The outside system may still act twice by itself |
| Changed MCP tool | Pinned contract, compared before each call | A server can change its behaviour without changing its contract |
| Provider key leaks | Encryption at rest, no key in API answers | Anyone with the vault key and the database can decrypt |
| Requests to internal services | Private and loopback addresses refused when connecting, on every redirect | Addresses an operator exempts for local tests |
| Runaway cost | Estimates admitted against limits before each call | Estimates can differ from the invoice |
| Restore weakens isolation | Policies are part of the schema, and migrations run after a restore | Test your own restores |

## Useful things to test

If you review Rori, these areas matter most: cross-organization access, approval and hash binding,
device signatures and replay, the command allowlist and path rules, redirects in outbound requests,
guest tokens, and instructions hidden in tool results. Use your own installation. See the
[security policy](https://github.com/OlegGitH/Rori/blob/main/SECURITY.md).
