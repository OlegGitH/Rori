# Model providers and budgets

Rori calls model providers with your own API keys. This guide covers keys, how a
model is chosen, and how spending is limited.

## Providers

| Provider | Prefix | Roles | Rori tools |
| --- | --- | --- | --- |
| OpenAI | `openai` | All | Yes |
| Anthropic | `anthropic` | All | Yes |
| Google Gemini | `google-gemini` | All | Yes |
| Perplexity | `perplexity` | Research | No, uses its own web search |
| Mistral | `mistral` | Specialists | No |
| Groq | `groq` | Specialists | No |
| OpenRouter | `openrouter` | Specialists | No |
| Your own server, such as Ollama | `local` | All | Yes, if the model supports them |
| Hugging Face Inference Providers | `huggingface` | Specialists | No |
| APINex | `apinex` | Specialists, off by default | No |

A specialist on a route without Rori tools can only reason over the text it is
given. It cannot read files, fetch pages or propose commands.

A gateway receives your prompts, and Rori cannot verify which model it really
serves. A `custom` credential can be stored and tested, but is not used for runs.

## Add a key

1. Create an API key in the provider's own console. A chat subscription is not an
   API key.
2. Open **Settings → Credential vault**, choose the provider and paste the key.
   Leave the endpoint empty unless you need another one.
3. Run **Test** with an exact model ID. It sends one small request that can cost
   money. A passed test does not prove remaining credit or access to other models.

For an Anthropic key that covers several workspaces, also enter the `wrkspc_...`
ID. For Hugging Face, create a fine-grained token that may only call Inference
Providers.

Keys are encrypted before they are stored, and the browser sees only the last four
characters. A key set in the environment, such as `OPENAI_API_KEY`, takes
precedence over the vault.

| Test result | What to do |
| --- | --- |
| Billing | Add credit in the provider account. Retrying does not help |
| Rate limit | Wait for the reset |
| Authentication | Check the key and its permissions |
| Model | Check the exact model ID and endpoint |
| Request | Check that the model supports the request |
| Unavailable | Try again later |

## Routes

A route is written `provider::model`. The defaults in `compose.yaml` are:

| Setting | Used for | Default |
| --- | --- | --- |
| `RORI_QUICK_MODEL` | Executive, simple work | `openai::gpt-5.6-luna` |
| `RORI_STANDARD_MODEL` | Executive, normal work | `openai::gpt-5.6-terra` |
| `RORI_HARD_MODEL` | Executive, hard work | `openai::gpt-5.6-sol` |
| `RORI_RESEARCH_MODEL` | Research | `google-gemini::gemini-3.5-flash-lite` |
| `RORI_ENGINEERING_MODEL` | Engineering | `anthropic::claude-sonnet-4-6` |
| `RORI_CRITIC_MODEL` | Critic | `anthropic::claude-sonnet-4-6` |

Difficulty is a fixed score from the length of the request, certain words and
whether it belongs to a project. A specialist whose provider has no key uses the
executive's model. The executive needs a provider with Rori tools.

To run without OpenAI, point the executive at another provider in `.env`, using
model IDs your account can use, and run `docker compose up -d`:

```sh
RORI_QUICK_MODEL=anthropic::claude-sonnet-4-6
RORI_STANDARD_MODEL=anthropic::claude-sonnet-4-6
RORI_HARD_MODEL=anthropic::claude-sonnet-4-6
```

A model you name when you submit a run is used for its executive.

### Local models

> **Experimental.** Tests cover this route with a simulated server. Reports about real
> models are welcome.

Rori can run every role on a model server of your own, without an API key. The server
must offer the OpenAI **Responses** API (`/v1/responses`) with function tools and JSON
schemas. Ollama has that API since version 0.13.3.

1. Let containers reach the server. Docker Desktop does this by itself. On Linux, Ollama
   listens on `127.0.0.1` only, so set `OLLAMA_HOST=172.17.0.1`, the usual address of the
   Docker bridge. With `0.0.0.0`, everybody on your network can use the model.
2. Raise the context size, for example `OLLAMA_CONTEXT_LENGTH=32768`. The default of 4,096
   tokens is too small for agent prompts. More context needs more memory.
3. Choose a model that supports tools, for example `ollama pull qwen3`.
4. Add this to `.env` and run `docker compose up -d`:

