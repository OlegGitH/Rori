import { describe, expect, it } from "vitest";
import { modelProviderCatalog } from "@/config/model-provider-catalog";
import { normalizeHuggingFaceModel, normalizeModelCatalog, normalizeOpenRouterModel } from "@/services/model-catalog";

describe("model catalog normalization", () => {
  it("publishes actionable token instructions and official HTTPS links for every provider", () => {
    expect(modelProviderCatalog.length).toBeGreaterThanOrEqual(10);
    for (const provider of modelProviderCatalog) {
      expect(provider.tokenSteps.length).toBeGreaterThanOrEqual(3);
      expect(provider.tokenType.length).toBeGreaterThan(5);
      expect(provider.jarvisSetup.length).toBeGreaterThan(30);
      expect([provider.keyUrl, provider.modelsUrl, provider.docsUrl].every((url) => url.startsWith("https://"))).toBe(true);
    }
  });

  it("converts OpenRouter token prices to per-million prices", () => {
    const model = normalizeOpenRouterModel({ id: "vendor/model", name: "Model", context_length: 128000, pricing: { prompt: "0.000002", completion: "0.000006" }, supported_parameters: ["tools", "response_format"] });
    expect(model).toMatchObject({ id: "vendor/model", contextLength: 128000, inputPricePerMillion: 2, outputPricePerMillion: 6, tools: true, structuredOutput: true });
  });

  it("selects the cheapest published Hugging Face route and aggregates capabilities", () => {
    const model = normalizeHuggingFaceModel({ id: "org/model", providers: [
      { provider: "fast", status: "live", context_length: 32000, pricing: { input: 1, output: 3 }, supports_tools: true },
      { provider: "cheap", status: "live", context_length: 128000, pricing: { input: 0.2, output: 0.7 }, supports_structured_output: true, is_free: true },
      { provider: "offline", status: "error", pricing: { input: 0, output: 0 } },
    ] });
    expect(model).toMatchObject({ id: "org/model", contextLength: 128000, inputPricePerMillion: 0.2, outputPricePerMillion: 0.7, providers: ["fast", "cheap"], free: true, tools: true, structuredOutput: true });
  });

  it("filters normalized models by model or upstream name", () => {
    const payload = { data: [
      { id: "org/alpha", providers: [{ provider: "groq", status: "live" }] },
      { id: "org/beta", providers: [{ provider: "together", status: "live" }] },
    ] };
    expect(normalizeModelCatalog("huggingface", payload, "groq").map((item) => item.id)).toEqual(["org/alpha"]);
  });
});
