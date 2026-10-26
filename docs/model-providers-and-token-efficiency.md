# Model providers and token efficiency

## Operational provider matrix

Rori freezes a `provider::model` reference into each run. The worker resolves
the matching encrypted credential, acquires the normal provider concurrency
lease, performs the request, and checkpoints the response before orchestration
continues.

| Provider | Runtime | Intended role | Provider-owned tools |
| --- | --- | --- | --- |
| OpenAI | Responses API | Executive and specialists | Rori function tools on the executive path |
| Anthropic | Messages API | Engineering and critic | None |
| Google Gemini | `generateContent` | Research and specialists | None |
| Perplexity | Agent API | Current-information research | `perplexity.web_search`, research only |
| Mistral | Chat Completions | Specialists | None |
| Groq | Chat Completions | Fast specialists | None |
| OpenRouter | Chat Completions gateway | Specialists across approved model IDs | None |
| Hugging Face Inference Providers | OpenAI-compatible Chat Completions gateway | Specialists across routed open-model providers | None |

`custom` credentials can still be encrypted and connection-tested, but arbitrary
custom endpoints are deliberately excluded from runtime routing. That prevents a
model reference from turning an operator-supplied URL into an unrestricted
server-side request primitive.

Perplexity's current Agent API is used instead of the retired asynchronous Sonar
path. It implements an Open Responses shape, supports third-party models, and can
return typed search records beside the final message. See the
[Perplexity Agent API](https://docs.perplexity.ai/docs/agent-api/quickstart).

### Granting Perplexity research access

1. Add a `perplexity` credential under **System → Provider Vault**.
2. Run its bounded connection test.
3. Configure a research route such as:

   ```sh
   JARVIS_RESEARCH_MODEL=perplexity::openai/gpt-5.6-luna
   ```

4. Restart the API and worker before submitting the run.

When that tested route is frozen into a run, Rori grants only
`perplexity.web_search` to research jobs. The capability is written to the job's
`allowed_tools`, included in the durable model checkpoint, and rejected by every
other adapter. Search and URL-fetch result items remain in the raw checkpoint for
reconstruction. Research reports must cite source URLs in their evidence array.
Those rows are labeled `provider_retrieved_unverified`: the source was retrieved,
but Rori does not treat the provider or source as independently verified.

Mistral, Groq, and OpenRouter use the same pattern:

```sh
JARVIS_ENGINEERING_MODEL=openrouter::anthropic/claude-sonnet-4.6
JARVIS_CRITIC_MODEL=mistral::mistral-small-latest
```

Use an exact model identifier exposed by the provider. OpenRouter documents its
unified endpoint and model catalog in its
[official quickstart](https://openrouter.ai/docs/quickstart).

### Finding one-token, multi-model services

The Provider Vault includes a searchable provider directory and live model
search for OpenRouter and Hugging Face. Rori queries only the two hard-coded,
public model-catalog endpoints; search text is applied to returned metadata and
can never select an arbitrary server URL. Results are cached for ten minutes.

Hugging Face Inference Providers is enabled as a specialist runtime. A
fine-grained Hugging Face token with **Make calls to Inference Providers** can
route across supported upstream providers. Its model suffix controls routing:

```sh
JARVIS_RESEARCH_MODEL=huggingface::openai/gpt-oss-120b:fastest
JARVIS_CRITIC_MODEL=huggingface::deepseek-ai/DeepSeek-R1:cheapest
```

`:fastest` selects the highest-throughput live provider, `:cheapest` selects the
lowest published output-token price, and `:preferred` follows the provider order
in the Hugging Face account. The default endpoint is
`https://router.huggingface.co/v1/chat/completions`. The adapter remains a
specialist text path and rejects Rori tools even when an upstream model says it
supports tool calling.

The directory also links directly to official key, model, and documentation
pages for direct providers and other gateways. “Catalog only” means the service
has been evaluated for discovery but cannot yet be selected as a Rori runtime.
Rori never obtains keys on a user's behalf and never asks third-party sites for
credentials.

References:

- [Hugging Face Inference Providers](https://huggingface.co/docs/inference-providers/en/index)
- [Hugging Face provider model API](https://huggingface.co/docs/inference-providers/hub-api)
- [OpenRouter quickstart](https://openrouter.ai/docs/quickstart)

## API token setup directory

Provider API credentials are separate from ordinary chat subscriptions. Create
the credential in the provider-owned console, copy it once, then submit it to
**System → Provider Vault**. Rori encrypts it and returns only masked metadata.

| Provider | Create or manage token | Credential to create | Rori runtime |
| --- | --- | --- | --- |
| OpenAI | [API keys](https://platform.openai.com/api-keys) | Project or service-account API key | Enabled |
| Anthropic Claude | [Console API keys](https://console.anthropic.com/settings/keys) | Expiring Console API key; workspace ID may also be required | Enabled |
| Google Gemini | [Google AI Studio API keys](https://aistudio.google.com/app/apikey) | Authorization key or Gemini-restricted standard key | Enabled |
| Perplexity | [API keys](https://www.perplexity.ai/account/api/keys) | Project API key | Enabled for governed research |
| Hugging Face | [Create fine-grained token](https://huggingface.co/settings/tokens/new?tokenType=fineGrained) | Fine-grained token with inference-provider permission | Enabled |
| OpenRouter | [API keys](https://openrouter.ai/settings/keys) | Named API key, preferably with a credit limit | Enabled |
| GroqCloud | [API keys](https://console.groq.com/keys) | Project-scoped API key | Enabled |
| Mistral AI | [API keys](https://console.mistral.ai/api-keys) | Workspace API key | Enabled |
| Together AI | [API keys](https://api.together.ai/settings/api-keys) | Project API key | Catalog only |
| Fireworks AI | [API keys](https://fireworks.ai/account/api-keys) | Environment-specific API key | Catalog only |

### OpenAI

1. Sign in to the OpenAI API Platform and select the project that should own
   Rori usage.
2. Open **API Keys**, create a project key or service-account key, and copy the
   secret when it is displayed.
3. Configure API billing and project usage limits independently of any ChatGPT
   subscription.
4. In Rori, choose **OpenAI**, store the key, and run a small-model test.

See the [OpenAI developer quickstart](https://platform.openai.com/docs/quickstart/make-your-first-api-request).

### Anthropic Claude

1. Open Claude Console **Account Settings → API Keys**.
2. Choose the key type and expiration, create it, and copy the value.
3. If the key can access several workspaces, also copy the `wrkspc_…` identifier
   from **Settings → Workspaces**. Rori sends that non-secret ID with requests.
4. Choose **Anthropic** in the vault, provide the optional workspace ID, and test
   an exact model from the [Claude model catalog](https://platform.claude.com/docs/en/about-claude/models/overview).

See the [Claude API authentication overview](https://platform.claude.com/docs/en/api/overview#authentication).

### Google Gemini

1. Open **Google AI Studio → API Keys** and select or import a Google Cloud
   project.
2. Create an authorization key. When using an older standard key, restrict it to
   the Gemini API according to Google's current guidance.
3. Confirm that the project has suitable quota or billing for the chosen model.
4. Choose **Google Gemini** in Rori and test an exact Gemini model ID.

See [Using Gemini API keys](https://ai.google.dev/gemini-api/docs/api-key).

### Perplexity

1. Open the Perplexity API Console, then select or create a project.
2. Open **API Keys**, generate a new project key, and confirm pay-as-you-go
   billing or available credit.
3. Choose **Perplexity** in Rori and test an Agent API model.
4. Assign the provider to the research route when the run should receive the
   frozen `perplexity.web_search` capability.

See the [Perplexity API quickstart](https://docs.perplexity.ai/docs/getting-started/quickstart).

### Hugging Face Inference Providers

1. Open **Settings → Access Tokens** and create a **fine-grained** token.
2. Enable **Make calls to Inference Providers**. Avoid broader repository write
   permissions when the token is used only for inference.
3. Choose **Hugging Face Inference Providers** in Rori and test a route such as
   `openai/gpt-oss-120b:fastest`.
4. Use `huggingface::model-id:fastest`, `:cheapest`, or `:preferred` in a
   specialist route.

See the [Hugging Face authentication instructions](https://huggingface.co/docs/inference-providers/en/index#authentication).

### OpenRouter

1. Sign in and open **Settings → Keys**.
2. Create a named key. Set a credit limit when the key is dedicated to Rori.
3. Use the live catalog in the vault or the official model catalog to select an
   exact `vendor/model` identifier.
4. Choose **OpenRouter**, run the bounded test, then configure
   `openrouter::vendor/model` for a specialist.

See the [OpenRouter quickstart](https://openrouter.ai/docs/quickstart).

### GroqCloud

1. Select the intended organization and project in GroqCloud.
2. Open **API Keys** and create a project key. Groq documents that owner or
   developer access is required to manage keys.
3. Review that project's rate limits and currently available models.
4. Choose **Groq** in Rori, paste the `gsk_…` key, and run the model test.

See the [Groq quickstart](https://console.groq.com/docs/quickstart) and
[project guide](https://console.groq.com/docs/projects).

### Mistral AI

1. Sign in to La Plateforme and select the intended workspace.
2. Configure billing or an eligible trial, then open **API Keys**.
3. Create a named key, copy it, and choose an available model from the official
   model catalog.
4. Choose **Mistral** in Rori and test the chosen model.

See the [Mistral documentation](https://docs.mistral.ai/).

### Together AI

1. Register or sign in and select the intended project.
2. Open the API Keys page and create a named key. Together documents that the
   full value is shown only once.
3. Direct Together routing is currently catalog-only in Rori. A model served
   by Together through Hugging Face can be selected with a Hugging Face token.

See the [Together AI quickstart](https://docs.together.ai/docs/quickstart).

### Fireworks AI

1. Sign in to Fireworks and open **Account → API Keys**.
2. Generate a key for the intended environment and verify account credit and
   model availability.
3. Direct Fireworks routing is currently catalog-only in Rori. Supported
   Fireworks routes may be accessed through Hugging Face Inference Providers.

See the [Fireworks getting-started guide](https://docs.fireworks.ai/getting-started/introduction).

### Store and test any supported key

1. Open **System → Provider Vault**.
2. Select the provider and add a clear environment-specific label.
3. Paste the secret once. Leave **Custom endpoint** empty for provider defaults.
4. Click **Encrypt and store**, choose a small valid model, and click **Run test**.
5. Use the exact `provider::model` route only after the credential shows
   **Connected**.

The bounded test consumes a small amount of provider quota. Authentication,
billing, expired-credit, and unsupported-model errors are reported without
returning provider response bodies or the stored secret to the browser.

## Model steward and budgets

The model steward keeps every organization's routing current. It is a
Temporal workflow (`ModelStewardV1`, one per organization) that runs a cycle
every 15 minutes; **Models → Run cycle now** or `POST /v1/models/refresh` runs
one immediately (without probes).

### What it learns

Learning is statistics over saved outcomes from the last 30 days, per model,
role (`jarvis`, `research`, `engineering`, `critic`), and complexity tier
(`quick`, `standard`, `hard`). It spends no model tokens.

| Signal | Source |
| --- | --- |
| Quality | Critic score (0-10) of each reviewed research or engineering job, attributed to the model that produced the job's final turn |
| Reliability | Job and attempt success rates |
| Cost per call | Recorded tokens per call × the model's price |
| Latency | Mean completed-attempt duration |
| Health | Quota failures in the last 30 minutes, failure ratio in the last hour, and probes |

Quality estimates are shrunk toward a prior (6.5 for scored roles, 7.0 for the
executive and critic, plus 0.5 for the configured default) so a few lucky jobs
do not move routing; a tier borrows evidence from the model's other tiers until
it has three scored jobs. Models whose status is `exhausted` or `degraded` are
probed with a one-word request at most every 30 minutes.

### How it routes

For each slot (role × tier) the steward ranks eligible models and publishes a
versioned, immutable policy when the ranking changes:

1. Among healthy models, the primary is the **cheapest** whose quality is within
   the tier's tolerance of the best: 1.5 points for quick, 0.75 for standard,
   0.3 for hard work.
2. The remaining models follow as fallbacks by quality; exhausted models go
   last as standby.
3. The executive slot accepts only models with function tools.
4. An operator can mark a model **preferred** (leads wherever eligible) or
   **disabled** (never routed), and record its price.

New runs take the active policy's routes for their tier, frozen into the run
configuration (`config.routing`). A share of quick and standard runs (default
10%, `exploration_rate`) promotes one under-sampled model, at most three times
the primary's cost per call, so the steward keeps learning. Hard work never
explores. An explicitly requested model is honored.

### Budgets

Every model call is estimated before it is sent (input size / 4 tokens plus the
adapter's full output cap, at the model's price) and admitted atomically
against all applicable limits. The estimate is reserved until the call
finishes, so concurrent calls cannot overrun a limit; then the recorded cost
replaces it.

| Limit | Scope | Resets |
| --- | --- | --- |
| Per run USD and tokens | One run; copied from the organization at submission | Operator raises it (`PATCH /v1/runs/{id}/budget`, CLI `/run-budget`) |
| Daily USD | Organization | Next UTC midnight |
| Monthly USD | Organization | First day of the next UTC month |
| Monthly USD per provider | Organization and provider | First day of the next UTC month |

When a call does not fit, a resumable run moves the step to the cheapest later
model in its route chain; when none is cheaper it pauses (`waiting_provider`)
at its checkpoint until the limit resets, the run's limit is raised, or the run
is resumed. Token limits do not downgrade. New runs are refused with `402`
while the daily or monthly budget is spent. V1/V2 runs stop at a limit.

Unpriced models are budgeted at a conservative $15 / $75 per million tokens
until a price is recorded. The steward records `budget.threshold` events at
80% and 100% of each daily, monthly, and provider limit, once per period.

Starting limits come from `JARVIS_RUN_BUDGET_USD`, `JARVIS_RUN_BUDGET_TOKENS`,
`JARVIS_DAILY_BUDGET_USD`, `JARVIS_MONTHLY_BUDGET_USD`,
`JARVIS_PROVIDER_MONTHLY_BUDGETS`, and `JARVIS_EXPLORATION_RATE` (0 disables a
limit); afterwards **Costs** or `PUT /v1/budgets` changes them.

## Token reduction: current controls

Token reduction must not weaken authority or make an audit impossible. Rori
currently uses deterministic controls:

- only the latest twelve successful conversation turns enter a new run;
- successful generation checkpoints are reused during retries;
- final synthesis receives a bounded 96 KiB package;
- large saved results are represented by stable job, result, and evidence IDs;
- OpenAI, Perplexity, and Mistral requests receive an opaque, stable cache key
  derived from provider, model, and frozen instructions;
- full records remain in PostgreSQL for retrieval and audit.

These controls reduce repeated context without rewriting protected instructions.
They are predictable and should remain the baseline even if semantic compression
is added.

## Evaluated compression options

### 1. Provider prompt caching — recommended first

Prompt caching reduces the billed or processed repeated prefix while preserving
the exact prompt. It is the lowest-risk optimization for stable system
instructions, schemas, and shared project context. OpenAI exposes prompt cache
keys and retention controls, Gemini supports implicit and explicit context
caching, and OpenRouter exposes cache controls for supported upstream providers.

References:

- [OpenAI prompt caching](https://platform.openai.com/docs/guides/prompt-caching)
- [Gemini context caching](https://ai.google.dev/gemini-api/docs/caching)
- [OpenRouter chat API cache controls](https://openrouter.ai/docs/api/api-reference/chat/send-chat-completion-request)

Caching lowers repeated processing; it does not shorten the logical context and
must not replace Rori's model-call checkpointing.

### 2. Microsoft LLMLingua — candidate for an evaluated sidecar

[Microsoft LLMLingua](https://github.com/microsoft/LLMLingua) provides
LLMLingua, LongLLMLingua, and LLMLingua-2 prompt compression. It uses a local
model through the Python/Transformers stack. Microsoft's transparency notes say
that aggressive compression and short prompts can lose information, compressed
text can be difficult for humans to read, and instructions are particularly
sensitive. See the
[LLMLingua Responsible AI FAQ](https://github.com/microsoft/LLMLingua/blob/main/Transparency_FAQ.md).

For Rori, LLMLingua should run only as an optional, version-pinned sidecar and
only after an evaluation corpus proves acceptable claim recall and citation
retention. It must fail open to the original context, never to an empty prompt.

### 3. Deterministic selection and deduplication — recommended

Before semantic compression, remove exact duplicate record bodies and select
saved records by stable priority, recency, project, and evidence linkage. Record
the included and omitted IDs in a manifest. This saves tokens while keeping the
input understandable and reproducible.

## Protected content

No compressor may rewrite or omit:

- system and role instructions;
- tool schemas, allowed capabilities, or policy results;
- the current user request;
- approval proposals or authority scope;
- record IDs, readable references, hashes, and signatures;
- source URLs and evidence classification;
- output JSON schemas.

Only retrieved document bodies, prior conversation excerpts, and verbose saved
reports are eligible. The original text and compressed-text hash must stay linked
to the generation checkpoint.

## Adoption gate

Do not enable semantic compression globally until tests measure:

1. task success against the uncompressed baseline;
2. claim and citation recall;
3. policy and authority preservation;
4. malformed structured-output rate;
5. tokens and cost saved after compressor overhead;
6. latency and failure behavior;
7. replay from the saved original and compression manifest.

The recommended next implementation is cache-hit and cached-token telemetry plus
a deterministic record-selection manifest. LLMLingua follows as an opt-in experiment
for long retrieved documents, never as a hidden rewrite of every request.

## APINex opt-in gateway

APINex is available as an optional text-specialist provider, disabled by default. See [the APINex setup guide](apinex.md) for encrypted keys, a persistent organization feature switch, free-category restrictions, authenticated catalog lookup and account-reported allowance. No account credits are created or transferred by Rori.
