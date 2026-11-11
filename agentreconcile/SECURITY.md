# Security policy

## Reporting a vulnerability

Please do not open a public issue for a security problem. Use the repository's
private vulnerability reporting ("Report a vulnerability" under the Security
tab) and include:

- the affected version or commit;
- what an attacker can do, and what access they need first;
- steps or a script that reproduce it against the local Compose stack.

You will get an acknowledgement, and then a fix or an explanation of why the
behaviour is intended. Please give us time to release a fix before you publish
details.

## What counts

AgentReconcile exists to stop unsafe repeats of business actions, so these are
treated as security problems, not ordinary bugs:

- an uncertain action is dispatched again without one of the documented
  justifications (ADR 0006);
- an operation is reported `COMPLETED` or `CONFIRMED_NOT_APPLIED` without the
  evidence the decision rules require;
- one tenant reads or changes another tenant's operations;
- a credential approves a recovery without the `approve` scope, or with a
  stale version;
- a request makes the server call a destination the operator did not
  configure;
- a token, provider credential or business payload appears in logs, evidence
  or error messages.

The threat model and the controls are described in
[docs/security.md](docs/security.md).

## Supported versions

Only the latest release receives security fixes while the project is below 1.0.
