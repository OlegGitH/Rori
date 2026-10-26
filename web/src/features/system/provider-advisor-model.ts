import { modelProviderCatalog } from "@/config/model-provider-catalog";
import type { ProviderAdvisor, ProviderReadiness } from "@/services/provider-advisor";
import type { ModelAssessment, ModelProfile } from "@/types/models";

export type Workload = "routine" | "coding" | "research" | "analysis" | "orchestration";
export type Preference = "balanced" | "cost" | "speed" | "quality";
export const workloads: Record<Workload, { title: string; role: string; summary: string }> = {
  routine: { title: "Tag, extract or summarize", role: "research", summary: "Start with an efficient model and check a small sample before processing a batch." },
  coding: { title: "Code or review a change", role: "engineering", summary: "Compare patch correctness and test evidence. A lower price per token is not always a lower cost per completed task." },
  research: { title: "Research current news or sources", role: "research", summary: "Fresh claims need retrieved sources. Model knowledge alone is not a current-news feed." },
  analysis: { title: "Difficult reasoning or critique", role: "critic", summary: "Escalate effort when the task needs it, then inspect the evidence and independent critic review." },
  orchestration: { title: "Coordinate agents and tools", role: "jarvis", summary: "The executive needs verified function-tool support. Text-only specialist adapters are excluded." },
};
const fits: Record<Workload, string[]> = {
  routine: ["google-gemini", "groq", "apinex", "openrouter", "huggingface", "openai", "anthropic", "mistral"],
  coding: ["anthropic", "openai", "google-gemini", "openrouter", "apinex", "mistral", "huggingface"],
  research: ["perplexity"],
  analysis: ["anthropic", "openai", "google-gemini", "openrouter", "apinex", "mistral"],
  orchestration: ["openai", "anthropic", "google-gemini"],
};
const reasons: Record<string, string> = {
  "google-gemini": "Consider an efficient Gemini route for repeated text work; choose a higher-capability route only after evaluating your task.",
  groq: "Candidate for low-latency text specialists. Check the selected model’s report quality and rate limits.",
  apinex: "Candidate for low-cost experiments on non-sensitive supplied text. Free-category access depends on the account; it does not add live web retrieval.",
  anthropic: "Candidate for engineering and critique. Compare the selected route against your tests and reviewed outputs.",
  openai: "Candidate for tool coordination, structured work and engineering using Rori’s direct adapter.",
  perplexity: "Rori can grant its governed web-search capability to research jobs. Inspect returned sources before accepting claims.",
  openrouter: "Useful for comparing model routes behind one gateway; upstream access, prices and fallback behavior vary by route.",
  huggingface: "Useful for open-model specialists through inference-provider routing. Test the exact routed model before assigning work.",
  mistral: "A direct-provider option for text specialists; evaluate it on the same task set and output requirements.",
};
export interface Recommendation {
  provider: string; name: string; model: string; reference: string; ready: boolean;
  status: string; reason: string; nextStep: string; example: boolean; source: string;
  testedAt: string | null; inputPrice: number | null; outputPrice: number | null;
  reviewedSamples: number; reviewedScore: number | null;
}
interface Readiness { ready: boolean; status: string; nextStep: string }
const unavailable = (status: string, nextStep: string): Readiness => ({ ready: false, status, nextStep });

