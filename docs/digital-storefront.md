# IncomeManager digital storefront

IncomeManager prepares private digital products and gives you a separate buyer-facing store. Stripe hosts the payment page. A verified payment unlocks the exact purchased download automatically. A successful agent draft does not establish demand or sales.

## First setup: use test mode

1. Open [IncomeManager](http://127.0.0.1:3500) as a Rori administrator. Scroll to **Your earning workflow**.
2. Open your [Stripe API keys](https://dashboard.stripe.com/test/apikeys). Select your testing environment. Copy its **secret** test key, not the publishable key. Never put it in chat or source control.
3. The setup form shows a proposed webhook path before saving. Keep the page open. Create a Stripe webhook endpoint for these events: `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.async_payment_failed`, and `checkout.session.expired`. Point it at that path on your reachable HTTPS API. Use its `whsec_…` signing secret. Locally, run `stripe listen --forward-to http://127.0.0.1:8080/PROPOSED_PATH` instead, then use the signing secret printed by that listener. The CLI's signing secret and a Dashboard endpoint's secret are different.
4. In IncomeManager enter your store name, website origin (locally `http://127.0.0.1:3500`), test secret key and signing secret. Save. Secrets are encrypted using the existing server-side vault. Saving a connection does **not** test it or enable it.
5. Confirm the saved webhook path matches your listener or endpoint. [Stripe CLI forwarding](https://docs.stripe.com/stripe-cli) must stay running for local tests. **Do not mix endpoint secrets or refresh the setup page before saving its proposed ID.**
6. Enable the test storefront. Prepare an original product: customer description, PLN price, filename and complete downloadable contents. Supported files are `.txt`, `.md`, `.csv`, and `.json`, up to 48,000 UTF-8 bytes. This release does not execute product files or support large/binary uploads.
7. Inspect the complete file. **Approve & publish** binds your approval to its SHA-256. Changes require a replacement draft; already purchased content remains immutable.
8. Open the customer storefront. Complete a [Stripe test payment](https://docs.stripe.com/testing) using only test credentials and test payment details. No money changes hands.
9. Return to the private download page. Access appears only after the signed payment event commits. If the redirect arrives first, wait briefly and retry. Use the same browser: its HTTP-only cookie grants access for seven days after order creation. The return URL contains no download secret.
10. Refresh sales in IncomeManager. Test totals are separate from **verified live gross sales**.

## Credentials and local forwarding

Connections are immutable. A repeated save with the same operation key and content recovers it. To change secrets, accounts or test/live mode, first disable the current shop, then choose **Connect replacement Stripe account or mode**. Configure its newly proposed webhook path and signing secret. The replacement starts disabled; enable it explicitly and approve each product for that new shop. Test-mode publication never automatically authorizes live sales. Old signed endpoints and paid downloads retain their original account binding. At most one shop per project can be enabled; connection history is bounded to 20 entries.

The proposed shop ID in the setup form solves local setup ordering: start a listener at that exact path, obtain its secret, then save. Provisioning clients may supply the same 32-character lowercase hexadecimal `shop_id` to the configuration endpoint. Hosted endpoints require HTTPS; local CLI forwarding does not require a public deployment.

## Public and private boundaries

Only an explicitly enabled shop and its published product descriptions are publicly readable. Product file contents, opportunities, research, provider credentials and Rori history stay private. Buyers do not receive Rori tokens. A random private order capability is held in a path-scoped HTTP-only cookie. The server forwards it in a private header; it never appears in the Stripe success URL or download query string. Returning from Checkout is not payment evidence. Clearing the cookie removes access; email/account-based recovery is not connected.

Disabling a shop stops the catalog and new orders. Existing signed payment events and valid paid download links continue working. Withdrawing a product stops new orders; already created Stripe Checkout sessions may still settle. There is no automatic refund or Checkout-expiration action in this release.

The backend freezes prices in integer grosz. Browser-submitted prices are rejected. Checkout retries use one durable order and Stripe idempotency key. Duplicate signed events do not duplicate payment state or revenue. Unpaid and invalid-signature events cannot unlock files. Out-of-order expiry events cannot overwrite a paid order.

## Before live sales

A live Stripe key is a separate connection, not a switch that converts test payments into earnings. A Rori administrator must explicitly approve live payment authority. Complete seller activation and independently check your customer terms, privacy/refund process, Polish/EU tax and digital-content obligations before public launch. This software does not give legal or tax advice.

The first version displays **gross verified payments before refunds, fees, tax and payouts**. It does not claim cash profit or bank settlement. Manage refunds, disputes, receipts and tax administration in Stripe; those events are not yet imported or used to revoke existing downloads. Do not launch publicly until that operating process is ready. Public hosting and any associated spending remain separate deployment work.

## Operator verification

Build `cmd/science-runner` separately for Science; it is unrelated to payments. Commerce uses migration 44, forced PostgreSQL organization isolation, encrypted `stripe-store` credentials, immutable product contents and payment-event journals. Configure organization egress for `api.stripe.com`; no arbitrary Stripe-compatible endpoint is accepted.

Official integration references: [Checkout creation](https://docs.stripe.com/api/checkout/sessions/create), [fulfillment](https://docs.stripe.com/checkout/fulfillment), [webhook signatures and delivery](https://docs.stripe.com/events/manage-webhook-endpoints).
