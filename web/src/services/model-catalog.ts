export type CatalogModel = {
  id: string;
  name: string;
  contextLength: number | null;
  inputPricePerMillion: number | null;
  outputPricePerMillion: number | null;
  providers: string[];
  free: boolean;
  tools: boolean;
  structuredOutput: boolean;
};

type UnknownRecord = Record<string, unknown>;

function record(value: unknown): UnknownRecord {
  return typeof value === "object" && value !== null ? value as UnknownRecord : {};
}

function number(value: unknown): number | null {
  const parsed = typeof value === "number" ? value : typeof value === "string" ? Number(value) : NaN;
  return Number.isFinite(parsed) ? parsed : null;
}

export function normalizeOpenRouterModel(value: unknown): CatalogModel | null {
  const item = record(value);
  if (typeof item.id !== "string") return null;
  const pricing = record(item.pricing);
  const parameters = Array.isArray(item.supported_parameters) ? item.supported_parameters.filter((entry): entry is string => typeof entry === "string") : [];
  const prompt = number(pricing.prompt);
  const completion = number(pricing.completion);
  return {
    id: item.id,
    name: typeof item.name === "string" ? item.name : item.id,
    contextLength: number(item.context_length),
    inputPricePerMillion: prompt === null ? null : prompt * 1_000_000,
    outputPricePerMillion: completion === null ? null : completion * 1_000_000,
    providers: ["OpenRouter"],
    free: prompt === 0 && completion === 0,
    tools: parameters.includes("tools"),
    structuredOutput: parameters.includes("structured_outputs") || parameters.includes("response_format"),
  };
}

export function normalizeHuggingFaceModel(value: unknown): CatalogModel | null {
  const item = record(value);
  if (typeof item.id !== "string") return null;
  const providers = Array.isArray(item.providers) ? item.providers.map(record).filter((provider) => provider.status === "live") : [];
  const priced = providers.map((provider) => ({ provider, pricing: record(provider.pricing) }));
  const inputs = priced.map(({ pricing }) => number(pricing.input)).filter((entry): entry is number => entry !== null);
  const outputs = priced.map(({ pricing }) => number(pricing.output)).filter((entry): entry is number => entry !== null);
  const contexts = providers.map((provider) => number(provider.context_length)).filter((entry): entry is number => entry !== null);
  return {
    id: item.id,
    name: item.id,
    contextLength: contexts.length ? Math.max(...contexts) : null,
    inputPricePerMillion: inputs.length ? Math.min(...inputs) : null,
    outputPricePerMillion: outputs.length ? Math.min(...outputs) : null,
    providers: providers.map((provider) => String(provider.provider)).filter(Boolean),
    free: providers.some((provider) => provider.is_free === true),
    tools: providers.some((provider) => provider.supports_tools === true),
    structuredOutput: providers.some((provider) => provider.supports_structured_output === true),
  };
}

export function normalizeModelCatalog(provider: "openrouter" | "huggingface", payload: unknown, query = "", limit = 50): CatalogModel[] {
  const data = record(payload).data;
  if (!Array.isArray(data)) return [];
  const normalize = provider === "openrouter" ? normalizeOpenRouterModel : normalizeHuggingFaceModel;
  const needle = query.trim().toLowerCase();
  return data.map(normalize).filter((item): item is CatalogModel => item !== null)
    .filter((item) => !needle || `${item.id} ${item.name} ${item.providers.join(" ")}`.toLowerCase().includes(needle))
    .slice(0, Math.max(1, Math.min(limit, 100)));
}
