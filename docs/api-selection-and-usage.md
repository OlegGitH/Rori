# Choose an API and understand usage

Open **Credential Vault**, **Models**, or **Costs** in Mission Control. The **API guide & usage** panel turns provider selection into three steps. It uses saved records from your active organization. Opening or refreshing the guide makes no model generation and changes no routing policy.

## 1. Choose an API

Select the work you want to do, then select your priority:

- **Tag, extract or summarize:** consider efficient text routes; validate a small sample before processing many items.
- **Code or review a change:** compare correctness, test results and critic feedback on your own changes.
- **Research current news or sources:** the shortlist points to the integrated Perplexity research adapter. Fresh facts require retrieval and source review. Text-model knowledge is not a live news feed.
- **Difficult reasoning or critique:** compare saved reviewed outcomes before assigning more expensive reasoning.
- **Coordinate agents and tools:** only routes with registered function-tool support qualify. Text-only gateways do not qualify as executives.

**Balanced** is a provider-level starting heuristic. **Known token price** orders registered prices using an equal input/output-token mix, with unknown prices placed after known prices. Actual task cost depends on output length, cached tokens, tool charges and retries. **Speed candidate** is a starting heuristic, not a measured latency benchmark. **Reviewed quality** uses eligible local critic assessments with at least five scored calls for the selected role, when available. Those samples do not establish universal superiority.

A **Ready to consider** label requires a passed test of the exact model, a registered enabled route, and compatible capabilities. APINex must also be enabled and satisfy its free-category restriction. This is a saved observation, not a live health check or a guarantee of credit availability.

**Direct providers only** excludes catalogued multi-model services, including Perplexity and Groq. The integrated current-research shortlist is empty under this filter. Always inspect the credential endpoint and provider data policy before sending sensitive content; a custom endpoint can route a direct-provider label through another operator. Provider documentation links help you review that account's current capabilities and terms.

## 2. Connect and verify

1. Use the provider finder in Credential Vault to open the official API-key page.
2. Create a key in your own account and save it in Rori's encrypted vault. Never put a secret in a task or prompt.
3. For APINex, explicitly enable the integration. Keep free-only enabled unless you intend to allow paid IDs. See [APINex setup](apinex.md).
4. Run the credential's **Test** using an exact model ID. This sends a small real request and can consume quota or money.
5. Register the same `provider::model` route under **Models**. Verify its price and capabilities, then inspect the routing policy.
6. Set per-run, daily, monthly and provider budgets under **Costs**.
7. Start a small representative task and inspect its result, evidence, critic review and usage before scaling.

Environment credentials take precedence over vault credentials. The guide marks an environment-backed connection **unverified here**; a test of another saved key cannot prove that the environment key works. Expired, failed, disabled and missing connections are never shown as ready.

The guide offers advice. It does not save a model preference or change the steward's routing policy. Use the existing Models controls for those operations.

## Understand a failed connection test

A failed test does not erase the encrypted key or prove that every model at that provider is unavailable. It records the selected model's result. From Rori0.2.10, failures include a safe category, HTTP status and retryability:

| Category | Meaning | Next action |
| --- | --- | --- |
| Billing | The provider reported exhausted credit, billing or payment allowance | Inspect that provider account's API billing and model access. Repeated retries do not restore credit. |
| Rate limit | A request-rate restriction was reported | Wait for the reset. A returned retry delay is a bounded hint, not a guaranteed recovery time. |
| Authentication | The provider rejected the key or access | Verify the saved credential and permissions. |
| Model | The requested model or endpoint was not found | Check the exact ID and endpoint. |
| Request | The provider rejected the request | Check model compatibility and configuration; an HTTP400 alone does not prove a missing workspace. |
| Unavailable | A provider outage or transient failure was reported | Retry later after checking provider health. |

The classifier reads the bounded upstream error internally and returns fixed guidance. Provider message bodies, keys and echoed prompts are never included in these diagnostics. In particular, a generic Claude HTTP400 is no longer mislabeled as “workspace ID required.” Credential tests are one-shot checks; no automatic retries or purchases are performed. A bare ambiguous `quota_exceeded` code is not, by itself, proof of exhausted billing credit.

A saved task may also already have an **Alien handoff awaiting review**. Inspect that report before launching duplicate work. A human-accepted external contribution does not rewrite the original native run or unblock its API account.

## 3. Review usage and notices

Select a rolling window of **1, 7, 30 or 90 days**. The table reads durable model-attempt records, including failed and interrupted attempts, grouped by the saved provider reference. It shows:

| Figure | Meaning |
| --- | --- |
| Known tokens | Input plus output tokens reported in saved attempts |
| Priced cost | Settled saved attempt cost calculated with a known route price |
| Conservative estimate | Saved estimate for attempts whose route price was unknown |
| Attempts / failed / running | Persisted execution counts; one retry is another attempt |
| Unknown usage notice | A finished attempt has no complete token report |
| Unpriced token notice | A legacy or unpriced route cannot support a verified cost claim |

Usage is not recomputed with today's model prices. A saved checkpoint replay does not add another attempt. Active reservations are excluded from settled usage, but included in budget accounting.

A provider may bill an interrupted request even when Rori never received usage. Credential tests, account activity outside Rori, external tool charges, credits and taxes may not appear here. A zero recorded amount is not proof of a zero provider invoice.

## Budget notices

The panel refreshes every **30 seconds while open**. It shows an in-app warning at **80%** of each configured daily, monthly or provider-monthly budget and an urgent notice at **100%**. No email or background push delivery is configured by this guide.

Daily and monthly budgets reset on UTC calendar boundaries. The rolling usage window is independent of those reset windows. Budget figures include saved spend, conservative estimates and active reservations, so they can differ from the settled consumption table.

If refresh fails, the panel shows an error and warns that retained figures may be stale. Refresh to retry. Limits are managed under **Costs**; notices do not override the existing execution budget checks.

## Remaining provider quota

Rori consumption and provider account quota are different measurements. For APINex, use **Check allowance / balance** in Credential Vault when enabled. Only fields returned by the authenticated account are shown; missing fields remain **Not reported**. This check is manual and administrator-only.

For other providers, use the provider's own account dashboard for remaining credit, reset times and account-wide invoices. No fixed free-token allowance is inferred from marketing pages. A free-category model ID is not a guarantee that an account or subscription is free.

## Access and API

`GET /v1/models/advisor?days=30` requires authenticated read access and derives organization scope from the principal. It returns non-secret connection test metadata, route profiles, budget status, APINex gate state and bounded usage. It never returns API keys, encrypted envelopes, credential IDs or raw provider account responses.

The browser calls `/api/control-plane/models/advisor` through the existing HTTP-only authenticated session. Responses are private and not cached. Arbitrary organization query parameters are not forwarded.

## Provider references

Provider selection should be evaluated on real tasks and current account terms. Review [Anthropic model selection](https://platform.claude.com/docs/en/docs/about-claude/models/choosing-a-model), [Gemini optimization](https://ai.google.dev/gemini-api/docs/optimization), [Perplexity research filters](https://docs.perplexity.ai/docs/agent-api/filters/domain-filters) and [APINex pricing](https://apinex.bond/pricing). Rori's provider finder links the other supported providers' official key pages and documentation.