```sh
RORI_LOCAL_MODEL_URL=http://local-model:11434/v1/responses
RORI_QUICK_MODEL=local::qwen3
RORI_STANDARD_MODEL=local::qwen3
RORI_HARD_MODEL=local::qwen3
```

`local-model` is the computer that runs Docker. For another one on your network, also set
`RORI_LOCAL_MODEL_HOST` to its IP address. Specialists without a key of their own use the
executive's model, so these lines cover all roles.

What to expect:

- **Speed.** A call must finish within about three minutes, with up to 4,096 output tokens.
  A slow computer needs a smaller model.
- **Quality.** Agents rely on tool calls and strict JSON. Small models often get them
  wrong, and the job then fails. The critic is only as good as the model behind it.
- **Cost** is recorded as $0. Token limits still apply.
- **Access.** Only model calls may use this address. Web reading and other tools still
  refuse private addresses. If the network rules are enforced, allow the host there too.

### Fallbacks

`RORI_FALLBACK_MODELS` lists fallback routes for the executive. The specialists have
`RORI_RESEARCH_FALLBACK_MODELS`, `RORI_ENGINEERING_FALLBACK_MODELS` and
`RORI_CRITIC_FALLBACK_MODELS`. Each takes a comma-separated list. When a route runs
out of credit, or keeps failing, the step moves to the next one. When all are
exhausted, the run waits. See [exhausted quota](execution-and-recovery.md#exhausted-quota).

Routes are fixed when a run is submitted. A later change affects new runs only.

### Perplexity search

With a Perplexity research route, research jobs may use the provider's own web
search. Results are saved as `provider_retrieved_unverified`: a source was found,
but nobody checked it.

### APINex

APINex is a third-party gateway. An administrator must enable it in the vault and
may restrict it to model IDs that start with `free/`. A separate rule under
**Models** picks its models for research and the critic.

## Model steward

The model steward updates routes from results. It runs every 15 minutes and uses
the last 30 days of records. It sends no model requests, except a one-word probe of
a failing model at most every 30 minutes.

For each role and difficulty it looks at critic scores, success rate, cost, latency
and recent failures. It then prefers the **cheapest** healthy model whose quality is
close to the best: within 1.5 points for quick work, 0.75 for standard and 0.3 for
hard, on the critic's 0 to 10 scale. Models with few results are pulled toward an
average score. If you overturn a critic in **Agent Court**, your score is used.

By default 10% of quick and standard runs try a model with few results
(`RORI_EXPLORATION_RATE`). Hard work never does.

You can mark a model as preferred or disabled and record its price under
**Settings → Models & costs**. Set `RORI_MODEL_STEWARD=false` to stop the steward.

Critic scores are opinions of a model. Treat the ranking as a heuristic.

## Budgets

Before each call, Rori estimates its cost from the input size, the maximum output
and the model's price. It reserves that amount against every limit at once, so
parallel calls cannot overrun a limit together. After the call, the recorded cost
replaces the reservation.

| Limit | Default | Resets |
| --- | --- | --- |
| Per run | $2 and 3,000,000 tokens | Never; an operator can raise it |
| Per day | $25 | Midnight UTC |
| Per month | $300 | First of the month, UTC |
| Per provider and month | None | First of the month, UTC |

When a call does not fit, the step moves to a cheaper route in its list. If none
fits, the run pauses at its checkpoint. New runs are refused with HTTP `402` while
the daily or monthly limit is used up.

Change limits under **Costs & budgets** or with `PUT /v1/budgets`. The `RORI_*_BUDGET_*`
settings apply only when an organization is created. `0` means no limit there.

Costs are **estimates**, not invoices:

- A model without a price is counted at $15 per million input tokens and $75 per
  million output tokens.
- A provider may charge for a request that was interrupted before Rori got an
  answer.
- Credential tests and work done by external assistants are not included.

Also set a spending limit in your provider account.

## Fewer tokens

Rori starts a run with the last twelve conversation turns, reuses saved responses
on a retry, shortens long tool results and summarizes earlier turns when a job gets
long. The full records stay in PostgreSQL. OpenAI, Perplexity and Mistral requests
carry a stable cache key, so repeated instructions can be cached by the provider.
