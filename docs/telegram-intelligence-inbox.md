# Telegram Intelligence Inbox — implementation plan

> **Manual-first pilot:** real polling-bot intake, manual tags, full keyword search and Markdown export now have an implementation. See [the setup and validation guide](telegram-inbox-pilot.md). A user-owned bot, real interviews, tester retention and Stars payments are separate live gates. The older architecture below describes later AI/folder ambitions.

**Status: first intake slice implemented locally (Inbox0.1.2 / Rori0.2.14). A separate authenticated Inbox website, durable source receipts, update/edit history, source allowlists and a secret-protected webhook receiver are implemented. No real bot is connected; AI classification and automatic folder routing remain unimplemented.** This is a separate project, PRJ-005, controlled from Rori. It turns posts that you forward to an authorized bot into searchable, explained, application-managed folders.

This plan completes the planning deliverable of **WRK-000013**. Native continuation **WRK-000096** saved engineering report **JOB-060**, then paused on provider quota; critic **JOB-061** failed to return valid JSON. External continuation **ALT-000025** verifies and expands that draft. A saved report is a proposal; no architectural decision or deployment is automatically accepted.

## Start the implemented local slice

Open [Telegram Inbox](http://127.0.0.1:3300) and sign in with your Rori personal token. The locally authorized short bootstrap token works only with loopback API and website origins. Configure an allowlisted source under Connections. Its webhook secret is shown once; store it privately. Connection creation does not verify a bot or register a webhook with Telegram.

To inspect the pipeline without external messages, import a Telegram-shaped JSON fixture through Connections. These records explicitly show **Manual import**, not Telegram delivery. Items remain **Pending classification**; zero model calls or folder actions are implied. Latest lists the most recent100items; item detail shows up to100versions and100events. Full original byte payloads remain in PostgreSQL, with separate raw and canonical hashes.

See [standalone setup](../web/inbox/README.md) for startup. The authenticated API is `/v1/projects/{project_id}/inbox`; connection setup and enable/disable require admin, local import permits operator/admin, and viewers can inspect saved items. Webhook intake is `/v1/telegram/inbox/{connection_id}/webhook` and derives organization scope only after secret verification.

## Planned complete workflow

1. Connect a bot that you own and explicitly allow the users, receiving chats and source channels it may process.
2. Forward a post. The application saves the original material before acknowledging delivery.
3. Inspect a short AI summary, tags, source metadata and a proposed destination.
4. Allow policy-governed filing, or review an uncertain result yourself.
5. Open **Latest** to see every accepted item, its status, explanation, attempts and recorded usage.

“Folder” means a category inside Inbox. Google Drive, Notion and other destinations require separate future adapters and grants. The MVP does not publish posts, message other people, execute instructions from posts, scrape private channels, download unrestricted media or place financial orders.

## Architecture and application boundaries

![Proposed Telegram Inbox architecture](/architecture/telegram-inbox-plan.svg)

| Component | Responsibility | Boundary |
| --- | --- | --- |
| Separate Next.js Inbox website | Latest, folders, filters, item detail, review and connection settings | Its own origin, access policy, version and deployment; proposed local port **3300** |
| Go Inbox API package | Authentication, webhook admission, typed repositories and human mutations | Initially hosted by Rori's Go API; an independently deployable HTTP boundary is retained |
| PostgreSQL | Original records, versions, folder taxonomy, attempts, usage, events and outbox | Application truth; forced organization RLS and composite foreign keys |
| Temporal `InboxItemV1` | Schedule classification, review waits and filing across outages | Workflow inputs contain organization/item IDs; database, HTTP and model calls run in activities |
| Rori worker/provider gateway | Frozen model choice, encrypted credentials, budgets, pacing and checkpoints | Text classification only; no model tool execution or new external authority |
| Rori control plane | Project status, assignments, decisions, policy, costs and links | Does not present the Inbox plan as a deployed product |

The initial shared API reuses Rori authentication, organization context and credential execution. The separate Inbox browser receives neither the owner token nor provider/bot secrets. A later service split must retain the same scope checks; it must not introduce a vault-export API.

## Telegram connection and permissions

The official [Bot API](https://core.telegram.org/bots/api) defines webhook delivery, `update_id`, `forward_origin`, channel updates and polling. Its [FAQ](https://core.telegram.org/bots/faq) explains bot visibility and privacy mode.

- Webhooks authenticate the `X-Telegram-Bot-Api-Secret-Token` header over HTTPS. This is a shared-secret check, **not a body HMAC signature**.
- Telegram permits either webhook delivery or `getUpdates` polling for a bot. Switching is an explicit administrator operation; polling advances its offset only after the received batch is durably saved.
- Process only permitted updates. A bot's visibility and channel membership do not authorize reading arbitrary private history. Protected or hidden forwarding metadata must remain unknown when unavailable.

Connection setup will require a bot token stored server-side in the encrypted vault, a generated webhook secret, explicit allowlists, a destination project and a transport selection. Registration must verify the bot identity and prevent another organization from taking over that connection. Rori must never log a Bot API URL containing the token.

A forwarded post requires an allowed receiving chat and sending user. Where a source-channel restriction is configured, its known origin must also match; unknown origin goes to review or rejection under explicit policy. Direct channel updates require an allowed channel and bot access. Never use a username as an immutable identity.

## Admission, delivery identity and durable execution

The public webhook is a narrowly scoped exception to browser authentication. Its opaque connection ID resolves to a server-owned organization. The shared-secret comparison and connection status check happen before parsing content. The request cannot supply an organization or project override.

1. Enforce POST, JSON, a one-MiB body limit and integration rate limits. Compare the secret in constant time. Decode identifiers as signed 64-bit integers; use string identifiers in the UI.
2. Check update kind and source allowlists. Accept text/captions and media metadata only. Store no downloaded binary in this slice.
3. In one scoped transaction, create the delivery receipt, original item/version, `received` event and outbox command. Return success only after commit. A database outage returns 503 so delivery can be retried.
4. Dispatch a stable Temporal workflow ID derived from organization, item and processing version. Repeated outbox delivery must not start duplicate workflows.
5. Freeze the model, prompt/schema versions, limits, source version, folder-catalog revision and policy. Checkpoint every successful model response before acknowledging activity completion.
6. Validate classification, record `classified`, then apply deterministic routing. Filing and its event commit together. An approval wait performs no external effect.

**Delivery uniqueness:** `(organization_id, connection_id, update_id)`. An original message is identified by connection, chat and message ID. An edit is a new delivery/version, not a duplicate of the original message. Reordered updates are permitted; do not assume every numeric update ID is consecutive.

**Payload hashes:** keep a raw SHA-256 hash for reconstruction and a canonical content hash for comparison. Neither is a global duplicate key. Different messages with identical text must remain separate. A duplicate update ID with conflicting content preserves the original, records a conflict for investigation and does not launch another classification. Retention must preserve minimal delivery tombstones while retries can still arrive.

## Proposed data model

Every private table carries `organization_id`, stable ID/reference, actor and timestamps. Domain changes include an operation key and append-only event. All child relationships include organization scope.

| Records | Important fields and constraints |
| --- | --- |
| `inbox_connections` | Project, verified bot identity, transport, vault references, secret hash, status, source policy and last successful delivery; one active owner for each bot |
| `inbox_sources` | Connection, allowed receiving chat/user/channel IDs, source trust, enabled state and configuration version |
| `inbox_deliveries` | Connection/update ID unique, kind, received timestamp, hashes, original update version and admission outcome |
| `inbox_items` / `inbox_versions` | Chat/message identity, source link, forwarding metadata, text/caption, media metadata, language, current version and state |
| `inbox_analyses` / `inbox_attempts` | Frozen request references, raw responses, schema version, model, credential reference, attempts, provider request ID, token usage, cost/unknown markers and errors |
| `inbox_folders` / `inbox_folder_versions` | Project, normalized slug, display name, description, aliases and policy; unique `(organization_id, project_id, slug)` |
| `inbox_routes` / `inbox_reviews` | Exact analysis/version, candidate folders, chosen destination, reason, confidence, policy decision and human review binding |
| `inbox_events` / `inbox_outbox` | Per-item sequence, actor, operation, outcome and stable command key; journal is append-only |
| Retention/deletion records | Requested scope, review, execution evidence and minimal non-content deduplication tombstones |

Application roles cannot change schema, bypass RLS, or modify/delete journal entries. A narrowly scoped connection lookup may resolve incoming webhook ownership; it must not grant general tenant bypass. Test every new table and relationship with two organizations.

## Bounded AI output and prompt boundary

Classification analyzes the saved post as untrusted material. A source cannot amend the system prompt, grant tools, choose credentials, change policy, fetch a URL, create a workflow or command the computer. Delimiters help formatting; **they do not prevent prompt injection by themselves**.

Use a strict JSON schema, additional properties disabled, and these application limits:

| Field | Contract |
| --- | --- |
| `summary` | Plain text, maximum 1,200 characters |
| `primary_topic` | One short label, maximum 80 characters |
| `tags` | At most 10 normalized labels, maximum 48 characters each |
| `entities` | At most 20 `{name,type}` records; bounded names and enumerated types |
| `language` | Short language tag or `unknown` |
| `importance` | Integer 0–100; ranking aid, not an independently verified impact estimate |
| `sentiment` | `positive`, `neutral`, `negative`, `mixed`, or `unknown` |
| `confidence` | Number 0–1; self-reported, not a calibrated probability |
| `existing_folder_id` | Nullable, checked against the frozen authorized folder catalog |
| `suggested_folder` | Plain display label; the backend owns slug normalization |
| `routing_rationale` | Maximum1000 characters; explanation, not private chain of thought |
| `flags` | Enumerated uncertainty, conflicting-source and instruction-content indicators |

Validate types, lengths, references and ranges before any routing change. Store the response and validation outcome. Invalid output cannot file an item. Do not silently repair a malformed response into an authorized action. Provider refusals, terminal errors and exhausted attempts become visible review/failure states; transient waits retain the saved context and budgets.

## Deterministic folder matching and human review

1. Normalize Unicode consistently, trim/collapse whitespace and derive a stable slug. Preserve the user's display label. Reject empty, reserved, oversized or path-like names; folder names are never filesystem paths.
2. Prefer a validated existing folder ID. Otherwise match the normalized slug and approved aliases within the same project. Multiple matches require review.
3. A new label is a proposal. Auto-creation requires a saved internal-folder-creation policy, an allowed source, no unresolved safety/conflict flags and the configured confidence threshold. Start with 0.85 as an operator preference, not a validated accuracy guarantee.
4. Create with a unique scoped slug and `INSERT … ON CONFLICT`; concurrent items resolve to one folder. Commit the explanation, analysis reference and event with the filing.
5. Reviewers may approve the exact destination, choose another, reject classification or request a new analysis version. Each mutation binds the item/version and is idempotent.

An admin may rename or merge folders without rewriting historical route events. Aliases remain explicit and merges retain redirects plus a record of which items moved. Review expires if the item, analysis, destination or governing policy changes. A new retry does not inherit obsolete approval.

## Latest page and proposed API

Latest shows persisted items only: preview, source/original link, state, tags, folder, confidence label, received/processed timestamps, model, reported tokens/cost, retries and a concise safe error. Filters cover project, source/channel, status, folder, tags, text and date. The first release polls; it does not claim realtime token streaming.

Item detail places original text and forwarding/media metadata beside analysis and routing explanation. A chronological event panel shows all attempts, review and version changes. Empty/offline/processing states have explicit labels. Render plain text; validate outbound links and never inject source HTML. Accessibility includes keyboard review actions and readable mobile layouts.

These routes are **proposed and not implemented**:

| Route family | Purpose and access |
| --- | --- |
| `POST /v1/inbox/hooks/telegram/{connection}` | Secret-authenticated delivery only; no anonymous reading |
| `GET|POST /v1/projects/{id}/inbox/connections` | Read connection metadata; admin-only creation/configuration |
| `GET /v1/projects/{id}/inbox/items` | Scoped Latest query with bounded cursor/filter inputs |
| `GET /v1/inbox/items/{id}` | Original, versions, analysis, events and provenance |
| `POST /v1/inbox/items/{id}/review` | Operator/admin exact-version decision |
| `POST /v1/inbox/items/{id}/reanalyze` | New bounded processing version; no reset of an existing attempt budget |
| `GET|POST /v1/projects/{id}/inbox/folders` | Browse folders; authorized creation |
| `POST /v1/inbox/folders/{id}/rename|merge` | Explicit human mutation and audit |
| `POST /v1/inbox/retention-jobs` | Admin retention/deletion request with receipts |

Domain scope comes exclusively from the principal and parent relationships. Cross-organization identifiers return 404. Viewer is read-only; operator may review/route; admin controls bots, allowlists, auto-folder policy and retention.

## Security, limits and operations

| Risk | Required control |
| --- | --- |
| Forged/replayed input | TLS, secret header, scoped connection lookup, delivery uniqueness, bounded decoding and source policies |
| Injection or unsafe output | Untrusted content separation, no classifier tools, strict validation, reference checks and human review |
| Secret exposure | Vault/KMS envelopes; tokens only in the fixed Telegram HTTPS API path; never in logs, read responses, prompts or artifacts; sanitized provider errors |
| Duplicate/cross-tenant filing | Composite foreign keys, forced RLS, scoped unique slugs and atomic route/event commits |
| Provider outage/quota | Durable waits, stable checkpoints, three actual attempts per generation and existing rate/budget controls |
| Media and malicious links | Metadata-only MVP, size bounds, no automatic arbitrary downloads, plain text and safe link schemes |
| Retention/privacy | Operator-configured retention, content minimization, controlled deletion and auditable non-content tombstones |
| Data loss | PostgreSQL backups plus a tested restore; Temporal reconciliation and replay against saved application truth |

Audit admission, rejection, filing, folder creation/merge, review, settings, credential use references and retention execution. Record last delivery, last successful processing, backlog age, processing latency, waiting reasons, model usage and daily spend. Threshold alerts belong in Rori's event center. Source trust and model confidence remain separate signals.

## Dependency-ordered backlog and release gates

| Work | Dependency | State | Exit condition |
| --- | --- | --- | --- |
| WRK-000013 / WRK-000096 — architecture and backlog | Saved user brief | Plan prepared; native continuation paused; external handoff requires review | All planning criteria covered; owner reviews the design |
| TGI-01 — schema + authenticated delivery receipt | Reviewed plan | Implemented locally; awaiting review | Accept one authorized fixture once; outbox/event/item recover after process restart; two-organization tests pass |
| WRK-000014 — Telegram transport and ingestion | TGI-01, bot secret and permitted sources | Manual-first polling implemented; user-owned bot setup and real delivery verification pending | Signed-off configuration; webhook/polling contract, duplicate delivery and source-denial checks pass |
| WRK-000015 — bounded AI classification | TGI-01, working provider | Not implemented | Strict schema, saved request/response, malformed/refused output and quota recovery verified |
| WRK-000016 — folder routing | Classification + internal-folder policy | Not implemented | Concurrent creation, ambiguous matches, foreign IDs and stale approval denied correctly |
| WRK-000017 — Latest and detail UI | Typed item/query APIs | Manual-first collection, tags, full search, history and Markdown export implemented; AI filing outside pilot | Authenticated desktop/mobile E2E covers receive → classify → file/review |
| WRK-000018 — review, source controls, retention | Routing + Latest | Not implemented | Role matrix, source revocation, deletion and historical provenance tested |
| WRK-000019 — recovery, operations, deployment | All preceding gates | Not implemented | Restart/outbox/crash matrix, restore check, observability, separate app health/access and release evidence |

**Current manual-first pilot:** migration 50 retains durable receipts and edit history, upgrades legacy pending items to saved with migration events and stops scheduling unimplemented classification commands. Polling bot credentials are encrypted and require explicit activation. Manual tags, full keyword search, bounded Markdown exports and an IncomeManager-linked validation ledger are implemented. A real bot, real interview evidence and two weeks of real tester use still need setup and observation. AI results and automatic filing remain outside this pilot.

Unit tests cover secret comparison, IDs/decoding, normalization, schema validation and routing ambiguity. PostgreSQL integration covers RLS, duplicates, conflicting deliveries, edits, folder races and atomic events. Workflow/replay tests cover worker death before/after saved output, outbox redelivery, retries, quota waits and cancellation. Browser E2E covers roles, filtering, review binding, safe rendering and mobile keyboard use. A real-bot smoke test uses an owner's permitted test chat; no messages are sent to others as a side effect.

## What is missing before use

The local manual-first implementation now includes encrypted bot setup, explicit polling controls, intake, tags, full search, history, export and the validation ledger. Before a real pilot, the owner must create the bot, verify an authorized delivery, conduct five interviews and enroll three consenting testers with a reachable authenticated HTTPS Inbox. Stars payments, automated classification/folders, consumer authentication, self-service retention/deletion and paid-release production certification remain additional work. A public webhook is not needed for local polling. This project remains separate from Radar, Fly-Brain, Investment and Rori’s dashboard.

See [Alien Agents](alien-agents.md) for continuation and review, [API selection and usage](api-selection-and-usage.md) for providers, and [hosting separation](hosting-and-project-separation.md) for independent deployment.
