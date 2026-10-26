# Understand signals, scores and limits

Use this guide when deciding whether a number or status justifies an action.
An implemented screen is not a security certification. A saved record can be
real while the conclusion drawn from it remains an estimate.

## Read the data source first

| Signal | What it tells you | What it does not prove |
| --- | --- | --- |
| Operational module | Its named APIs and controls are implemented | Cloud readiness, full coverage or independent certification |
| Backend-derived view | The display is calculated from saved records | Complete history, independent verification or a calibrated prediction |
| Demonstration catalog | Seed records illustrate a workflow | Current news, actual security findings or measured outcomes |
| Supplied evidence | Someone supplied material and its references were retained | Authenticity, source independence or factual correctness |
| Model knowledge | A model produced the content | Verification, currentness or authority to act |
| Accepted decision | An authorized user adopted a proposal | That every underlying claim is true |
| Registered identity | An identity or key is recorded | Hardware/runtime attestation or a trustworthy process |

The console's source of truth is its shared module-status registry. Screens
show its limitations alongside derived views and affected operational controls.
A demonstration snapshot stays visibly marked even on an implemented route.
Connecting and offline states never establish that displayed records are current.

## Runtime and computer status

Worker readiness observes recent Temporal polling for both workflow and activity
queues. The window is 90 seconds; the request shares a two-second timeout.
Absent, stale, invalid or future timestamps cannot establish recent polling.
Busy workers may stop polling, so a missing observation is not a crash diagnosis.
Recent polling does not prove capacity, build compatibility or successful execution.

A computer heartbeat is separate from registration, requested capabilities and
permission to run a command. Future timestamps are not online evidence. Browser
views use the timestamp of their loaded snapshot where available. A stale view
cannot establish the current state of a device.

## Trust, risk and confidence

Agent trust and risk are rule-based indices on a 0–100 scale, not percentages of
safety or attack likelihood. Risk adds configured capability weights and saved
findings, denials and failure signals. Trust uses completion/critic outcomes and
penalties; it stays unscored below three outcomes. A small sample or zero findings
is weak evidence. Factors and sample counts explain the inputs, not calibration.

Activity and mission risk values are display heuristics based on status. Mission
completion summarizes recorded job states and does not measure whether the
objective is actually satisfied. A critic score is a model evaluation subject to
human review, not an independent factual verification.

Decision and approval records have **no assessed confidence** unless an actual
assessment is supplied. Adding evidence links or accepting a decision does not
create a confidence percentage. A proposal hash binds the exact requested action;
it is not a signed decision certificate or proof that the action is safe.

## Budgets and money

The default **$300 monthly**, **$25 daily** and **$2 per-run** values are saved
spending caps. They are not prepaid balances, available credit or charges.
Recorded spending combines cost estimates with reservations for calls in flight;
it is not a reconciled provider invoice. Unpriced routes use conservative budget
assumptions. Provider credits, subscriptions and quotas are separate.

A configured key has not necessarily been tested. A successful saved connection
test describes that request at that time; it does not guarantee current credit,
quota, access to another model or that a future request will succeed.

## World Future Radar

The analytical catalog currently identifies itself as `seeded_milestone_1`.
Its events, forecasts, confidence, impact and rankings are demonstration editorial
assessments. They are not calibrated probabilities or a live world-state model.
The overview and saved-developments ticker identify this source without a live
pulse. Strengthened/weakened counts describe catalog revisions, not global stability.

Publisher-feed cards are a separate, explicitly requested source-check path.
Polling displays saved results; it does not itself fetch new news. Publication and
last-check timestamps establish timing, not authenticity. Source-backed science
articles remain editorial drafts unless their records show review. References can
be useful without proving independent corroboration.

Consequence chains use domain templates. Their links are illustrative analysis,
not newly generated agent findings. The generic confidence/impact bands are
heuristics; a high rating with several references does not prove those references
are independent or correct.

## Security, audit and replay

The memory firewall and Sentinel use rules. Recognized injections or credentials
can be flagged, redacted or blocked; the rules can miss new forms. No finding does
not establish a clean system. Advisory matching does not establish exploitability
or a clean supply chain. Review scope, versions, sources and evidence.

Application audit events are append-only for application credentials. They are
not a signed, administrator-proof hash chain. Device receipt signatures have a
separate, narrower purpose. Replay and traces reconstruct saved events; they are
not deterministic model replay or a complete OpenTelemetry trace capture.

## Data windows and release status

The shared snapshot loads at most 100 records per collection. Counts, graphs and
absence statements based on those records describe a bounded window. Use [Record History](record-history.md) to search and page through the complete
matching record collection, without a total100-record cutoff. Global database totals and
loaded-view counts have different scopes.

The local R1 signal corrections do not close the P0 release gates. Reviewed
immutable source, deployed identity/tenancy, recovery and failover, load/soak and
independent security testing remain required. See [release hardening](p0-release-hardening.md).