function routeReadiness(connection: ProviderReadiness | undefined, profile: ModelProfile | undefined, task: Workload): Readiness {
  if (!connection?.configured) return unavailable("Key not configured", "Store an API key in the vault, test an exact model, then register its route under Models.");
  if (connection.source === "environment") return unavailable("Environment key · unverified here", "The runtime uses an environment key. A test of a different vault key cannot verify it.");
  if (connection.last_test_status === "failed") return unavailable("Connection test failed", "Inspect the credential test and provider account, then retest the intended model.");
  if (connection.last_test_status !== "connected" || !connection.last_test_model) return unavailable("Connection test needed", "Test the intended key and model in the vault. A past test is not a live health guarantee.");
  if (!profile) return unavailable("Test passed · register route", "Register this tested route under Models, verify prices and review the routing policy.");
  if (profile.mode === "disabled") return unavailable("Route disabled", "Review the disabled route under Models before considering it.");
  if (["exhausted", "unavailable"].includes(profile.status)) return unavailable(`Route ${profile.status}`, "Inspect the route health and provider quota before retrying.");
  if (task === "orchestration" && !profile.function_tools) return unavailable("Tool support not verified", "Register a tool-capable route and verify its runtime capabilities under Models.");
  return { ready: true, status: "Ready to consider", nextStep: "Inspect the current routing policy under Models before assigning this route." };
}
function integrationRestriction(data: ProviderAdvisor, id: string, model: string): Readiness | null {
  if (id !== "apinex") return null;
  const nextStep = "Review the APINex switch and exact free/ model ID in the vault.";
  if (!data.apinex.enabled) return unavailable("APINex switched off", nextStep);
  if (data.apinex.free_only && !model.startsWith("free/")) return unavailable("Free-category restriction", nextStep);
  return null;
}
function reviewedAssessment(profile: ModelProfile | undefined, task: Workload): ModelAssessment | undefined {
  return Object.entries(profile?.stats ?? {})
    .filter(([slot, assessment]) => slot.startsWith(workloads[task].role + "/") && assessment.eligible && assessment.scored >= 5)
    .map(([, assessment]) => assessment).sort((a, b) => b.quality - a.quality)[0];
}
function candidate(data: ProviderAdvisor, id: string, task: Workload): Recommendation {
  const entry = modelProviderCatalog.find(item => item.id === id)!;
  // Never borrow verification from another provider or compatible endpoint.
  const connection = data.connections.find(item => item.provider === id);
  const model = connection?.last_test_model || entry.examples[0];
  const reference = `${id}::${model}`;
  const profile = data.profiles.find(item => item.reference === reference);
  const readiness = integrationRestriction(data, id, model) ?? routeReadiness(connection, profile, task);
  const measured = reviewedAssessment(profile, task);
  return {
    provider: id, name: entry.name, model, reference, ...readiness,
    reason: reasons[id], example: !connection?.last_test_model, source: entry.docsUrl,
    testedAt: connection?.last_tested_at ?? null,
    inputPrice: profile?.input_usd_per_m ?? null, outputPrice: profile?.output_usd_per_m ?? null,
    reviewedSamples: measured?.scored ?? 0, reviewedScore: measured?.quality ?? null,
  };
}
function knownPrice(item: Recommendation) { return item.inputPrice !== null && item.outputPrice !== null; }
function rank(item: Recommendation, preference: Preference, fit: number): number {
  if (preference === "cost" && knownPrice(item)) return (item.inputPrice! + item.outputPrice!) / 2;
  if (preference === "quality" && item.reviewedScore !== null) return -item.reviewedScore;
  if (preference === "speed") return ["groq", "google-gemini", "mistral", "openai", "anthropic", "apinex", "openrouter", "huggingface", "perplexity"].indexOf(item.provider);
  return fit;
}
export function recommendations(data: ProviderAdvisor, task: Workload, preference: Preference, directOnly: boolean): Recommendation[] {
  return fits[task].filter(id => !directOnly || modelProviderCatalog.find(entry => entry.id === id)?.access === "direct")
    .map((id, index) => { const item = candidate(data, id, task); return { item, rank: rank(item, preference, index) }; })
    .sort((a, b) => Number(b.item.ready) - Number(a.item.ready)
      || (preference === "cost" ? Number(knownPrice(b.item)) - Number(knownPrice(a.item)) : 0)
      || a.rank - b.rank)
    .map(({ item }) => item);
}
export interface UsageNotice { id: string; tone: "warning" | "critical" | "info"; title: string; detail: string }
export function budgetNotice(id: string, title: string, spent: number, limit: number | null): UsageNotice | null {
  if (limit === null || limit <= 0 || spent / limit < .8) return null;
  return {
    id, tone: spent >= limit ? "critical" : "warning", title: `${title}: ${Math.round(spent / limit * 100)}% used`,
    detail: `$${spent.toFixed(4)} of $${limit.toFixed(2)}. Budget accounting includes saved spend, conservative estimates and active reservations; it is not the provider invoice.`,
  };
}
export function usageNotices(data: ProviderAdvisor): UsageNotice[] {
  const notices = [
    budgetNotice("day", "Daily budget", data.budget.spent_today_usd, data.budget.settings.daily_usd),
    budgetNotice("month", "Monthly budget", data.budget.spent_month_usd, data.budget.settings.monthly_usd),
  ];
  for (const [id, limit] of Object.entries(data.budget.settings.provider_monthly_usd)) notices.push(budgetNotice(id, `${id} monthly budget`, data.budget.provider_month_usd[id] ?? 0, limit));
  const out = notices.filter((notice): notice is UsageNotice => notice !== null);
  if (data.usage.totals.missing_usage_attempts > 0) out.push({ id: "missing", tone: "warning", title: "Some provider usage is unknown", detail: `${data.usage.totals.missing_usage_attempts} finished attempts have no complete token report. Their full consumption cannot be reconstructed from these records.` });
  if (data.usage.totals.unpriced_tokens > 0) out.push({ id: "unpriced", tone: "info", title: "Some tokens have no verified price", detail: `${data.usage.totals.unpriced_tokens.toLocaleString("en-US")} tokens used an unpriced route or a legacy model reference. Conservative budget estimates are shown separately.` });
  return out;
}
