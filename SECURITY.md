# Security policy

Rori runs AI agents that can read files, run approved commands on registered
computers and call outside systems. We take reports about its security
seriously and appreciate responsible disclosure.

## Supported versions

Rori is pre-1.0. Security fixes are made on `main` and released in the next
0.2.x version. Older versions are not patched.

| Version | Supported |
| --- | --- |
| 0.2.x (latest) | Yes |
| Older | No |

## Reporting a vulnerability

**Please do not report security vulnerabilities through public GitHub issues,
discussions or pull requests.**

Report them privately through GitHub:

1. Open the repository's **Security** tab.
2. Choose **Report a vulnerability**
   ([direct link](https://github.com/OlegGitH/Rori/security/advisories/new)).
3. Describe the issue.

Please include:

- the affected component (API, worker, console, `rori-device`, AgentReconcile,
  an example application) and version or commit;
- steps to reproduce, or a proof of concept;
- what an attacker could achieve, and under which preconditions;
- any suggested fix.

Never include real credentials, tokens or personal data in a report.

## What to expect

- We aim to acknowledge a report within seven days.
- We will confirm the issue, agree a disclosure timeline with you, and keep you
  informed while we work on a fix.
- When a fix ships, we publish a GitHub security advisory and credit you unless
  you prefer to stay anonymous.

## Scope

In scope:

- authentication, sessions, roles and tenant isolation;
- bypassing an approval, a capability grant, a budget or the egress allowlist;
- the device protocol, signatures and receipts;
- the credential vault and any path that exposes a provider key;
- prompt or tool-output injection that leads to an action the operator did not approve;
- AgentReconcile verification and duplicate-effect protection.

The applications under `web/<app>/` are example projects. Reports about them are
welcome but are handled with lower priority.

Known limitations are documented in
[security and authority](docs/security-and-authority.md#current-security-limitations)
and the [threat model](docs/security/threat-model.md). A report that shows a
documented limitation is more severe than described is still welcome.

## Safe harbour

We will not pursue legal action against good-faith research that follows this
policy, avoids privacy violations and service disruption, uses only your own
installations and accounts, and gives us reasonable time to fix the issue before
public disclosure.
