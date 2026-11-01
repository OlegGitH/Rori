# World Future Radar

World Future Radar is an independently built and deployed web application that
Rori tracks as a project. It uses the Rori Go API and PostgreSQL records as
its current data plane, while keeping its browser session, navigation, health,
container image, and release lifecycle separate from Mission Control.

Milestone 1 provides a complete vertical slice using a versioned seed dataset.
It demonstrates the final data boundaries and user journeys without claiming
that seeded records are live intelligence.

## Start here

Open `http://127.0.0.1:3100/login` and sign in with a Rori personal access
token. Mission Control at `http://127.0.0.1:3000/dashboard` shows the app health,
record counts, latest report, project delivery records, and external links.
The overview answers five questions:

1. Which domains are strengthening or weakening?
2. Which events have the greatest estimated systemic importance?
3. Which forecasts changed confidence?
4. What evidence supports or contradicts each forecast?
5. What should an analyst watch next?

The analytical catalog is identified as `seeded_milestone_1`. The separate science
edition contains source-backed editorial drafts; publisher-feed cards show saved
source checks. Scheduled ingestion and automatic long-form publishing are not
implemented.

## Operational screens

| Radar route | Purpose |
| --- | --- |
| `/radar` | Global domain radar, key developments, forecast changes, and weekly briefing |
| `/radar/[topic]` | One domain with its events, signals, trends, and forecasts |
| `/events` | Searchable persisted event registry |
| `/events/[id]` | Fact/analysis separation, scoring, provenance, sources, unknowns, and related forecasts |
| `/predictions` | Explicit, testable forecast registry |
| `/predictions/[id]` | Append-only confidence history, evidence for/against, assumptions, and falsification conditions |
| `/timeline` | Chronological event view with domain filtering |
| `/changes` | New, strengthened, weakened, invalidated, and confirmed forecast revisions |
| `/reports/weekly/latest` | Immutable weekly report and watch list |

Links accept stable IDs, readable references, or slugs where the underlying API
supports them. For example, the enterprise agent-control forecast can be opened
with its slug at `/predictions/enterprise-agent-control`.

## Data and truth model

PostgreSQL stores domains, sources, events, event-source links, entities,
signals, trends, forecasts, forecast relations, forecast updates, evidence,
outcomes, weekly reports, watchlists, and analysis runs.

Every event separates:

- **FACT** — verified observations represented by the stored source record.
- **REPORTED_CLAIM** — a statement attributed to its publisher.
- **ANALYSIS** — interpretation derived from observations.
- **FORECAST** — an explicit, testable statement about a future outcome.
- **UNCERTAIN** — material that cannot currently be resolved.

Source records retain publisher, URL, publication and retrieval timestamps,
credibility class, primary/secondary classification, independence group, quoted
fact, and archive hash. Multiple articles sharing one independence group must
not be treated as independent confirmation.

Forecast updates are append-only. Each update records the prior confidence,
new confidence, status, reason, opposing evidence, and timestamp. Published
weekly reports are also append-only.

## Go API

All endpoints require the normal Rori bearer token.

| Method and path | Response |
| --- | --- |
| `GET /v1/radar?period=7d` | Aggregated overview and domain state |
| `GET /v1/radar/events` | Filterable event list |
| `GET /v1/radar/events/{id}` | Event detail and provenance |
| `GET /v1/radar/forecasts` | Filterable forecast list |
| `GET /v1/radar/forecasts/{id}` | Forecast, history, evidence, and relations |
| `GET /v1/radar/forecasts/{id}/history` | Append-only confidence history |
| `GET /v1/radar/timeline` | Chronological events |
| `GET /v1/radar/changes?period=7d` | Grouped forecast changes and surprises |
| `GET /v1/radar/topics/{slug}` | Domain overview |
| `GET /v1/radar/reports/weekly/latest` | Most recent immutable weekly report |

Supported periods are `24h`, `7d`, `30d`, `6m`, and `1y`. List endpoints accept
bounded `limit` and `offset` parameters. Relevant lists support `domain`,
`status`, `classification`, `horizon`, and `query` filters.

## Current boundary

Milestone 1 uses persisted, realistic seed records. It does not fetch or update
external sources. The next milestones add source ingestion and clustering,
structured AI analysis, human-reviewed forecast updates, calibration,
notifications, graph exploration, semantic search, and simulation. Until those
systems are connected, `next_analysis` remains empty and the UI never labels the
seed dataset as live.

## Application boundary

| Component | Responsibility |
| --- | --- |
| Radar web app (`radar`, port 3100) | Product navigation, authentication cookie, intelligence screens, report rendering, and health endpoint |
| Mission Control (`console`, port 3000) | Project board, objectives, implementation tasks, aggregate product health, counts, reports, and links |
| Go API (`api`, port 8080) | Authenticated typed radar endpoints and project records |
| PostgreSQL | Durable radar records, reports, project state, missions, results, and audit events |

The two browser applications use separate HTTP-only cookies. They validate the
same personal access token against the Go API. A Radar login never exposes the
token to client-side JavaScript.

## Operator checks

After deployment:

