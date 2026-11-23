# Rori CyberGuard: defense, investigation and threat anticipation

CyberGuard is an internal Rori security project with a separate operator website. Its purpose is to connect security observations, investigate attack patterns and apply explicitly permitted protection. Its operator interface is separate from Mission Control; Rori holds the project, work, context, approvals and delivery status.

## Version 0.2 — local operational foundation (15 November 2026)

Open [CyberGuard](http://127.0.0.1:3900) and use your Rori personal token. The separate website shares Rori’s API, encrypted vault, PostgreSQL and Alien task system. It needs no new hosting account. Browser sessions use an HTTP-only cookie; restarting the website requires signing in again, but saved work remains in PostgreSQL.

The website now has **Events, Cases & evidence, Patterns, Protection, Connections, Intelligence and Guide** as well as the existing identity and hypothesis views. Reads that fail are shown as unavailable, not as zero findings. Inventory and ATT&CK rule mappings are not labelled as live protection.

| Implemented foundation | What an operator must still configure |
| --- | --- |
| Asset-bound, hashed collector credentials; deduplicated bounded batches and saved sequence acknowledgements | An actual alert source and a private token file |
| Native Rori pipeline for attributed refused sign-ins | Enroll one **native** collector against the Rori asset; allow the maintenance worker to run |
| Application JSONL and CrowdSec/Wazuh/Suricata exported-alert normalization | Install/configure the chosen engine separately and supply an alert-only JSONL stream |
| Immutable observation hashes, frozen case evidence and full hypothesis revision history | Select evidence and review conclusions; absent telemetry remains unknown |
| Leased Codex/Claude investigations and optional schedules | Register a session worker with a project grant and an authorized active session window |
| Exact proposal approvals, signed application-gateway policies, independent verification and signed receipt chains | Put the particular application behind the gateway and enroll a separate verifier |
| Opt-in, signed structural-rule exchange | Pin a peer key explicitly, review an import, then separately activate its proposed local rule |

**Release boundary:** these are local application controls. No endpoint is automatically isolated; no OS firewall, packet sensor or vendor remediation engine is installed or enabled by Rori. Cloud, real-engine and production security certification remain separate gates. A synthetic receipt is a test result, not evidence that a live machine is protected.

### First real observation

1. In **Assets**, enroll the Rori application and any other application you own. “Expected telemetry” describes intent, not a connection.
2. In **Connections**, enroll a **native** collector for Rori. Native observations are emitted only by server code; no bearer token can submit them. The worker copies already-attributed refused sign-ins, with stable IDs, from a bounded 24-hour window. There can be one active native Rori collector per organization. This does not copy Radar traffic or claim endpoint visibility.
3. For another application, enroll an **application** collector and deliver its normalized JSONL using the command below. Radar needs its own explicit source export; being reachable is not sufficient.
4. Inspect **Events**. Each record has an observation reference, source, asset, occurred/received timestamps, a sanitized content hash and a synthetic marker when applicable.
5. Select 1–64 observations and create a case. Inspect its frozen manifest before assigning an investigation with that case ID.

### Build the unprivileged connector

```sh
go build -o bin/cyberguard-agent ./cmd/cyberguard-agent
```

Use separate private directories and credentials for the collector, gateway and verifier. Do not reuse an administrator token. On macOS/Linux, token, configuration and journal files must be readable only by their owner (`0600`); keep the directory `0700`. On Windows, restrict directory/file ACLs to the dedicated account and administrators. The executable does not install a service or change ACLs for you.

Create a private configuration; the strings below are placeholders:

```json
{
  "api_url": "http://127.0.0.1:8080",
  "token_file": "/private/cyberguard/source.token",
  "state_file": "/private/cyberguard/source-journal.json",
  "asset_id": "ENROLLED_ASSET_ID",
  "source_file": "/private/cyberguard/alerts.jsonl",
  "synthetic": false
}
```

One normalized application event per **complete newline-terminated line**:

```json
{"source_id":"stable-source-event-id","kind":"auth.failed","occurred_at":"REPLACE_WITH_CURRENT_RFC3339_TIMESTAMP","severity":"medium","summary":"Refused application sign-in","attributes":{"address":"192.0.2.10"},"synthetic":true}
```

Keep examples synthetic. Accepted kinds are `http.request`, `auth.failed`, `identity.changed`, `file.changed`, `network.alert`, `process.alert`, `vendor.alert` and `source.health`. Batches contain at most 64 records, each JSONL line at most 32 KiB. Secret-bearing attribute names are rejected and recognized secrets are redacted. Raw request bodies are never accepted as attributes. Preserve original logs in your own restricted logging system; the CyberGuard view is sanitized evidence, not a raw-log archive.

```sh
bin/cyberguard-agent -mode collect -config /private/cyberguard/source.json
bin/cyberguard-agent -mode collect -config /private/cyberguard/source.json -watch
```

The connector writes the pending batch and next file offset atomically before sending. It advances only after a matching durable acknowledgment. Retrying after an ambiguous delivery reuses the same operation key and source IDs. Keep the journal across restarts. File truncation, changed first-line identity or a missing journal on a previously used collector stops ingestion; preserve the old journal and enroll a new source for a rotated file. Never delete a journal to “fix” a retry. An empty batch is a heartbeat, not evidence of real activity. Remote origins require HTTPS and credential-bearing redirects are refused.

### Application reachability without an extra server

For an application collector, configure `target` as an owned application origin and `probe_path` as its health path (for the local Radar, `http://127.0.0.1:3100` and `/api/health`). Keep the same private token/journal fields and omit `source_file`:

```sh
bin/cyberguard-agent -mode probe -config /private/cyberguard/radar-health.json
```

Add `-watch` to repeat at the collector heartbeat interval. This performs a bounded, redirect-refusing GET and saves a `source.health` observation. It measures reachability only: a 200 response does not establish attack detection, safe content or protection. It does not collect Radar authentication logs; those require an explicit application export or engine integration. Pending probes are saved before ingestion and reused after an ambiguous acknowledgment.

### Optional engine integrations

| Engine | Input to the connector | Meaning of the delivery test |
| --- | --- | --- |
| Wazuh | Newline-delimited manager alert objects (`id`, `timestamp`, `rule.id`, `rule.level`, `rule.description`) | Recent non-synthetic delivery from the enrolled Wazuh collector |
| Suricata | **Alert-only** EVE JSON (`event_type=alert`, `flow_id`, `timestamp`, `alert.signature`) | Recent non-synthetic network-alert delivery; other EVE event types are rejected |
| CrowdSec | Exported individual alert objects (`id`, `timestamp`, `scenario` or `message`) | Recent non-synthetic CrowdSec alert delivery; arrays/envelopes must be split before import |

Choose the engine as the collector type, then link it under **Connections → Optional security engines**. The same connector command normalizes that vendor’s input. It keeps bounded metadata, source hashes and valid source/destination addresses; it does not forward full vendor payloads into model context. Review the output format of your installed engine before enabling a stream. Engine installation, sensor privileges, network capture, alert routing and any vendor firewall bouncer remain your responsibility. Delivery verification does not prove sensor completeness or enabled prevention.

Official references: [Wazuh alert management](https://documentation.wazuh.com/current/user-manual/manager/alert-management.html), [Suricata EVE JSON](https://docs.suricata.io/en/suricata-8.0.3/output/eve/eve-json-format.html), [CrowdSec notification plugins](https://docs.crowdsec.net/docs/local_api/notification_plugins/intro/).

### Investigation, handoff and anticipation

Select an existing Codex or Claude registration with a project grant. Assign a case and a mode: **investigate** or **anticipate**. Assignment atomically saves an Alien task and its immutable evidence manifest. The agent must claim the task and send its active lease in `X-Alien-Lease` to read evidence:

```sh
python3 scripts/alien-agent.py evidence TASK_ID
```

The client reads the lease from its private claim file. A queued task, expired lease, wrong credential or different guest cannot read the bundle. A replacement worker claims the existing task and continues with its saved manifest and checkpoints. Legacy assignments without a frozen manifest must be reassigned; mutable organization-wide evidence is no longer exposed through this guest endpoint.

Schedules queue tasks at an operator-chosen interval of 15 minutes to seven days. They start disabled. One queued, running or unreviewed assignment per schedule prevents an unattended report pileup. Schedules never start a provider API run, extend session budgets or resume the paused paid-provider batch. Reports and threat hypotheses remain proposals. Supporting a hypothesis requires an explicit human action on the exact revision, asset/evidence references and a documented confidence basis. Editing supported content resets it to proposed and preserves every prior snapshot.

### Shield: approve, enforce, verify and restore

1. Enroll a **gateway** collector for one application and a separate **verifier** collector. Route that application’s ingress through the gateway only after reviewing the deployment. There is one active gateway per asset.
2. Reveal and pin the organization’s Ed25519 public key under Connections. Its private key is encrypted through Rori’s vault; include that vault/KMS access in backups. An arbitrary replacement key is not trusted automatically.
3. Start the gateway with a private configuration:

```json
{
  "api_url": "http://127.0.0.1:8080",
  "token_file": "/private/cyberguard/gateway.token",
  "state_file": "/private/cyberguard/gateway-journal.json",
  "asset_id": "ENROLLED_ASSET_ID",
  "public_key": "PINNED_ED25519_PUBLIC_KEY",
  "listen": "127.0.0.1:8095",
  "upstream": "http://127.0.0.1:3100",
  "trusted_proxies": "",
  "synthetic": false
}
```

```sh
bin/cyberguard-agent -mode gateway -config /private/cyberguard/gateway.json
```

The upstream is fixed by the operator. This is not an open proxy. Configure the enrolled asset URL as the gateway’s externally reached origin. Restrict any direct upstream ingress; otherwise callers can bypass the gateway. TLS termination and network routing require your deployment configuration.

4. In **Protection**, select the case, current frozen evidence and an enrolled asset. Propose `block_ip` or `rate_limit` for one exact client IP, 30–3,600 seconds. Loopback, link-local management, multicast and unspecified addresses cannot be restricted through this API. Review the reason, scope, duration and immutable proposal hash, then explicitly approve it. Personal or interactive WorkOS authentication is required; service and Alien tokens cannot approve. Changed evidence, closed cases and expired proposals cannot activate a policy.
5. “Active” means selected for gateway delivery. A signed `loaded` receipt confirms gateway acknowledgment. It does not prove enforcement. The gateway polls every ten seconds and refuses altered, foreign, expired or older signed snapshots. A cached restriction expires locally within at most one minute of losing contact; outages do not leave an indefinite block. This availability choice means continuous enforcement requires a healthy control connection.
6. Run a verifier **from the scoped client address** using its own token and journal:

```json
{
  "api_url": "http://127.0.0.1:8080",
  "token_file": "/private/cyberguard/verifier.token",
  "state_file": "/private/cyberguard/verifier-journal.json",
  "asset_id": "ENROLLED_ASSET_ID",
  "public_key": "PINNED_ED25519_PUBLIC_KEY",
  "target": "https://YOUR_ENROLLED_GATEWAY_ORIGIN",
  "proposal_id": "RSP_ID",
  "proposal_hash": "EXACT_PROPOSAL_HASH",
  "requests": 1,
  "synthetic": false,
  "restore": false
}
```

```sh
bin/cyberguard-agent -mode verify -config /private/cyberguard/verifier.json
```

The safe `/_cyberguard/probe` endpoint exercises admission without invoking the application. Block verification requires a matching 403; rate-limit verification requires a matching 429. For a rate-limit fixture, explicitly choose enough probe requests to reach the configured limit, up to 601 total. Do not run that load against an unapproved application. Observations must match the asset origin, proposal hash and scoped client address. The gateway credential cannot self-verify.

7. Request rollback, wait for a signed removal acknowledgment, then verify restoration with a separate verifier journal and `restore:true`. A 204 probe proves that address is allowed again. Expiry also works locally; the next successful gateway sync records its acknowledgment. If a gateway dies before acknowledging expiry, the UI must not treat the absence of a receipt as successful verification.

Receipts are append-only and hash-linked, with Ed25519 signatures. Download them from Protection. `internal/cyberguard.VerifyReceipt` checks each signature and content hash; check the preceding hash against the previous receipt and pin the expected public key independently. A signature proves integrity and signer identity; it does not make a compromised sensor truthful. Key rotation is not automated in this release: do not replace signing material without an explicit migration and gateway re-pinning procedure.

### OS and reverse-proxy requirements

- **macOS:** the connector and application proxy run without root. Use a dedicated directory/account; review a launchd definition yourself if always-on operation is needed. Packet capture or endpoint protection needs separately installed, authorized tooling.
- **Windows:** build `GOOS=windows GOARCH=amd64 go build -o bin/cyberguard-agent.exe ./cmd/cyberguard-agent` (choose ARM64 when appropriate). Use a dedicated service account with read access only to the exported source. Protect configuration, token and journal ACLs. Task Scheduler or your reviewed service wrapper can supervise it; the executable does not register itself or claim Windows isolation.
- **Linux:** run the connector/proxy as an unprivileged user. CrowdSec/Wazuh/Suricata services and any required packet-capture/firewall capabilities are separately installed and administered. Do not grant the application connector broad root or Docker-socket access.

Forwarded addresses are trusted only from configured CIDRs. Set `RORI_TRUSTED_PROXIES` to the exact proxy subnet(s); the old `RORI_TRUST_PROXY=true` switch alone grants no trust. The CyberGuard BFF overwrites forwarded addresses with its socket peer. If it sits behind another proxy, it will record that peer until an explicitly reviewed attribution path is configured. Do not trust browser-supplied headers. `CYBERGUARD_ALLOW_INTERNAL_HTTP=true` is permitted only for the private Docker service hop; public and remote origins require TLS.

### Minimized intelligence and recovery

Intelligence exchange is off until an administrator pins a peer key and manually exports/imports a package. Exports contain structural rule fields only, expire within seven days, and exclude names, rationale, addresses, raw logs, asset IDs and organization IDs. A valid imported signature creates a proposal; human acceptance creates a **proposed** local pattern and another explicit rule review is required for activation. No remote package can grant authority or block traffic.

Back up PostgreSQL together with the existing vault key or KMS access and the private connector journals. Restore into an isolated environment, run forward migrations, verify forced RLS and record counts, and check an existing receipt signature. Restart the API/worker, sign in again to the website, restore connector journals and let pending batches retry. Never restore an old approval to execute indefinitely: proposals and signed snapshots expire, and policy TTL is fixed on first activation. Production backup restoration, real engine fixtures and independent security validation remain release gates.


## What the product does

| Layer | Responsibility | Reviewable output |
| --- | --- | --- |
| Watch | Receive application, identity, endpoint, container and network observations | Timestamped events, source identity, sequence and ingestion health |
| Understand | Detect patterns, investigate relationships and research relevant threats | Findings, evidence-linked timelines, hypotheses and uncertainty |
| Protect: CyberGuard Shield | Validate and execute permitted responses through connected controls | Exact proposal, authorization, execution receipt, effect verification and rollback |

Known detection rules operate without an LLM. AI investigates bounded event packages rather than receiving every raw log line. Existing approved protections should continue when a provider is unavailable; AI work records a waiting state instead of silently losing evidence.

## The Investigator

One Investigator has two clearly labelled modes. Both use the same persistent case context, so another approved worker can continue the investigation after a crash, quota wait or handoff.

### Incident investigation: what happened?

1. Identify the affected asset, organization, identities, time window and available telemetry.
2. Preserve original evidence references, hashes, observation times and collection times.
3. Reconstruct an event timeline and map supported behavior to ATT&CK techniques.
4. Separate observed facts, inferred relationships, alternative explanations and unknowns.
5. Identify evidence that would confirm or disprove each hypothesis and request only authorized collection.
6. Propose scoped containment and independent verification; never treat a proposed response as executed.
7. Save a checkpoint, supporting references, unresolved questions and the next bounded step.

An analyst report includes the case ID, affected assets, timeline, evidence references, suspected techniques, impact, competing explanations, confidence basis, coverage gaps and response proposal. Internal model reasoning is not required as an audit artifact; the report contains a concise rationale supported by identifiable records.

### Threat anticipation: what could happen next?

The forecasting mode combines the enrolled asset inventory, software versions, exposed services, permission changes, observed behavior, vulnerability advisories and cited threat reporting. It produces **threat hypotheses**, not facts about future attacks or attribution to an attacker.

Each hypothesis records:

- affected assets and the inventory/configuration version;
- a planning horizon, initially 7, 30 or 90 days;
- attack preconditions and a plausible sequence of techniques;
- supporting and contradicting evidence, source trust and freshness;
- expected impact separately from confidence in the hypothesis;
- an explained confidence label; percentages require independent calibration;
- indicators to watch, a safe detection test and proposed prevention;
- owner, review date, expiration, status and the evidence required to reassess it.

A hypothesis can be proposed, under review, supported, contradicted, expired or unresolved. New evidence creates a revision. A supported scenario is still not proof that an incident will occur. Evaluate forecasts retrospectively, including false positives, missed events and cases where telemetry was insufficient. Agent agreement alone is not independent confirmation.

Example, explicitly hypothetical: an internet-facing service with an applicable unpatched vulnerability and unusual authentication activity may deserve urgent review. Verify the exact deployed version, exposure and evidence before proposing a control. Do not invent applicability, exploitability or a numerical likelihood.

## The agent team

| Role | Scope |
| --- | --- |
| Application Guardian | Website, API, authentication and reverse-proxy observations |
| Endpoint Guardian | Permitted Windows, macOS and Linux endpoint telemetry |
| Identity Guardian | Session, credential and permission anomalies |
| Threat Researcher | Cited advisories and candidate detection patterns |
| Investigator | Evidence-backed incident reconstruction and future-threat hypotheses |
| Response Planner | Exact action, justification, scope, expected effect and rollback |
| Independent Verifier | Check evidence and actual containment separately from the proposal |

These are planned product roles, not seven already-running workers. For implementation, use existing authorized Codex and Claude sessions with saved checkpoints and independent review. Record actual usage when available; unknown session token usage is not reported as measured zero usage. Do not resume exhausted provider batches to perform this project setup.

## CyberGuard Shield and authority

Shield offers observation and proposed responses; every protective execution in this release requires a fresh human approval. Every response follows identity, enrolled asset scope, policy, budget, approval, execution and receipt checks. Approval binds to an exact proposal hash, destination, resource, duration and rollback plan.

The current adapter supports temporary rate limits or blocks through one explicitly configured application reverse proxy. Later adapters may revoke a specific credential or isolate an enrolled workload. Rori's current device quarantine prevents Rori device work; it does not by itself isolate the computer's operating-system network.

Every protective action requires explicit human approval in this release; no standing grant or AI report can replace it. Protect operator access, limit concurrent changes, impose expiration, verify the effect and provide a tested rollback. A successful API response alone is not evidence that traffic was blocked. Retrying an action must reuse its operation key and reconcile uncertain outcomes before repeating effects.

Raw logs, pages and threat feeds are untrusted input. Their text cannot grant capabilities, alter policies, accept findings or authorize commands. Incoming content must be bounded, labelled and scrubbed of secrets before a model receives it. Organization boundaries also apply to evidence, cases, agents, actions and forecasts.

## Architecture and durable records

Use a separate application and typed service boundary. Reuse Rori authentication, organization context, task coordination, vault and audit references; do not expose its administrator token to a sensor or browser bundle.

The implemented flow is collectors to authenticated ingestion, normalized events, rules/correlation, incident investigation or threat hypotheses, then Shield's enforcement gateway and an independent effect check. Only configured adapters can touch a protected resource.

Durable records include assets, collectors, telemetry batches, source health, immutable sanitized-evidence references, observations, pattern versions, correlations, cases, hypothesis revisions, response proposals, approvals, actions, verification results and rollback receipts. Each private record needs organization scope, stable reference, actor, timestamps and an idempotent operation key. Large raw telemetry requires a separate retention/storage design; do not put unbounded logs in Temporal history or ordinary model context.

Investigation execution reuses the versioned Alien task/lease/checkpoint protocol; gateway execution uses signed snapshots and durable receipt journals. Dedicated security Temporal workflows remain a future extension. Persist checkpoints and compact references before advancing a step. Deduplicate event batches, bound fan-out, keep model/tool budgets and cancellation state through retries, and reconcile effects after worker loss. Existing Rori workflows must remain replay compatible.

## Implementation workstreams

1. Asset enrollment, ownership, threat model and explicit protection coverage.
2. Authenticated ingestion, event normalization, retention and source freshness.
3. Versioned pattern rules, ATT&CK mapping and correlation.
4. Investigator case reconstruction, evidence and alternative hypotheses.
5. Threat anticipation, exposure analysis, review and retrospective evaluation.
6. Shield's authorization, temporary controls, verification and rollback.
7. Separate CyberGuard interface and Rori project status links.
8. Durable agent coordination, handoffs, provider outages and cost controls.
9. Production-tool adapters and a small application-first pilot.
10. Isolation, adversarial testing, recovery, load and release certification.
11. Optional collaborative defense with participating organizations.

Dependencies and acceptance criteria are saved on the Rori task board. Priority and dates in a brief are planning metadata, not an automatic schedule. A parent task is not completed merely because a subtask has a report.

## First pilot and acceptance

Start with Rori and Radar application/authentication events. Connect one detection/control integration in a test environment. Add endpoint telemetry after the application workflow is verified; do not assume a generic computer worker already collects EDR events.

The pilot must demonstrate legitimate traffic, a controlled synthetic detection, duplicate delivery, delayed/out-of-order events, missing telemetry and source recovery. It must also demonstrate investigator continuation, prompt-injection resistance in evidence, cross-organization denial, forecast expiration, approval binding, action redelivery, provider outage, containment verification and rollback. Synthetic events stay visibly labelled and separate from production findings.

Measure detection coverage, false positives, ingestion delay, investigation latency, response success, rollback success and actual model cost. Display missing sensors and stale data. No alerts is not evidence of no attacks.

## Longer-term collaborative defense

Participating owners can opt in to exchange reviewed indicators and detection-pattern versions. Share only explicitly approved, minimized data; private evidence stays in its organization. Sign/version shared patterns, track provenance, support retraction and validate locally before enforcement. A single report or model output must not trigger a global block. Protection and testing apply only to enrolled assets and authorized environments.

## Integration references

- [MITRE ATT&CK detection strategies](https://attack.mitre.org/detectionstrategies/) — organize technique-specific detection approaches.
- [CrowdSec Security Engine](https://docs.crowdsec.net/security-engine/) — behavioral log detection and remediation components.
- [Wazuh Active Response](https://documentation.wazuh.com/current/user-manual/capabilities/active-response/) — alert-triggered endpoint responses.
- [OWASP excessive agency](https://genai.owasp.org/llmrisk/llm062025-excessive-agency/) — least authority, granular tools and independent enforcement.

These are integration candidates. No sensor, vendor connection, public deployment or continuous security service is established by saving this plan.
