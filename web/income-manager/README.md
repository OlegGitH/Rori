# IncomeManager 0.1.1

A separate private application controlled by Rori. Compare income hypotheses,
inspect PLN revenue/cost assumptions, research alternatives and create durable
implementation work. The application does not publish content, spend money,
create accounts or receive payouts.

1. Run the Rori API, PostgreSQL, Redis and Temporal worker.
2. From the repository root run `python3 scripts/provision-income-manager.py`.
3. Run `cd web/income-manager && npm run dev`.
4. Open http://127.0.0.1:3500 and sign in with your Rori password/token.

The provisioning command saves the project, starter hypotheses and project
context idempotently. It writes a server-side `.env.local` containing the saved
project ID and API/control origins; provider secrets are never copied here.

Full user/operator documentation: `docs/income-manager.md`, available in Rori at
`/docs/income-manager`.

## Changelog

### 0.1.1 — 19 October 2026

- Retry saved research and implementation tasks from Agent work after a failed start, including after reloading the browser. The retry uses the original saved task and returns an existing run with its frozen configuration.
- Added project and organization scope checks for the saved-work start endpoint. No database migration is required; restart the API after installing this change.

## 0.2.0 — 1 November 2026

Owned Stripe storefront, immutable digital products, explicit shop-bound publication, verified payment events and automatic paid downloads. Seller credentials and a successful Stripe test are required; public hosting and refund/dispute import remain outside this release.
