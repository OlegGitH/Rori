# Investment Idea Lab

Investment Idea Lab is a **separate private application** managed as a Rori project. It helps you collect investment hypotheses and examine their reasoning, evidence, uncertainty and downside. It cannot place orders or guarantee a return.

## First release

**Starting budget and strategy:** in Mission Control, open **Documentation → Investment pilot (PLN)**. It proposes 250 zł/month for a private daily-data research pilot, 10,000 virtual zł for paper testing, and no initial broker deposit. The plan is a proposal; subscriptions, live orders and budget enforcement are not enabled by saving it.

| Capability | Status |
|---|---|
| Pattern, strategy logic and investment idea cards | Implemented |
| Complete card intake, search, type filters, source details | Implemented |
| Per-card connection, model, sync and confidence details | Implemented; current cards are unconnected and unassessed |
| PostgreSQL persistence through authenticated Rori API | Implemented |
| Project work, durable context, scoped Alien Agent report | Implemented |
| Illustrative long-only risk calculator | Implemented; uses your assumptions |
| Official Alpaca market-data MCP launcher | Prepared; credentials and live verification required |
| Alpaca / Trading 212 account connections | Implemented read-only account adapters; your broker keys and account eligibility required |
| Alpha Vantage / IBKR connections | Documented options; not integrated into this application |
| Native AI research submission | Implemented through Rori durable runs; actual model completion requires available provider credit |
| US/European watchlist and Twelve Data daily-data adapter | Implemented; your market key and exchange entitlement are required |
| Economic news and speaker headlines | Fed/ECB RSS connected; publication and refresh times recorded |
| Strategy library and descriptive technical index | 40 definitions; eleven daily observations implemented; none backtested |
| Historical backtesting and paper execution | Planned |
| Live trading and money movement | Outside this release; no execution endpoint exists |

The initial market scope is stocks and ETFs. This is a starting assumption, not a recommendation to purchase any asset. Example cards are explicitly labeled research templates. There are no invented quotes, returns, confidence scores, backtest results or connected-provider badges.

## Market terminal

The homepage is the investment terminal. Your original cards and Alien Agent reports are at **Ideas & research reports** (`/research`). Existing records are preserved.

### Connect stocks and ETFs

