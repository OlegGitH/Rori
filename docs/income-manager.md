# IncomeManager

IncomeManager is a **separate private application** for finding legitimate income
opportunities and turning one into a small, reviewable experiment. Rori tracks
its project, agent tasks, results, token usage and estimated AI cost.

## Open the application

Open the **IncomeManager** project in Rori’s project overview and choose its
website link. The local address is **http://127.0.0.1:3500**. Sign in with your
Rori password or personal token. Accounts need membership in the organization
that owns the project. Viewers can read; operators and administrators can create
ideas and start agent work. IncomeManager remains private even if a project’s
marketing-site switch is set to public.

## Explore an opportunity

The initial board contains eight **unvalidated starter hypotheses**: original
Instagram Reels, AI workflow services, digital templates, YouTube explainers,
a niche briefing, website care, a small software tool and original UGC videos.
These are starting points, not an exhaustive scan of every income source.

Each card includes:

- A description, intended customer and what would be sold.
- A monthly revenue scenario in PLN: **sales × price**.
- Monthly cash costs, one-off setup and expected weekly effort.
- Cash contribution before owner labour, taxes and unmodelled fees.
- A validation plan, proposed agent responsibilities, risks and required accounts.
- Official starting references for platform rules and integration documentation.

Choose **View plan** to see assumptions, the no-sale first-month cash loss and
recurring-cost break-even. The time-to-first-income field is an untested
assumption. Source links do not establish demand or validate earnings. Starter
quantities, prices and budgets were chosen as illustrative scenarios; they are
not derived from observed income or a platform earnings dataset. Platform fees,
eligibility, rights, acquisition costs and delivery effort require current checks.

The optional Stripe storefront records verified gross payments and separates test
transactions from live sales. Without that connection the board reports **Not connected**.
Gross sales are before refunds, fees, taxes and payouts; they are not profit. AI cost comes from saved Rori model
usage in USD; it is distinct from the PLN business scenarios and is not an invoice.

## Ask agents to investigate

1. Choose **Research opportunities**.
2. Describe the market, niche or agent/tool ideas to investigate.
3. Set a maximum planning budget in PLN and available hours per week.
4. Choose **Start Rori research**.
5. Follow the saved task under **Agent work**, or inspect it in Rori.

This submits a real, durable Rori run using the configured executive, model
routing, specialist tools and critic reviews. Existing model budgets apply.
The requested planning budget does not give permission to spend money.

Live web research is available **only if the run receives an authorized retrieval
tool**. Without one, the agents must explicitly report that no live search
occurred and label model knowledge as unverified. They must compare alternatives,
identify source URLs, show uncertainty and propose a bounded first experiment.
Research is user-triggered; no recurring scan is scheduled by this release.

Choose **Read result** to read a saved report. Agent output is untrusted. To pursue
a recommendation, use **Add opportunity**, record its assumptions and sources,
and then choose Implement. Reports do not automatically rewrite board cards.

## Connect live search

The board reads the real Rori tool registry. It shows a notice when an authorized
research retrieval tool is not granted or its status cannot be confirmed.

1. In Rori open **Settings → Vault** and add/test a supported search-provider key,
   such as Perplexity. Follow **Models & tokens** in the documentation for the
   provider’s official key page.
2. Configure a search-capable research route on the API, for example
   `JARVIS_RESEARCH_MODEL=perplexity::sonar`, and ensure the organization’s model
   policy selects an enabled supported route for research.
3. Allow `perplexity.web_search` under the tool policy. Confirm the registry shows
   it granted to research; adding a credential alone does not grant a tool.
4. Start a **new** IncomeManager research run. Inspect that run’s frozen tools and
   source evidence. Old reports do not acquire retrieval retroactively.

The first local research run on 17 October 2026 completed **without live retrieval**.
Its result is a model-knowledge planning draft, not a fresh market scan.

## Implement an idea

**Implement** creates one durable implementation task for that opportunity and
starts a Rori run. The task requests demand validation, original asset drafts,
a seven-day plan, cost assumptions, a task breakdown and a connector/approval
checklist. Its brief grants no new authority.

- Repeated clicks, retries and different operators recover the same implementation
  task and run, rather than creating duplicates.
- If submission fails after the task is saved, **Retry start** resumes submission.
- Provider waits and failures remain visible; failed work is not marked successful.
- A completed model run is labelled **Draft ready**. It does not mean a business
  has launched or income has been received.
- Inspect the Rori task for specialist assignments, evidence, checkpoints and the
  actual models used. Card role names are suggested responsibilities, not claims
  that extra agents or integrations are already running.

## What still needs your setup

Research runs do not connect Instagram, YouTube, advertising or email providers.
They cannot contact prospects, open accounts, place advertisements or collect payouts.
For an owned digital-product store, the separate Stripe workflow below supports
explicit product publication, hosted checkout and automatic paid downloads.

A later execution stage needs an approved connector, exact resource scopes,
applicable durable approval, account permissions and a verified result. Use
original or licensed content and consent-based distribution. Repeating a
successful workflow is different from copying someone else’s unlicensed work.

## Persistence and project boundaries

Typed Go endpoints store opportunities as immutable organization-scoped work
inputs. Implementation and research are normal Rori tasks linked to durable
Temporal runs. PostgreSQL RLS, audit events, frozen project context, working rules,
provider limits and existing run budgets apply. There is no new migration or
independent browser database. Restarting a browser does not cancel a run.

IncomeManager has its own Next.js application, cookie, port and deployment
boundary. Radar, Fly-Brain, Telegram and Investment Idea Lab remain independent.
Deploy it later as a separate service/subdomain, such as `income.yourdomain.com`.
Provider keys remain in Rori’s server-side vault.

## API and installation

- `GET /v1/projects/{id}/income` — saved opportunities, work and actual AI usage.
- `POST /v1/projects/{id}/income/opportunities` — typed opportunity; idempotency key required.
- `POST /v1/projects/{id}/income/research` — research constraints; idempotency key required.
- `POST /v1/projects/{id}/income/opportunities/{idea}/implement` — stable per-opportunity task/run.

Run `python3 scripts/provision-income-manager.py` from the repository root after
the updated API starts. The command registers the project and starter inputs
idempotently and writes `web/income-manager/.env.local` with `INCOME_PROJECT_ID`,
`JARVIS_API_URL` and `JARVIS_CONTROL_URL`. No provider key is copied. Start it with
`cd web/income-manager && npm run dev`. Use HTTPS for hosted authentication.

## Release 0.1.0

This release provides persistent opportunities, explicit scenario mathematics,
private access, source links, real research/implementation submissions and saved
agent results. Revenue measurement, recurring discovery, channel publishing,
customer acquisition automation and payment execution are not implemented.

## Digital products and automatic fulfillment — 0.2.0

An owned storefront with Stripe Checkout is now implemented. Prepare a private original digital file, inspect it, approve its exact hash, and publish its product card. Verified payment events automatically unlock the purchased download. Test payments and live gross sales have separate counters; a redirect cannot create a sale.

Use [Digital storefront setup](/docs/digital-storefront) for the complete credential, webhook, test-payment, publication and live-launch checklist. Research and implementation runs remain planning/draft operations; product approval and paid fulfillment use this separate workflow. No external account is connected automatically, and refunds/tax administration remain in Stripe.