1. Open `http://127.0.0.1:3100/radar` and confirm the dataset notice is visible.
2. Open a top development and inspect its source lineage.
3. Open its related forecast and verify the confidence-history chart.
4. Open `/changes` and confirm the confidence delta matches forecast history.
5. Restart PostgreSQL, the API, Radar, and Mission Control without removing volumes; the
   same records and references must remain available.

## Science edition and longer reading

Open **Science & discoveries** in the separate Radar application, or visit
`/science`. Filter by physics, quantum, space, biology, health, neuroscience,
materials, chemistry, energy, Earth/climate or AI. Select a card to read the full
article. The overview also links to the three latest saved deep reads.

Each article shows its readable `SCI` reference, revision, actual word count,
reading time and saved source-check date in UTC. The reading guide jumps to
sections; citations jump to the reference they support. Original references open
in a separate tab. Articles explicitly separate reported findings, background
and editorial analysis. A university announcement is not independent replication.
Restricted papers are labelled; their full text is not represented as reviewed.

The first science edition contains 12 source-backed drafts, including three
features of over 1,000 words. It covers quantum measurement, heat transport,
astronomy, biology, health, neuroscience, materials, energy and climate-related
research. This is selected coverage, not a comprehensive or continuously live
science monitor. Source publication dates differ from check dates. Older research
is identified as background or by its original date, not repackaged as breaking
news. **Editorial review remains pending.**

### Persistence and updates

Articles are private to the authenticated organization and associated with its
Radar project. Bodies, source metadata and citations live in PostgreSQL.
`radar_articles` holds stable identity and `radar_article_versions` holds immutable
revisions. Both tables enforce row-level organization isolation. A save commits
its revision and audit event together. Reusing the same operation key and payload
returns the same revision; changed content with that key conflicts. New revisions
require the current `base_version`, preventing lost updates. RSS refreshes never
overwrite article history.

Additive authenticated API routes:

| Operation | Route |
| --- | --- |
| List/filter articles | `GET /v1/radar/articles?discipline=physics&query=heat&limit=50` |
| Read current article | `GET /v1/radar/articles/{slug}` |
| Read saved revisions | `GET /v1/radar/articles/{slug}/history` |
| Save a draft/revision | `POST /v1/radar/articles` |

Writes require an administrator or operator with write permission. Viewers can
read. Alien guest tokens can submit their task checkpoints and reports only;
they cannot use the article administration API or accept their own reports.
The local edition import is an explicit owner-authorized setup operation, separate
from guest reporting. It does not call a paid model or accept a review.

### Science source collection

Approved feeds now include NASA's current RSS endpoint and MIT topic feeds for
physics, neuroscience, materials, biology, chemistry, energy and climate, alongside
BBC world/technology/science. Feed results are selected across disciplines before
recency sorting, so a busy category cannot take all 24 places. Failed feeds do not
remove results from successful feeds. Generic words such as “model” no longer
classify a physics or climate story as AI.

The existing **Search and update** action still collects source cards and submits
Rori analysis. A successful feed check does not prove the associated model run
succeeded. This change does **not** automatically generate or publish a long-form
article for every RSS item. Future editions need source review and an explicit
article save. No timer, cloud deployment or new provider subscription is added.

### Repeatable local import

`artifacts/radar-science/science-edition.json` is the reviewed-source draft packet.
`python3 artifacts/radar-science/import-edition.py` imports that exact packet through
the local authenticated API with stable operation keys. Repeat imports are safe.
Do not regenerate check timestamps and reuse old keys; a changed packet requires
a new key and, for existing articles, the current base version. The importer never
prints credentials. All draft content and check dates remain inspectable in the
saved edition receipt.

## Signal limits and demonstration data

The overview and saved-developments ticker now identify the analytical catalog as demonstration data, matching the detail pages. There is no live pulse on catalog entries. Catalog revision counts do not measure global stability, and no previous world baseline is inferred. Confidence and impact are editorial, uncalibrated scores. Consequence chains use domain templates, not fresh agent findings. Publisher-feed cards and science drafts retain separate source and review labels. See [Understand signals, scores and limits](understanding-signals.md).

## Editorial review and publication — 0.2.0

Science article details now include an **Editorial workflow** and immutable review trail. Every decision is bound to an exact revision and content SHA-256.

1. **Check source availability** requests the saved URLs through Rori's organization egress policy. It captures response status, check time and a bounded response hash. A blocked, inaccessible or timed-out source remains unavailable. No check claims that a reachable page supports the article.
2. Open the original sources and inspect each cited statement. Record whether the source supports it or provides only limited support, with a note. Contradictions or unchecked citations prevent verification.
3. Add a decision note and **Save human editorial verification**. This records your assessment; it is not independent scientific replication or peer review.
4. **Approve publication** publishes the exact verified revision in your saved organization edition. A service/guest agent cannot approve publication. Public deployment remains separate work.
5. Use **Withdraw publication** or **Request corrections** when needed. Changing the article creates a new revision with review pending; prior approval never carries onto changed content. Historical published revisions and their decisions remain inspectable.

Source-check results and human editorial decisions are separate journal entries. Original news-feed entries remain unverified supplied material until reviewed. This release does not invent automatic factual certainty, scheduled long-form generation, publisher access or independent replication.
