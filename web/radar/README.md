# World Future Radar

Separate Next.js application on port 3100. Its authenticated server proxy reads
organization-scoped records from the JARVIS Go API. See
[the user guide](../../docs/world-future-radar.md).

## Feature status — 4 October 2026

| Feature | Status / data origin |
| --- | --- |
| Science library and reading pages | Implemented; saved editorial drafts, human review pending |
| Stable article IDs, revisions and source citations | Implemented; PostgreSQL, forced organization RLS |
| Source checks, publication dates and access levels | Implemented; explicit manual source review |
| Broad publisher RSS collection | Implemented; BBC, NASA, MIT science topic allowlist |
| Discipline balancing and classification | Implemented; bounded to 24 source cards |
| Analytical events and forecasts | Implemented demonstration catalog, labelled `seeded_milestone_1` |
| Automatic long-form generation after refresh | Not implemented |
| Independent scientific verification | Not performed by the article importer |
| Scheduled refresh and public editorial publishing | Not implemented |
| Separate app entitlements | Not yet certified |

## Local source preview

Start the existing persistent backend first. From this directory:

```sh
JARVIS_API_URL=http://127.0.0.1:8080 npm run dev
```

For a local deployment using a deliberately short bootstrap token, pass the same
`JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN` setting to this preview as to the backend.
Never enable bootstrap credentials in production. Normal browser credentials
remain HTTP-only cookies.

```sh
npm run typecheck
npm run test:unit
npm run lint
```

From `web`, with an authorized local test token in `JARVIS_E2E_TOKEN`:

```sh
node_modules/.bin/playwright test --config playwright.radar.config.ts
```

The browser suite includes existing forecast/reference journeys and new science
filters, saved revisions, source access labels, reload persistence and mobile
reading without horizontal overflow.

## 0.1.2 — 19 October 2026

Interrupted source checks now fail with a detached three-second cleanup deadline.
A new explicit refresh transaction expires only running checks older than two
minutes, preserving audit history and excluding active checks. The refresh proxy
allows the backend's 25-second search budget. Filter/detail reads are isolated by
request path, slow polls are serialized, and disposed reads cannot publish stale
results. Recovery does not schedule searches or provider calls on its own.

Source implementation is verified separately from restarting the local API or
publishing a release; see the portfolio execution report for deployment evidence.


## 0.1.3 — 21 October 2026

- Backend/database outages and failed project-policy checks are shown as authentication unavailable, rather than reporting a valid token as expired. Genuine credential, permission and rate-limit failures retain distinct responses.
- Authenticated portfolio smoke checks wait for chart resize observers before deciding whether a page overflows on mobile. A saved online flag alone is not a passing live check.

## Local 0.1.5 signal corrections

Catalog assessments are explicitly demonstration data; confidence is uncalibrated and source counts are not independent verification. Navigation prefetch is disabled so unused protected links do not consume identity quotas. The access proxy preserves rate-limit status and bounded retry metadata, while outages still fail closed. No authentication or quota check is skipped.

## 0.2.0 — 1 November 2026

Science articles now have source availability records, human editorial reviews, exact-revision publication/withdrawal and immutable review history. Source availability is not factual verification or scientific replication.
