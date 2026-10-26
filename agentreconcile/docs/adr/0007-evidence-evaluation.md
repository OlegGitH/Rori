# 0007 — Evidence is evaluated by a pure, ordered rule set

**Status:** accepted

## Context
The reconciliation decision must be deterministic, testable without
infrastructure, and explainable to an operator.

## Decision
`domain.Decide(operation, attempts, capabilities, evidence, now)` is a pure
function with an ordered rule list (see
[state-machine.md](../state-machine.md#decision-rules)). Key rules:

- **Freshness:** evidence older than 30 seconds, or more than 5 seconds in the
  future, cannot confirm anything.
- **Completeness:** a matching entity in an incomplete lookup is not enough to
  confirm.
- **Fingerprint match:** the observed entity must match the intended payload's
  SHA-256 fingerprint; a mismatch escalates.
- **Multiplicity:** two or more matches mean `DUPLICATE_DETECTED`.
- **Contradiction** always escalates.
- **Absence** is never proof unless the provider declares and supplies proof.

Each observation is stored with its digest and a *confidence category*
(`insufficient`, `provider_verified`, `multiple_observed`,
`transport_not_sent`, `operator_attested`). The category names the kind of
evidence; it is not a probability.

## Alternatives
- **Numerical confidence scores.** These look precise but have no defensible
  calibration, so they invite threshold tuning instead of reasoning.
- **An LLM judging outcomes.** Not reproducible, and not evidence. An LLM may
  later *explain* a decision; it must never make it.

## Trade-offs
The rules are conservative and explicit. A new kind of evidence requires a new
rule and new tests, which is intended.
