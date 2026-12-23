export type ModelProviderCatalogEntry = {
  id: string;
  name: string;
  summary: string;
  access: "multi-model" | "direct";
  runtime: "enabled" | "catalog-only";
  freeUsage: string;
  examples: string[];
  keyUrl: string;
  modelsUrl: string;
  docsUrl: string;
  liveCatalog?: "openrouter" | "huggingface";
  tokenType: string;
  tokenSteps: string[];
  jarvisSetup: string;
};

export const modelProviderCatalog: ModelProviderCatalogEntry[] = [
 {id:"apinex",name:"APINex",summary:"Third-party multi-model gateway with account-scoped free-category models. Explicit opt-in required.",access:"multi-model",runtime:"enabled",freeUsage:"The provider advertises a free-category allowance; verify the current account quota. Free-category subscriptions can cost money.",examples:["free/kimi-k3"],keyUrl:"https://apinex.bond/keys",modelsUrl:"https://apinex.bond/models?group=free",docsUrl:"https://apinex.bond/developers/models/chat",tokenType:"APINex account API key",tokenSteps:["Sign in to APINex and open API Keys. Account creation and provider terms are handled there.","Create and copy a key. Store it under APINex in the Rori vault.","Enable the APINex feature switch, refresh the authenticated catalog, then test an exact free/ model ID."],jarvisSetup:"APINex is off by default. The vault panel controls organization-wide access and free-only mode. Use apinex::free/model-id for specialists; tool-enabled executive routing is not supported by this adapter."},
  {
    id: "huggingface", name: "Hugging Face Inference Providers",
    summary: "One fine-grained token routes chat requests across providers such as Cerebras, Groq, Together, Fireworks, and others.",
    access: "multi-model", runtime: "enabled", freeUsage: "Official free tier; current limits are shown by Hugging Face.",
    examples: ["openai/gpt-oss-120b:fastest", "deepseek-ai/DeepSeek-R1:cheapest"],
    keyUrl: "https://huggingface.co/settings/tokens/new?tokenType=fineGrained",
    modelsUrl: "https://huggingface.co/models?inference_provider=all&pipeline_tag=text-generation",
    docsUrl: "https://huggingface.co/docs/inference-providers/en/index", liveCatalog: "huggingface",
    tokenType: "Fine-grained user access token",
    tokenSteps: ["Sign in to Hugging Face and open Access Tokens.", "Create a fine-grained token for Rori.", "Enable “Make calls to Inference Providers” and copy the token."],
    jarvisSetup: "Choose Hugging Face in the vault, paste the token, test openai/gpt-oss-120b:fastest, then use huggingface::model-id in a specialist route.",
  },
  {
    id: "openrouter", name: "OpenRouter",
    summary: "A single API key for a broad model catalog with unified billing, provider fallback, and cost-aware routing.",
    access: "multi-model", runtime: "enabled", freeUsage: "Free model routes may appear in the live catalog; limits vary by route.",
    examples: ["anthropic/claude-sonnet-4.6", "google/gemini-3.1-flash-lite"],
    keyUrl: "https://openrouter.ai/settings/keys", modelsUrl: "https://openrouter.ai/models",
    docsUrl: "https://openrouter.ai/docs/quickstart", liveCatalog: "openrouter",
    tokenType: "OpenRouter API key",
    tokenSteps: ["Sign in to OpenRouter and open Settings → Keys.", "Create a named key and configure a credit limit when appropriate.", "Copy the key and review the Models catalog for an exact model ID."],
    jarvisSetup: "Choose OpenRouter, store the key, test a low-cost model, then use openrouter::vendor/model in a specialist route.",
  },
  {
    id: "perplexity", name: "Perplexity Agent API",
    summary: "Research-focused API with current web retrieval. Rori grants its web-search capability only to frozen research jobs.",
    access: "multi-model", runtime: "enabled", freeUsage: "Requires provider credit; check the current account terms.",
    examples: ["openai/gpt-5.6-luna"], keyUrl: "https://www.perplexity.ai/account/api/keys",
    modelsUrl: "https://docs.perplexity.ai/getting-started/models", docsUrl: "https://docs.perplexity.ai/docs/agent-api/quickstart",
    tokenType: "Perplexity API key",
    tokenSteps: ["Open the Perplexity API Console and select or create a project.", "Open API Keys and generate a new project key.", "Confirm billing or available credit, then copy the key."],
    jarvisSetup: "Choose Perplexity and test the Agent API model. Selecting it for research grants only the governed perplexity.web_search capability.",
  },
  {
    id: "google-gemini", name: "Google Gemini",
    summary: "Direct Gemini API access for fast, long-context and multimodal specialist work.",
    access: "direct", runtime: "enabled", freeUsage: "AI Studio offers model-dependent free usage and published rate limits.",
    examples: ["gemini-3.5-flash-lite"], keyUrl: "https://aistudio.google.com/app/apikey",
    modelsUrl: "https://ai.google.dev/gemini-api/docs/models", docsUrl: "https://ai.google.dev/gemini-api/docs/api-key",
    tokenType: "Gemini authorization or restricted API key",
    tokenSteps: ["Open Google AI Studio → API Keys and select a Cloud project.", "Create an authorization key, or restrict a standard key to the Gemini API.", "Copy the key and verify the project has quota or billing for the selected model."],
    jarvisSetup: "Choose Google Gemini, store the key, and test an exact model ID such as gemini-3.5-flash-lite.",
  },
  {
    id: "groq", name: "GroqCloud",
    summary: "Low-latency inference for supported open models through an OpenAI-compatible API.",
    access: "multi-model", runtime: "enabled", freeUsage: "Developer limits depend on the active GroqCloud plan.",
    examples: ["llama-3.1-8b-instant"], keyUrl: "https://console.groq.com/keys",
    modelsUrl: "https://console.groq.com/docs/models", docsUrl: "https://console.groq.com/docs/quickstart",
    tokenType: "Project-scoped Groq API key",
    tokenSteps: ["Select the intended organization and project in GroqCloud.", "Open API Keys and create a named key; owner or developer access is required.", "Copy the key and review the project rate limits."],
    jarvisSetup: "Choose Groq, paste the gsk_ key, and test a model currently listed by Groq before assigning groq::model.",
  },
  {
    id: "mistral", name: "Mistral AI",
    summary: "Direct European model provider with chat, reasoning, coding, and specialist models.",
    access: "direct", runtime: "enabled", freeUsage: "Provider billing or trial eligibility is account-specific.",
    examples: ["mistral-small-latest"], keyUrl: "https://console.mistral.ai/api-keys",
    modelsUrl: "https://docs.mistral.ai/getting-started/models/models_overview", docsUrl: "https://docs.mistral.ai/getting-started/quickstart",
    tokenType: "Mistral API key",
    tokenSteps: ["Sign in to La Plateforme and select the intended workspace.", "Enable billing or an eligible trial, then open API Keys.", "Create a named key and copy it when displayed."],
    jarvisSetup: "Choose Mistral, store the key, and test mistral-small-latest or another model from the official catalog.",
  },
  {
    id: "openai", name: "OpenAI",
    summary: "Direct Responses API access used by the executive path and available to specialists.",
    access: "direct", runtime: "enabled", freeUsage: "API usage is billed separately from ChatGPT subscriptions.",
    examples: ["gpt-5.6-terra", "gpt-5.6-sol"], keyUrl: "https://platform.openai.com/api-keys",
    modelsUrl: "https://platform.openai.com/docs/models", docsUrl: "https://platform.openai.com/docs/api-reference/responses",
    tokenType: "Project API key or service-account key",
    tokenSteps: ["Sign in to the OpenAI API Platform and select the intended project.", "Open API Keys and create a project or service-account secret key.", "Copy it once, then configure project billing and usage limits."],
    jarvisSetup: "Choose OpenAI for API keys. Use Codex/OpenAI compatible only when the credential belongs to that compatible endpoint. Test a small model first.",
  },
  {
    id: "anthropic", name: "Anthropic Claude",
    summary: "Direct Claude Messages API access for engineering, review, and long-context specialist work.",
    access: "direct", runtime: "enabled", freeUsage: "API usage requires Console credit or an eligible provider plan.",
    examples: ["claude-sonnet-4-6"], keyUrl: "https://console.anthropic.com/settings/keys",
    modelsUrl: "https://docs.anthropic.com/en/docs/about-claude/models/overview", docsUrl: "https://docs.anthropic.com/en/api/getting-started",
    tokenType: "Claude Console API key",
    tokenSteps: ["Sign in to Claude Console and open Account Settings → API Keys.", "Choose the key type and expiration, then create and copy the key.", "If the key spans workspaces, copy the wrkspc_ ID from Settings → Workspaces."],
    jarvisSetup: "Choose Anthropic, add the optional workspace ID for multi-workspace keys, then test an exact Claude model ID.",
  },
  {
    id: "together", name: "Together AI",
    summary: "Large catalog of open models and multimodal inference behind a single provider key.",
    access: "multi-model", runtime: "catalog-only", freeUsage: "Check the current account credit and pricing before use.",
    examples: ["meta-llama/Llama-3.3-70B-Instruct-Turbo"], keyUrl: "https://api.together.ai/settings/api-keys",
    modelsUrl: "https://api.together.ai/models", docsUrl: "https://docs.together.ai/docs/quickstart",
    tokenType: "Together project API key",
    tokenSteps: ["Register or sign in to Together AI and select a project.", "Open the API Keys page and create a named key.", "Copy it immediately; Together displays a new key only once."],
    jarvisSetup: "Together is documented for discovery. Use Hugging Face routing to reach supported Together-hosted models until a direct Rori adapter is enabled.",
  },
  {
    id: "fireworks", name: "Fireworks AI",
    summary: "Serverless and dedicated inference for open and fine-tuned models.",
    access: "multi-model", runtime: "catalog-only", freeUsage: "Check the current account credit and pricing before use.",
    examples: ["accounts/fireworks/models/deepseek-v3p1"], keyUrl: "https://fireworks.ai/account/api-keys",
    modelsUrl: "https://fireworks.ai/models", docsUrl: "https://docs.fireworks.ai/getting-started/introduction",
    tokenType: "Fireworks API key",
    tokenSteps: ["Create or sign in to a Fireworks account.", "Open Account → API Keys and generate a key for the intended environment.", "Copy the key and verify account credit and model availability."],
    jarvisSetup: "Fireworks is documented for discovery. Use Hugging Face routing for supported Fireworks models until a direct Rori adapter is enabled.",
  },
];
