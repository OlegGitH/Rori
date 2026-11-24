# APINex model gateway

APINex is an optional third-party model provider. Connect your own account’s API key to use the models and allowance available to that account. Its API is OpenAI Chat Completions compatible; Rori integrates it as a **text specialist** provider.

## What “fetch tokens” means

Rori can retrieve the authenticated model list and account balance/allowance fields returned by APINex. It cannot create APINex accounts, issue credits, transfer tokens to OpenAI/Claude/Gemini, or buy a subscription automatically. Create your key on the provider’s website and store it in the encrypted Rori vault.

APINex’s public homepage and pricing page quote different daily free allowances. Check your authenticated account for current limits, reset times and subscription rules. A free-category subscription may itself cost money. Missing API quota fields are shown as **Not reported**, never estimated from advertising.

## Connect step by step

1. Open [APINex API Keys](https://apinex.bond/keys), sign in and create an account key. Account registration and provider terms stay on APINex.
2. In Rori, open **Settings → Credential vault** (`/settings/vault`).
3. Under **Add credential**, choose **APINex · free-category models**. Give the key a clear label, paste it and save. Leave the optional endpoint empty to use `https://api.apinex.bond/v1`.
4. In the **APINex · optional model gateway** panel, turn **Enable APINex** on. Only administrators can change this organization-wide feature flag.
5. Keep **Restrict APINex to free/ models** checked unless you deliberately want to allow paid APINex IDs.
6. Click **Refresh APINex models**. This calls the authenticated `/v1/models` endpoint from the Go backend. Your key never goes into browser JavaScript.
7. Copy a current exact model ID into the saved credential’s **Test** field. `free/kimi-k3` is a documentation example, not a guarantee that it is available to your account. A credential test makes one small generation and consumes provider quota.
8. After a successful test, open **Models → APINex model selection**. Review the role/difficulty table, turn on **Use APINex preferences for new tasks**, then **Save APINex rule**. Rori validates every selected route against your authenticated catalog. The executive and engineering keep their existing tool-capable routes by default.
9. Use **Check allowance / balance** to read wallet, reservations, RPM and token fields when returned by `/v1/balance`. If a field is absent, inspect the APINex account dashboard.

The same panel is available on **Integrations**. Account/model reads are administrator operations. Other users cannot reveal the stored secret through these endpoints.

## Turn it off

Uncheck **Enable APINex**. The switch is persisted per organization in PostgreSQL and each change creates an audit event. It survives browser, API and worker restarts.

When off, Rori blocks new APINex generations, APINex credential tests and account/catalog refreshes. Cached worker clients recheck the flag before each new request. Requests that already started can finish; disabling the integration does not recall data already sent to a provider or revoke the key at APINex.

The feature flag changes provider availability for routing. Free-only mode rejects APINex model IDs outside the `free/` namespace. The adapter never substitutes a paid APINex model. When the APINex routing rule is enabled, its covered slots use only the saved free-category fallback list. Disabling the rule or integration returns **new** submissions to normal provider routing and budgets. Runs already submitted retain their frozen references; they are never silently rewritten.

## Automatic model selection

Open [Models → APINex model selection](/models#apinex-routing). Administrators can edit the preferred model and fallback per specialist/difficulty slot, refresh choices from the authenticated catalog, and enable or disable the rule. Changes persist per organization with a version, catalog-check timestamp, actor and audit event. A stale edit returns a conflict; reload before saving again.

The suggested configuration is an **operator preference**, not a measured quality ranking. Its catalog-listed routes must be checked against your account:

| Role | Quick | Standard | Hard |
| --- | --- | --- | --- |
| Research | Gemini 3.8 Flash | Kimi K3 | Gemini 3.1 Pro |
| Critic / review | GPT-6 Luna | Claude Sonnet 4.6 | Claude Opus 4.6 |
| Engineering | Existing tool-capable route | Existing tool-capable route | Existing tool-capable route |
| Executive | Existing tool-capable route | Existing tool-capable route | Existing tool-capable route |

### Verified local configuration · 18 October 2026

Small connection tests succeeded for `free/gemini-3.8-flash`, `free/gpt-6-luna`, `free/deepseek-v4-pro-0813` and `free/deepseek-v4.1-flash`. The local saved rule v2 uses only these four routes:

| Slot | Primary | Fallback |
| --- | --- | --- |
| Research / quick | Gemini 3.8 Flash | DeepSeek V4.1 Flash |
| Research / standard | DeepSeek V4 Pro 0813 | Gemini 3.8 Flash |
| Research / hard | DeepSeek V4 Pro 0813 | GPT-6 Luna |
| Critic / quick | GPT-6 Luna | DeepSeek V4.1 Flash |
| Critic / standard | GPT-6 Luna | Gemini 3.8 Flash |
| Critic / hard | GPT-6 Luna | Gemini 3.8 Flash |

Claude Sonnet/Opus failed their connection checks; Kimi K3 and Gemini3.1Pro returned HTTP402. They were removed from the active chains and their profiles disabled in this local setup. Catalog presence alone does not establish account access. A successful “OK” response is a connectivity check, not a structured-report, quality or safety benchmark. These results are a dated local observation, not a promise of future gateway availability. Check Models for the current saved configuration.

All APINex IDs include `apinex::free/`. The table uses the gateway's advertised names and says nothing about verified upstream identity. The saved rule lists the exact fallbacks. Rori chooses the task difficulty using the existing complexity classifier, keeps operator order among healthy/unknown routes, and puts degraded or exhausted routes last. Disabled/unavailable routes are excluded. An empty eligible list blocks submission with a conflict instead of escaping the allowlist. An enabled integration with an untested or failed credential also blocks submission while this rule is active; test the key or disable the rule. No exploration or paid APINex fallback is added to these slots. Normal run budgets still apply.

**Capabilities matter:** these APINex specialists analyze supplied context and return reports. They have no browser, filesystem or executable tools through this adapter. A different model is not a capability grant. The default preserves engineering's execution tools. Advanced API clients may explicitly configure text-only engineering slots; doing so removes function-tool execution from that role. An explicitly selected investment strategy team overrides the organization model preferences and retains its own frozen setup.

The next run saves the rule version, selected primary and fallback chains in its configuration. **Event Timeline** records the selection separately from actual provider attempts. Selection consumes no model tokens. Actual attempts show the model, non-secret vault credential reference, reported usage and saved cost. Changing the rule does not reroute, restart or resume an existing paused run.

### Account pacing and failures

Durable APINex generations share **one in-flight request per organization/credential** across models, with at least **13 seconds between starts** and a 13-second cooldown after a request finishes. This is conservative pacing for a five-RPM account, implemented atomically in Redis across workers. A worker waits through Temporal before spending a provider attempt; completed checkpoints are reused. A worker crash leaves a bounded four-minute lease, then another worker can continue. Redis unavailability blocks new durable calls. Provider `Retry-After`, circuit breakers and the existing three-actual-attempt ceiling still apply.

This guard covers durable runs. Manual credential tests and other applications using the same APINex account consume additional allowance. Multiple keys or organizations sharing one upstream account may also share its quota. Lower provider limits still result in a durable provider wait; this is not a guarantee against every provider429. Free-token balances remain unreported when the provider omits them.

## Costs, model identity and privacy

- A gateway’s model ID is a provider claim. This integration does not independently attest which upstream model actually serves a request.
- APINex receives the prompts you assign to it. Store the credential separately from direct OpenAI, Anthropic or Gemini keys.
- Direct-provider list prices are not reused for APINex routes. Unpriced routes use the existing conservative budget reservation until an administrator records verified route prices under Models. Free-category selection does not invent a measured cost or account quota.
- Existing durable runs retain their model references, checkpoints and measured token usage. Disabling APINex does not erase their history.
- The API endpoint is restricted to the official APINex origin; loopback HTTP endpoints remain available for credential-free local tests. Account reads always use the official host. Redirects are not followed with the key.
- When network egress enforcement is enabled, allow `api.apinex.bond` before using the provider.

## API and implementation

- `GET /v1/integrations/apinex` — saved feature configuration and non-secret credential availability.
- `PUT /v1/integrations/apinex` — administrator update with `enabled`, `free_only` and current `version`; stale versions return409.
- `GET /v1/integrations/apinex/models` — authenticated catalog, filtered by the saved free-only flag.
- `GET /v1/integrations/apinex/balance` — allowlisted numeric account fields; raw provider account responses and secret fields are not returned.
- `GET /v1/integrations/apinex/routing` — current rule or disabled suggested defaults.
- `PUT /v1/integrations/apinex/routing` — administrator CAS update: `enabled`, `slots` (role/tier to ordered route arrays), and current `version`. Enabled saves require a connected credential and authenticated catalog validation. No arbitrary URL or organization parameter is accepted.
- Existing vault create, rotate, test and revoke operations support provider `apinex`.

Migration32 adds the forced-RLS `provider_integrations` table. Migration34 adds forced-RLS `apinex_routing_rules`; profiles, rule changes and their audit event commit together. Run it with the dedicated migration command before restarting the API and workers. No schema changes occur inside requests. Existing Temporal workflow names and activity boundaries are unchanged.

## Troubleshooting

| Symptom | Action |
| --- | --- |
| APINex disabled | Enable the organization feature switch in the vault or Integrations. |
| No key saved /404 | Add an active APINex credential in the vault. |
| HTTP401 | Check the key and account access; rotate the key if necessary. |
| HTTP429 | Wait for the account’s quota/rate-limit window; inspect APINex limits. |
| Paid model rejected | Choose a `free/` ID or deliberately change free-only mode as an administrator. |
| Unknown balance fields | No value is invented. Check the provider dashboard. |
| Record changed /409 | Reload the panel before updating; another administrator changed its version. |
| Generation rejected or malformed report | The selected upstream may not support the requested structured output; test another eligible specialist model. |

## Official references

- [APINex Chat Completions](https://apinex.bond/developers/models/chat)
- [APINex model catalog](https://apinex.bond/models?group=free)
- [APINex Balance API](https://apinex.bond/developers/balance)
- [Create an API key](https://apinex.bond/keys)
- [Pricing and account allowance](https://apinex.bond/pricing)

These pages were checked on18 October2026. Verify current provider terms in your own account before relying on an allowance.

## Confirm a saved key

After **Encrypt and store**, look for the encrypted-and-stored notice and an active APINex row in Stored credentials. The secret field clears; reloading the page retains only masked metadata. Storage and connection testing are separate steps: a saved key does not itself prove model access, and APINex can remain switched off while the key is stored. An existing active provider/label combination must be rotated, or saved with a different label.

The vault form submission was corrected in console 0.2.8. A browser regression test verifies that clicking the save button sends a POST for the selected provider, displays the saved credential and clears the secret field.