1. Get a key from [Twelve Data](https://twelvedata.com/). Confirm the exact exchanges, symbols, quotas, delay and display rights in your subscription. European coverage can require additional entitlements.
2. In Mission Control, open **Administration → Credential Vault**, select **Twelve Data · market research**, and store the key. Only administrators manage secrets. This is a market-data key, not an LLM credential.
3. In this application, open **Data & AI connections → Configure workspace**. Select the saved key's label.
4. Add stocks or ETFs with an explicit region and the provider's exact symbol and exchange identifier. Up to twelve instruments are supported. Defaults are a starting list, not recommendations.
5. Select a strategy and research executive, then **Save workspace settings**.
6. Select an instrument and press **Refresh daily data**. This tests access by actually requesting that instrument's last 60 daily OHLC observations. Missing keys, wrong exchange entitlements, rejected keys and exhausted quotas remain visible. Errors never replace missing data with demo prices.

Each successful refresh stores an immutable snapshot with its currency, exchange, observation dates, retrieval time and stable `WRK` reference. Repeated delivery of a saved refresh key reuses its record. Requests reuse the most recent snapshot for one minute. Changing settings creates a new saved configuration; refresh again to attach observations to that version. No arbitrary endpoint or broker action can be invoked.

**This adapter is daily data, not a real-time trading feed.** Exchange delay, corporate-action adjustments and distribution rights depend on Twelve Data. The chart displays actual supplied daily bar closes, with no inferred intraday quotes. The latest session may still be forming; its reported close is an observation, not a guaranteed final settlement price. Key material stays in the encrypted server vault; the browser receives only credential IDs and labels.

### Read the technical index correctly

The `daily-trend-momentum/v1` index assigns 25 points to each condition:

- Latest close above the 20-session simple moving average.
- 20-session average above the 50-session average.
- Positive close-to-close momentum over 20 sessions.
- Wilder RSI14 between 50 and 70, inclusive.

At least 50 valid daily observations are required. An index of 75 means three conditions hold. It is **not a 75% chance of profit**, investment confidence, a target return or a buy/sell instruction. Fundamentals, dividends, costs, FX, volatility-adjusted comparison and calibration are not included. A stock and an ETF can have identical technical readings while having very different underlying risks.

The selected strategy is evaluated separately. Eleven methods produce descriptive daily observations: **20 / 50-day trend**, **RSI reversal**, **20-session breakout**, **EMA 12/26 trend**, **MACD 12/26/9**, **Bollinger 20/2**, **fast stochastic 14/3**, **Wilder ATR 14**, **doji geometry**, **engulfing-body geometry**, and **hammer/shooting-star geometry**. The other catalog entries are research definitions, with data requirements and risks; no historical performance is implied. **Monaco** and **Dracula** are custom trading strategies awaiting your source and exact instrument, timeframe, entry, exit, sizing and invalidation rules. They cannot be submitted for analysis until defined. The catalog is extensible and does not claim to contain every existing strategy.

### Follow economics and key speakers

The **Economic wire** and **Economics & influential voices** show official [Federal Reserve feeds](https://www.federalreserve.gov/feeds/feeds.htm) and [ECB releases, speeches and interviews](https://www.ecb.europa.eu/home/html/rss.en.html). The open page checks these sources every minute for operators/administrators. Viewers read saved records. **Check latest news** also performs a bounded refresh; data checked within one minute is reused.

Publication time and last check are different and displayed in UTC. Each source has its own connected/unavailable state; success for one source does not imply that all sources succeeded. Up to 18 deduplicated recent headlines are saved per snapshot. All feed statuses remain visible when a source fails. The display is polling, not a push streaming wire.

**People** filters speeches and interviews. A person's name is displayed only when supplied in the source headline. No quote or sentiment is invented. Topics are keyword classifications; “why this may matter” is a research prompt, not proof that an event will move a particular stock. Open the linked source to inspect the actual statement. Broader earnings calls, fund managers, corporate executives and real-time wire services remain unconnected; Alpha Vantage's official MCP is documented as an alternative for that scope.

### Ask Rori to analyze saved observations

**Run AI research** submits a real durable Rori work item and run. It requires a saved instrument snapshot and a defined strategy. Source record IDs, configuration version and strategy description are frozen into the work brief. The selected OpenAI executive must support function tools; automatic selection uses Rori's policy. Each strategy can override its coordinator, research agent and independent critic. Automatic roles inherit the organization's routing policy. The exact setup, rules and model routes are frozen at submission; future edits do not change existing runs.

The UI polls the actual run every three seconds and displays its result or error. Closing the browser detaches; it does not cancel. Inspect the linked Mission Control run for specialist jobs, saved evidence, token usage and cost. Quota failures, `waiting_provider` and exhausted model profiles are shown honestly; submission is not proof of successful inference. The current provider-credit blocker must be resolved before native model completion can be claimed. AI conclusions are research proposals and cannot authorize trades.

## Use the board

1. Open the application and sign in with an organization-scoped Rori personal access token.
2. Choose **New research card**.
3. Select **Pattern**, **Strategy logic** or **Investment idea**.
4. Specify the market universe, horizon, hypothesis, reasoning, evidence and gaps, downside, invalidation condition and next check.
5. Optionally add up to eight HTTPS references. Do not include credentials in links.
6. Save. The card becomes a durable work input in this project, with its own `WRK` reference and audit event.
7. Inspect the card to read the full research and open its sources. A source link is user-supplied evidence, not independent verification.

This release supports immutable card submissions; submit a new card for a revision. Status remains **Research**. Saving a card does not run an LLM, approve a decision, create an order or start a backtest. Closing the browser does not remove saved cards. The board displays the latest 100 submissions.

### Card monitoring: connection, model and confidence

Every research box includes a status button. **Hover** to inspect it, use **keyboard focus** and Escape, or **tap** on mobile to keep the details open. Tap again, use the close button, or tap outside to dismiss it.

| Detail | Meaning in this release |
|---|---|
| Market data | **Not connected**; preparing an MCP launcher does not establish a connection |
| Model / model status | **Not run**; no financial analysis has been executed for these cards |
| Last successful sync | **Never synced** until a data adapter saves an actual successful market-data sync |
| Last analysis | **Not run** until a financial analysis is saved |
| Price-rise probability | **Not assessed**; needs a calibrated assessment for the stated horizon |
| Probability change | **No comparable history** until comparable prior and current assessments exist |
| Analysis confidence | **Not assessed**; this describes support for the analysis, separately from price-rise probability |
| Status checked | Time Rori read the monitoring record, in UTC; this is **not** a market-data sync |

Opening the details reads the authenticated status API. Successful reads are cached within that card for 30 seconds; reopening afterward checks again. Hovering does not run a model, query a broker or incur a provider request. An API outage shows **Status unavailable** and retains only explicitly identified last-known details. The current backend reports unknown values as null, rather than supplying invented scores, model names or dates. A connected badge requires a recorded successful sync. Revisions and analysis histories are future work.

Higher price-rise probability and stronger evidence confidence are different claims. A future percentage must have a documented method; a language model's self-reported confidence alone is not a calibrated probability of investment returns. These indicators cannot guarantee a profit.

### Continue work with an Alien Agent

The homepage explains the three steps: save a question, assign research, and review evidence. **Proposals & reports** shows up to ten recent Alien assignments linked to this project's research cards. It displays the actual saved status, report summary and next checks, with a link to the exact Rori task. Expand **Read full research report** to see the saved contribution and any included source links. Choose **Refresh task status** to reload saved state; this does not invoke a provider or sync market data.

**Awaiting your review** means a report was submitted, not accepted. **Handoff accepted** means an authorized user reviewed it, not that a strategy's returns were validated. **In progress** is a persisted task state; open Rori for lease freshness. A partial outage is shown explicitly rather than implying there are no tasks. External costs remain unmeasured unless reported. The separate status panel on each card continues to describe market sync and financial confidence.

For hosted installations, set the server's `JARVIS_CONTROL_URL` to your Mission Control origin so project and handoff links open the correct website.

An unavailable native model provider does not stop an already connected external assistant from taking an assigned task. In **Rori → Alien Agents**, select a guest with this project grant and assign the saved work item. The assistant claims it, reads the pinned project rules, saves checkpoints and reports the result for your review.

Use a bounded research question with source references, opposing evidence, uncertainty, downside and an invalidation condition. Native results cite saved run/job/evidence IDs. External results cite ALT task, entry and artifact references. External usage is shown separately as client-reported; unmeasured tokens and cost stay unknown.

A report does not automatically update a research card, mark a native workflow completed, adopt a decision or authorize trading. Market sync and financial confidence remain unassessed until supported by actual recorded data and a reviewed method. The current card UI has no automatic Alien-report-to-analysis import.

The first provider-outage continuation was completed as **ALT-000012**; **ALT-000013** delivers the bounded research orchestration contract for **WRK-000032**. Inspect them in Mission Control before accepting the handoff. Read the [Alien Agent guide in local Mission Control](http://127.0.0.1:3000/docs/alien-agents) for connection, recovery, successor handover and permission details. For a hosted installation, open **Documentation → Alien Agents** on your Mission Control domain.

### First research proposal

**WRK-000042 — Does a sector ETF actually add diversification?** is the first assigned source review, saved as **ALT-000015**. Open **Proposals & reports → Read full research report** on the idea board to see its evidence, counterarguments, source links and data requirements. It awaits human review in Rori.

This first run establishes a research checklist from SEC Investor.gov education. It does not compare specific funds: current holdings, prices, returns and financial probabilities remain unassessed. The sources share one publisher, and the older bulletins are general guidance rather than fresh signals. The next investigation needs two exact funds/share classes and dated issuer disclosures. You can review the handoff, request a different question, or assign that next read-only comparison. No trade is started by any of these steps.

### Risk calculator

Enter your own capital, risk percentage, assumed entry price, assumed stop and total fees. The calculator caps shares by both available capital and planned loss. It assumes long-only whole shares, no leverage and a fill at the assumed stop. Actual losses can exceed the plan because of price gaps, slippage and additional costs. If fees alone exceed the risk budget, zero shares fit that budget. The calculator is not connected to market quotes.

## Start locally

The application uses the existing `web/node_modules` installation. It does not require a second npm install or change the Radar/Fly-Brain application.

```sh
cd web/investment-lab
export JARVIS_API_URL=http://127.0.0.1:8080
export INVESTMENT_PROJECT_ID=<saved-project-id>
npm run dev
```

Open **http://127.0.0.1:3400**. The source-built Go API must include `internal/api/investment.go`. The bootstrap script's saved manifest is at `artifacts/investment-lab/manifest.json`. The current project is `PRJ-006`; the manifest contains its opaque ID. Never use a project from another organization.

The application stores its token in a separate `investment_access` HTTP-only, SameSite Strict cookie, with an eight-hour browser lifetime. The Go API still checks credential expiry, revocation, membership and authorization on every call. State-changing browser requests require a matching Origin. Tokens are not stored in client JavaScript or local storage. Do not deploy the local bootstrap token to a public site.

## Connections and where to get access

### Browser extension compatibility

Grammarly can add `data-new-gr-c-s-loaded` to the page body before React loads. The application tolerates these body attributes with a narrowly scoped hydration setting; page content is still checked normally. If an old development warning remains open after updating, reload the page. A different mismatch inside a form or card still needs investigation.

### Alpaca — prepared local market-data MCP

- [Official MCP documentation](https://docs.alpaca.markets/us/docs/trading-api-mcp)
- [Official server repository](https://github.com/alpacahq/alpaca-mcp-server)
- [Account and API keys](https://app.alpaca.markets/)
- [Paper account and data entitlements](https://docs.alpaca.markets/us/docs/paper-trading)
- [Install uv/uvx](https://docs.astral.sh/uv/getting-started/installation/)

`scripts/investment-mcp.sh` pins **alpaca-mcp-server 2.3.2**, forces paper mode and enables only **stock-data,news**. Do not enable `account`: that group includes an account-configuration update tool. `trading` and `watchlists` also contain mutation tools. Paper mode alone is not a read-only control.

Provide `ALPACA_API_KEY` and `ALPACA_SECRET_KEY` to the MCP process from an OS secret store or protected server environment. Do not paste them into a card, chat, committed config, browser code or URL. The launcher deliberately does not source Rori's `.env` or pass its administrator token to the MCP child. MCP clients often do not inherit your interactive terminal environment; configure their secure process environment explicitly.

`config/investment-mcp.example.json` is an **inactive template**, not installed client configuration. Replace its absolute path in the MCP client you choose. A local MCP client connects by stdio; this does not automatically connect the separate web application or Rori workers. A production gateway adapter, vault credential references and per-tool enforcement remain follow-up work.

After credentials are configured:

1. Discover tools and confirm there are no order, account-update, liquidation or watchlist mutation tools.
2. Request one stock snapshot or historical bar series through your MCP client.
3. Confirm the provider timestamp, feed, request outcome and subscription entitlement.
4. Record the result in Rori before presenting the connection as operational.

Paper-only accounts have limited market-data entitlements, including IEX stock data. Data availability and redistribution rights depend on the subscription and exchange terms. A successful authentication does not prove access to every feed.

### Alpha Vantage — official research MCP option

- [Get an API key](https://www.alphavantage.co/support/#api-key)
- [Official MCP](https://mcp.alphavantage.co/)
- [API documentation](https://www.alphavantage.co/documentation/)

Use for market data, fundamentals and indicators. Its published standard free quota is **25 requests/day** as checked on 7 October 2026; real-time and delayed US stock feeds may need a paid entitlement. Treat vendor MCP URLs that embed keys as secrets: do not save them in cards or logs. This release links to setup instructions; it has not registered or authenticated an Alpha Vantage connection.

### Interactive Brokers — portfolio-aware MCP option

- [Official connection guide](https://www.interactivebrokers.com/en/trading/ai-integrations.php)
- Official remote MCP endpoint: `https://api.ibkr.com/v1/api/mcp-public`

IBKR documents broker-hosted authorization, portfolio analysis and draft trade instructions. Instructions do not automatically become orders; the user reviews and submits them in IBKR. Connecting this endpoint is a separate account-consent operation. Rori must additionally enforce a read-only tool allowlist before importing portfolio data. OAuth/session lifecycle, regional eligibility and secure token storage are not implemented by this first release.

TradingView charts can be useful links, but its broker integration API is not a personal market-data API. Do not assume arbitrary chart scraping is licensed data access.

## Persistence and public API

| Operation | Route |
|---|---|
| List latest 100 project cards | `GET /v1/projects/{id}/investment-ideas` |
| Save card | `POST /v1/projects/{id}/investment-ideas` |
| Read card | `GET /v1/investment/ideas/{id}` |
| Read card monitoring | `GET /v1/investment/ideas/{id}/status` |
| Read market workspace and snapshots | `GET /v1/projects/{id}/investment-workspace` |
| Save immutable workspace configuration | `POST /v1/projects/{id}/investment-workspace` |
| Refresh one configured instrument | `POST /v1/projects/{id}/investment-workspace/market` |
| Refresh economic sources | `POST /v1/projects/{id}/investment-workspace/news` |
| Submit saved instrument research | `POST /v1/projects/{id}/investment-workspace/research` |

Monitoring is a server-owned read model. It cannot be set by card submissions or Alien guests. Reads validate organization ownership, with cross-organization IDs returning 404. The separate application forwards this through `GET /api/ideas/{id}/status` using its HTTP-only cookie; neither route exposes provider secrets.

POST requires `Idempotency-Key` and `{title, content}`. Content contains `kind`, `universe`, `horizon`, `hypothesis`, `logic`, `evidence`, `risks`, `invalidation`, `next_check`, `sources` and `origin`. Each research field is required and bounded. Origin is `manual` or `example`; clients cannot claim an independently verified/live origin.

The typed repository reuses organization-scoped `work_items` inputs with source marker `investment-idea-lab/v1`. Existing transactional `CreateWork` writes the record, scoped idempotency key and audit event together. No new schema or parallel database is introduced. Existing forced RLS and organization context apply. Cross-organization parents/lookups return 404. Malformed generic work inputs using this marker are excluded from the board; the marker is a format discriminator, not a security permission.

Admins and operators may create cards; viewers may read. Alien guest tokens remain restricted to the guest task protocol and cannot call investment mutations. Implementation claims from an Alien report stay **awaiting review** until a user accepts them.

## Remaining release work

1. Supply a market-data key and verify actual US/European entitlements; the fixed read-only REST adapter is implemented. Register a governed MCP connection separately before claiming MCP tool enforcement.
2. Define Monaco/Dracula rules and validate the eleven implemented observations against licensed historical data. Add calibrated confidence only after measured validation.
3. Complete native research with available model credits; verify saved citations and actual usage. Expand corporate/earnings-call sources without inventing statements.
4. Add historical testing with corporate-action handling, out-of-sample splits, fees, slippage, leakage and survivorship-bias checks.
5. Add durable paper portfolios, independent review, and versioned research histories if needed.
6. Deploy this application separately, e.g. `invest.yourdomain.com`, with TLS, organization authentication, its own image/release boundary and restricted API access. Local localhost links must be replaced with deployed Mission Control URLs.

Live trading requires an additional reviewed scope, broker eligibility checks and durable exact-action approval enforcement. It is not enabled by adding an API key.

## Verification

```sh
go test ./internal/state ./internal/api -run 'TestInvestment' -count=1
python3 -m unittest discover -s scripts/tests -p test_investment_mcp.py
cd web/investment-lab
npm test
npm run typecheck
npm run test:e2e
```

PostgreSQL integration tests require an isolated `TEST_DATABASE_URL` and `JARVIS_DB_PASSWORD`; do not point the test harness at the owner's application database. Browser tests require the app/API running and `JARVIS_E2E_TOKEN`. The generated HTML report states which checks ran, which were skipped and whether external credentials were available.

## Economic news impact agent

Open **Economics & influential voices** and choose **Analyze impact** on a news card, or **Analyze latest news** for up to six previously unanalyzed items. This submits a real, durable Rori research task. Closing the page detaches from the task; it does not cancel it. The model selection and specialist routing come from your saved workspace and Rori policy. Actual tokens and cost are available through the card’s **Run, sources & cost** link.

Each task freezes the selected Fed/ECB headlines, publication dates, source links, watchlist, model selection, and captured article excerpts in private PostgreSQL records. Supporting inputs have stable `WRK` references. The existing Temporal workflow runs the executive, research specialist and automatic critic. News runs freeze a narrower tool schema: specialist report submission only, with no device, filesystem, code execution or model-side external retrieval. Article capture is limited to a 1,800-byte excerpt. No new trading authority is granted. Source text is treated as untrusted material.

### Reading the score

A completed, schema-valid answer with an accepted independent research critic review can display:

- **Potential impact (0–100):** estimated economic materiality, not a predicted stock-price percentage or expected return.
- **Affected exposures:** sectors, asset classes, currencies, rates, economies and supported stocks/ETFs from your frozen watchlist, with a direction and an explanation of the transmission mechanism.
- **Evidence confidence (0–100):** subjective support from the supplied material. It is not a calibrated probability. Headline-only assessments are capped at 40.
- **Time horizon, rationale and counterargument:** what could happen, when, why, and what could invalidate the interpretation.
- **Evidence and execution links:** the captured source, its record reference and check time, plus the actual Rori run.

The agent assigns four integers from 0 to 4. The server validates them and calculates:

`round((breadth + severity + likelihood + surprise) × 6.25)`

| Factor | 0 | 4 |
| --- | --- | --- |
| Breadth | No demonstrated exposure | Cross-market or system-wide |
| Severity | No demonstrated consequence | Major systemic disruption |
| Likelihood | Unsupported | Already realized in the supplied evidence |
| Surprise | Routine, anticipated, or no expectation evidence | Exceptional documented shock |

Intermediate values represent progressively stronger evidence of that dimension. Labels are Limited (0–20), Modest (21–40), Meaningful (41–60), High (61–80) and Systemic (81–100). These are a versioned research rubric, not a historically calibrated forecasting model. Publication age, missing expectations, omitted article sections and already-priced-in risk must be considered. **Price change is not measured.**

### Execution and failure states

- **Queued / Agent analyzing:** the durable run exists; no score is published yet.
- **Waiting for provider:** model access, credits, concurrency or backpressure prevents progress. Restore provider access in Rori; do not assume a completed result.
- **Submission incomplete:** the work was saved but run admission failed. Inspect the error; submitting again is an explicit new request after page reload.
- **Review not accepted:** the run ended without an accepted independent research review; its output cannot become a published score.
- **Report validation failed:** the answer was incomplete, used unsupported tickers/citations, or violated the score schema; inspect the run and request a new analysis.
- **Reviewed analysis:** the run finished, review was accepted, and the score schema passed. This does not certify that the forecast is true.

The UI polls active analysis status every three seconds and reconnects to saved tasks after reload. News-feed refreshes do not automatically create paid model runs. **Analyze again** explicitly creates a fresh assessment and may incur provider charges. An unchanged feed refresh preserves the existing analysis; a changed headline, publication date, watchlist or selected model requires a new assessment. Previously captured sources are immutable and reused; this release does not silently replace an article body if its URL’s contents later change.

### API contract

- `POST /v1/projects/{id}/investment-workspace/impact` with an `Idempotency-Key` and `{"news_ids":["saved-news-id"]}` submits 1–6 saved items and returns `202` with `run` and `work_id`.
- Repeating the same key and source-ID selection returns the same durable run, even after feed rollover or workspace-setting changes; changing the submitted source-ID selection returns `409`. A new key uses the currently saved workspace scope.
- `GET /v1/projects/{id}/investment-workspace/impacts` reads saved execution state and validated assessments. The workspace GET includes the same `impacts` list.
- Only administrators/operators can submit. Viewers can read. Organization/project scope is enforced by authenticated principal and RLS, and unsupported source IDs return `404`.
- Submission uses the existing run quotas, budgets, provider resilience, cancellation and durable outbox. Article reads are restricted to stored Fed/ECB URLs, have bounded size/time, and do not follow redirects. If article capture fails, the stored coverage is explicitly `headline_only`.

Corporate earnings, broad investor/social commentary, measured event studies, automatic recurring inference and trade execution are not connected by this module.

## Connect a brokerage account

Open **Broker accounts** (`/accounts`) from the investment sidebar. Alpaca and Trading 212 have implemented server-side adapters. These connections read balances and holdings; they are separate from Twelve Data quotes, model API keys, and the prepared MCP launcher. No account creation, orders or money transfers are available.

### Step 1 — Choose a broker and environment

| Broker | Environments | Current implementation |
|---|---|---|
| Alpaca | Paper / live | Account and positions API reads |
| Trading 212 | Demo / live | Account summary and positions API reads |
| Interactive Brokers | Gateway / approved OAuth integration | Documentation only; connector planned |

Use a simulated account first. A live connection reads an existing real account and requires explicit confirmation in the form. Brokerage eligibility and exchange access depend on the broker and your location.

### Step 2 — Get the broker key pair

**Alpaca:** open the [broker dashboard](https://app.alpaca.markets/), choose your paper or live account, and generate its API key ID and secret. Paper credentials and live credentials are different. Follow the [official getting-started guide](https://docs.alpaca.markets/us/docs/getting-started-with-trading-api).

**Trading 212:** in the broker application, choose **Menu → Settings → API (Beta) → Generate API key**. Enable **Account** and **Portfolio** read access; leave order/write permissions off. Copy the API key and API secret, which is shown once. Use the matching demo or live account. This public API supports Invest and Stocks ISA, not every account type. See the [official key-generation instructions](https://helpcentre.trading212.com/hc/en-us/articles/14584770928157-Trading-212-API-key) and [API reference](https://docs.trading212.com/api).

If you configure IP restrictions, use the backend’s stable outbound IP, not the IP of the phone or browser opening the dashboard. Cloud deployments may need fixed outbound networking.

**Interactive Brokers:** this form does not accept an IBKR password or a fabricated generic API key. The legacy Client Portal API uses a gateway session; the newer Web API uses a registered OAuth integration. See [IBKR’s Web API documentation](https://www.interactivebrokers.com/campus/ibkr-api-page/web-api/). Connecting that gateway is future work.

### Step 3 — Save the connection

An administrator with `credentials:manage` permission chooses the broker and environment, enters a descriptive name, and either selects an existing matching vault credential or enters the new key pair. Click **Save connection**. Secrets are encrypted by the existing Rori vault before PostgreSQL storage, cleared from the form after successful save, and never returned in API responses. Do not put keys in task text, screenshots, source control or support messages. Never enter your broker login password.

Key storage and connection creation are separate resources. If linking fails after the key was saved, retry using the saved credential; do not generate a new pair unnecessarily. If the network fails before the save response arrives, reload saved status and inspect Credential Vault before saving again.

Alpaca keys can carry broader broker-side trading authority. This application enforces a fixed GET-only account/positions surface; it does not make the key itself read-only at Alpaca. Prefer narrowly scoped credentials wherever the broker supports them.

### Step 4 — Verify and inspect

Click **Verify & sync**. A verified snapshot requires successful account and position responses; storing a key alone is never marked connected. The page shows the environment, masked account number, account currency, broker-reported value/cash, positions, last check, last successful sync and durable source reference.

Sync is manual. Checks are serialized per connection across API replicas and reuse recent results for at least 60 seconds, or longer when the broker supplies a rate-limit delay. This is a saved account observation, not streaming prices. At most 50 holdings are saved per snapshot; truncation is labeled. Trading 212 symbols remain broker-native and are not automatically mapped to market-data symbols. Position market values retain their reported currency; values are not aggregated across currencies or brokers.

A failed sync keeps the last good snapshot visibly historical. After 15 minutes, old observations are labeled stale. Missing financial values are not replaced with zero. “Last checks succeeded” counts saved successful checks, not continuously active broker sessions.

### Step 5 — Recover or disconnect

- **Key rejected:** check both values, the selected environment and broker-side revocation. To rotate a broker credential in Rori Credential Vault, use a JSON secret with the two fields `api_key` and `api_secret`, both from the same broker/environment. Then verify again; a key update invalidates previous connection verification.
- **Missing read permissions:** enable account and portfolio reads at the broker; orders are unnecessary.
- **Rate limited:** wait for the retry countdown. Account-level limits may include other applications using your broker account.
- **Blocked by network policy:** have the administrator allow the exact broker host in organization egress rules. Custom URLs and redirects are not accepted by the adapter.
- **Disconnected:** this connection stops future reads and retains historical records. Broker keys remain valid until you revoke them at the broker. Remove the encrypted copy in Rori Credential Vault when it is no longer used; revoking a shared key affects every connection using it. Reconnect by creating a new connection.

Saved holdings and balances are confidential organization/project records. Current access follows the existing organization roles, rather than a new account-owner ACL: viewers can read snapshots, operators can sync or disconnect linked accounts, and administrators can link/manage keys. Do not link an account if those organization members should not see it. These snapshots are not automatically submitted to an AI model.

### Operator API and storage

All paths are beneath `/v1/projects/{project_id}/investment-workspace/brokers`:

| Method/path | Purpose |
|---|---|
| `GET /` | Read saved connections, checks and last-good observations |
| `POST /credentials` | Admin: encrypt an API key/secret pair in the vault |
| `POST /` | Admin: link a matching credential; requires `Idempotency-Key` |
| `POST /{connection_id}/sync` | Operator/admin: perform bounded account and positions reads |
| `POST /{connection_id}/disconnect` | Operator/admin: stop future syncs; keep audit records |

Connection, sync and disconnect records use typed immutable `investment-market-broker-*/v1` work inputs, existing forced PostgreSQL RLS and transactional audit events. General work-intake requests cannot forge these trusted source markers. API payloads never contain decrypted keys or full account identifiers. The website displays up to the latest 100 saved connections. Migration 28 scopes active vault credential-label uniqueness to the organization; it preserves existing encrypted payloads and requires a forward fix for rollback. No order endpoint is added.


## A separate agent team for each strategy

1. Open **Strategies** and find the method or pattern. Use search and the family filter.
2. Choose **Configure agents & rules** on its card.
3. Select a **Rori coordinator**, **Research agent**, and **Independent critic**. You can use different specialist providers, including Claude and Gemini. The coordinator currently requires an OpenAI model with function tools.
4. Leave any role on **Automatic** to inherit the Rori routing policy. Only enabled, connected model profiles are selectable. A connected credential does not guarantee available quota, model entitlement or a successful future request.
5. Choose **Save strategy setup**. This saves a new durable version in this project; it does not call a model. Other strategies keep their own teams. Viewers can inspect setups but cannot change them.
6. Select the strategy, then **Save workspace settings**. Refresh the selected instrument's daily market data.
7. Choose **Run AI research**. Rori receives the frozen strategy definition, complete saved rules when present, market observation, input references and selected team. Follow the linked run for actual jobs, critic review, provider waiting, tokens and cost.

Manual role choices have no hidden fallback. Automatic roles retain their frozen policy fallback list. If a provider becomes unavailable, the run uses the existing durable provider-wait behavior; it does not switch an explicitly selected model. Retrying an acknowledged submission returns the original run, even if settings or profile availability changed. A new submission uses the latest saved setup.

A new strategy run is published as completed only when durable research and its accepted independent critic report exist. Missing or rejected review ends the run with an explicit failure and no published answer. This completion check does not change legacy run configurations.

Saving the team requires no extra API keys in this application. Configure and test provider credentials in Rori **Vault**, then enable the corresponding model under **Models**. These controls grant no new tools, broker-account access, buy/sell capability or financial-transfer authority.

### Monaco, Dracula and user-authored rules

These names remain user-defined strategies, with no invented trading rules. In the configuration dialog, enable **Save my complete strategy rules** and fill in all seven fields:

| Field | What to write |
| --- | --- |
| Rule source | Your rule document reference or an HTTPS source |
| Instruments & market | Eligible assets, exchanges and exclusions |
| Timeframe & session | Bar interval, session and evaluation timing |
| Entry conditions | Exact thresholds, confirmation and order assumptions |
| Exit conditions | Stops, targets and time-based exits |
| Position size & limits | Allocation/risk constraints and maximum exposure |
| Invalidation | Evidence that would reject the hypothesis |

Each field is required when saving rules, with a server limit of 700 bytes. A team can be saved without rules, but custom research remains blocked until the rules are complete. Supplied rules enable a reviewed research task. They do not install a backtest, live strategy evaluator or order executor. Rules and external content remain untrusted evidence, never execution authority.

### Calculation conventions and limitations

All calculations use saved ascending daily OHLC bars. EMA starts with an arithmetic mean, then uses alpha `2/(period+1)`; MACD subtracts EMA26 from EMA12 and uses EMA9 of that difference. Bollinger uses the last 20 closes and twice the population standard deviation. Fast stochastic uses a 14-bar high/low range and the mean of the last three %K values. ATR seeds with 14 true ranges including gaps, then applies Wilder smoothing. EMA/MACD observations require at least 50 bars; Bollinger requires 20, stochastic 16 and ATR 15.

Doji means a body at most 10% of the bar range. Engulfing requires opposite-direction bodies, full containment and at least one strictly wider boundary. Hammer-like geometry requires a nonzero body at most 30% of the range, a lower wick at least twice the body and an upper wick at most half the body; shooting-star geometry mirrors the wicks. These shapes do not establish a preceding trend, confirmation or reversal. Zero-range windows report an undefined calculation, and malformed or unordered bars are rejected.

Formula references: [Fidelity MACD](https://www.fidelity.com/learning-center/trading-investing/technical-analysis/technical-indicator-guide/macd), [Bollinger Bands](https://www.fidelity.com/learning-center/trading-investing/technical-analysis/technical-indicator-guide/bollinger-bands), [Fast Stochastic](https://www.fidelity.com/learning-center/trading-investing/technical-analysis/technical-indicator-guide/fast-stochastic), [ATR](https://www.fidelity.com/learning-center/trading-investing/technical-analysis/technical-indicator-guide/atr). Seeding, geometry thresholds and minimum history above are this app's explicit conventions.

The other 27 named or custom strategies remain research definitions with stated data needs. None of the 40 strategies is certified profitable or backtested by this release. Volume, fundamentals, portfolio history, intraday data and point-in-time corporate actions require additional licensed sources and evaluators.


## Recover a workspace after restart

A valid Rori token alone cannot select an Investment project. The app also needs its saved project ID and API connection. If sign-in succeeds but the board says **Investment workspace unavailable**, verify the connection before retrying model jobs or changing credentials.

From the repository root:

```sh
python3 scripts/configure-project-app.py --app investment
python3 scripts/configure-project-app.py --app investment --apply
```

The first command previews the selected active project. The second saves `INVESTMENT_PROJECT_ID`, `JARVIS_API_URL` and `JARVIS_CONTROL_URL` to `web/investment-lab/.env.local` with private file permissions. It preserves other local settings and never copies owner or provider credentials into the app. Restart the Investment frontend, then sign in again. New logins verify access to the configured project before creating a browser cookie.

For duplicate project names, pass `--project-id` with the intended saved ID. Remote API/control origins require HTTPS. The utility refuses redirects rather than forwarding its authentication to another host. It can also configure the existing `radar`, `income`, `science` and `mobile` Next applications when explicitly selected.

This connection check does not verify broker accounts, market prices, trading permissions or cloud deployment.
