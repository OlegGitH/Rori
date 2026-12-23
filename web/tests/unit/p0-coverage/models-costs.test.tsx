// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { CostsPage, ModelsPage } from "@/features/models/models-page";
import type { BudgetStatus, ModelOverview, ModelPolicyRecord, ModelProfile } from "@/types/models";

const models = vi.hoisted(() => ({ overview: vi.fn(), update: vi.fn(), refresh: vi.fn(), updateBudget: vi.fn() }));
const apinex = vi.hoisted(() => ({ routing: vi.fn(), saveRouting: vi.fn(), models: vi.fn() }));
vi.mock("@/services/models", () => ({ modelService: models }));
vi.mock("@/services/apinex", () => ({ apinexService: apinex }));
// The advisor panel has its own coverage; here it is a boundary.
vi.mock("@/features/system/provider-advisor-panel", () => ({ ProviderAdvisorPanel: () => null }));

const now = "2026-10-25T12:00:00Z";
const profile = (reference: string, patch: Partial<ModelProfile> = {}): ModelProfile => ({
  reference, provider: reference.split("::")[0], model: reference.split("::")[1], input_usd_per_m: 1, output_usd_per_m: 4, price_source: "builtin",
  function_tools: true, mode: "auto", status: "available", status_reason: "", status_changed_at: null, last_probe_at: null, last_probe_ok: null,
  stats: { "research/standard": { reference, quality: 7.25, scored: 4, samples: 9, success_rate: 0.9, cost_per_call_usd: 0.01, priced: true, latency_ms: 900, status: "available", eligible: true } }, updated_at: now, ...patch,
});
const policy = (): ModelPolicyRecord => ({ version: 7, created_at: now, digest: "d", policy: { slots: { "research/standard": { routes: ["openai::alpha", "gemini::beta"], explore: ["deepseek::gamma"] }, "critic/hard": { routes: ["gemini::beta"] } } } });
const budget = (patch: Partial<BudgetStatus> = {}): BudgetStatus => ({
  settings: { run_usd: 2, run_tokens: 200000, daily_usd: 10, monthly_usd: 100, provider_monthly_usd: { openai: 40 }, exploration_rate: 0.1 }, configured: true,
  spent_today_usd: 8.5, spent_month_usd: 25, provider_month_usd: { openai: 12, gemini: 3 }, day_resets_at: "2026-10-26T00:00:00Z", month_resets_at: "2026-11-01T00:00:00Z", updated_by: "owner", updated_at: now, ...patch,
});
const overview = (patch: Partial<ModelOverview> = {}): ModelOverview => ({
  profiles: [profile("openai::alpha"), profile("gemini::beta", { status: "degraded", status_reason: "Rate limited", price_source: "operator" }), profile("deepseek::gamma", { status: "unknown", price_source: "unknown", input_usd_per_m: null, output_usd_per_m: null, function_tools: false, stats: {} })],
  policies: [policy()], budget: budget(), ...patch,
});
const metric = (label: string) => screen.getByText(label, { exact: true }).closest(".rounded-lg")?.textContent ?? "";
const loaded = () => screen.findByText("openai::alpha", { selector: "div" }, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  models.overview.mockResolvedValue(overview()); models.update.mockResolvedValue({}); models.refresh.mockResolvedValue({ published: true, routes: 3 }); models.updateBudget.mockResolvedValue(budget());
  apinex.routing.mockResolvedValue({ enabled: false, slots: {}, version: 1, catalog_checked_at: null, updated_by: "owner", updated_at: null });
});
afterEach(() => { cleanup(); vi.useRealTimers(); });

describe("model steward", () => {
  it("summarizes saved profiles and the published routing policy", async () => {
    render(<ModelsPage />);
    await loaded();
    expect(metric("Models tracked")).toContain("3");
    // Unknown counts as available until probed; degraded is surfaced separately.
    expect(metric("Available")).toContain("2");
    expect(metric("Degraded or exhausted")).toContain("1");
    expect(metric("Policy version")).toContain("v7");
    const routing = screen.getByText("Routing policy").closest(".rounded-lg") as HTMLElement;
    const research = within(routing).getByText("research").closest("tr") as HTMLElement;
    expect(research.textContent).toContain("openai::alpha");
    expect(research.textContent).toContain("gemini::beta");
    expect(research.textContent).toContain("deepseek::gamma");
    expect(within(routing).getByText("critic").closest("tr")?.textContent).toContain("—");
    expect(screen.getByText("Unpriced")).toBeDefined();
    expect(screen.getByText("Budgeted at $15 / $75 until set")).toBeDefined();
    expect(screen.getByText("Your price")).toBeDefined();
    expect(screen.getByText("Rate limited")).toBeDefined();
    expect(screen.getByText("No function tools")).toBeDefined();
  });

  it("warns when no model can run and when no policy is published", async () => {
    models.overview.mockResolvedValue(overview({ policies: [], profiles: [profile("openai::alpha", { status: "exhausted" })] }));
    render(<ModelsPage />);
    await loaded();
    expect(screen.getByRole("alert").textContent).toContain("No model can run yet.");
    expect(screen.getByText(/No policy yet\./)).toBeDefined();
    expect(metric("Policy version")).toContain("None");
  });

  it("changes a model's mode, reruns the steward and reloads saved state", async () => {
    render(<ModelsPage />);
    await loaded();
    fireEvent.change(screen.getByRole("combobox", { name: "Mode for gemini::beta" }), { target: { value: "disabled" } });
    await screen.findByText("gemini::beta is now disabled.");
    expect(models.update).toHaveBeenCalledWith({ reference: "gemini::beta", mode: "disabled" });
    expect(models.refresh).toHaveBeenCalledTimes(1);
    expect(models.overview).toHaveBeenCalledTimes(2);
  });

  it("reports a rejected change without claiming success", async () => {
    models.update.mockRejectedValueOnce(new Error("Model is quarantined"));
    render(<ModelsPage />);
    await loaded();
    fireEvent.change(screen.getByRole("combobox", { name: "Mode for openai::alpha" }), { target: { value: "preferred" } });
    expect((await screen.findByRole("alert")).textContent).toBe("Model is quarantined");
    expect(models.refresh).not.toHaveBeenCalled();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("records an operator price, and cancelling keeps the saved price", async () => {
    render(<ModelsPage />);
    await loaded();
    fireEvent.click(screen.getByRole("button", { name: "Edit price of openai::alpha" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Input price per million tokens" }), { target: { value: "2.5" } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(models.update).not.toHaveBeenCalled();
    expect(screen.queryByRole("textbox", { name: "Input price per million tokens" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Edit price of openai::alpha" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Input price per million tokens" }), { target: { value: "2.5" } });
    fireEvent.change(screen.getByRole("textbox", { name: "Output price per million tokens" }), { target: { value: "10" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Price for openai::alpha recorded.");
    expect(models.update).toHaveBeenCalledWith({ reference: "openai::alpha", input_usd_per_m: 2.5, output_usd_per_m: 10 });
  });

  it("adds a model route only in provider::model form, with or without a price", async () => {
    render(<ModelsPage />);
    await loaded();
    const route = screen.getByRole("textbox", { name: "Model route" });
    const add = screen.getByRole("button", { name: "Add model" }) as HTMLButtonElement;
    fireEvent.change(route, { target: { value: "just-a-name" } });
    expect(add.disabled).toBe(true);
    fireEvent.change(route, { target: { value: " mistral::large " } });
    expect(add.disabled).toBe(false);
    fireEvent.click(add);
    await screen.findByText("mistral::large added; it is considered from the next cycle.");
    expect(models.update).toHaveBeenLastCalledWith({ reference: "mistral::large", mode: "auto" });
    expect((route as HTMLInputElement).value).toBe("");
    fireEvent.change(route, { target: { value: "mistral::small" } });
    fireEvent.change(screen.getByRole("textbox", { name: "Input $/1M" }), { target: { value: "0.2" } });
    fireEvent.change(screen.getByRole("textbox", { name: "Output $/1M" }), { target: { value: "0.6" } });
    fireEvent.click(add);
    await screen.findByText("mistral::small added; it is considered from the next cycle.");
    expect(models.update).toHaveBeenLastCalledWith({ reference: "mistral::small", input_usd_per_m: 0.2, output_usd_per_m: 0.6 });
  });

  it("runs a steward cycle on demand", async () => {
    render(<ModelsPage />);
    await loaded();
    fireEvent.click(screen.getByRole("button", { name: /Run cycle now/ }));
    await screen.findByText("Steward cycle completed; the policy reflects the latest outcomes.");
    expect(models.refresh).toHaveBeenCalledTimes(1);
  });

  it("shows a load failure instead of empty data", async () => {
    models.overview.mockRejectedValue(new Error("Steward offline"));
    render(<ModelsPage />);
    expect((await screen.findByRole("alert")).textContent).toBe("Steward offline");
    expect(metric("Models tracked")).toContain("0");
  });

  it("polls the steward every 30 seconds while mounted", async () => {
    vi.useFakeTimers();
    render(<ModelsPage />);
    await act(async () => { await Promise.resolve(); });
    expect(models.overview).toHaveBeenCalledTimes(1);
    await act(async () => { vi.advanceTimersByTime(30_000); await Promise.resolve(); });
    expect(models.overview).toHaveBeenCalledTimes(2);
    cleanup();
    await act(async () => { vi.advanceTimersByTime(60_000); });
    expect(models.overview).toHaveBeenCalledTimes(2);
  });
});

describe("costs and budgets", () => {
  it("shows spend against each limit and provider without inventing limits", async () => {
    render(<CostsPage />);
    await screen.findByText("Save limits");
    expect(metric("Spent today")).toContain("$8.50");
    expect(metric("Spent today")).toContain("of $10.00");
    expect(metric("Spent this month")).toContain("of $100.00");
    expect(metric("Per-run limit")).toContain("200,000 tokens");
    expect(metric("Exploration")).toContain("10%");
    const spend = screen.getByText("Spend against limits").closest(".rounded-lg") as HTMLElement;
    expect(within(spend).getByText("Today").parentElement?.textContent).toContain("85%");
    expect(within(spend).getByText("openai (month)").parentElement?.textContent).toContain("$12.00 / $40.00");
    // A provider with spend but no limit is shown as unlimited, not as a percentage.
    expect(within(spend).getByText("gemini (month)").parentElement?.textContent).toContain("$3.00 / Unlimited");
    expect(within(spend).getAllByText(/^Resets in/).length).toBeGreaterThan(0);
  });

  it("saves parsed limits and reloads", async () => {
    render(<CostsPage />);
    await screen.findByText("Save limits");
    fireEvent.change(screen.getByRole("textbox", { name: "Daily (USD)" }), { target: { value: "" } });
    fireEvent.change(screen.getByRole("textbox", { name: /Monthly per provider/ }), { target: { value: "openai=40\nanthropic=25" } });
    fireEvent.change(screen.getByRole("textbox", { name: /Exploration/ }), { target: { value: "20" } });
    fireEvent.click(screen.getByRole("button", { name: "Save limits" }));
    await screen.findByText("Budget saved. New limits apply to the next model call.");
    expect(models.updateBudget).toHaveBeenCalledWith({ run_usd: 2, run_tokens: 200000, daily_usd: null, monthly_usd: 100, provider_monthly_usd: { openai: 40, anthropic: 25 }, exploration_rate: 0.2 });
    expect(models.overview).toHaveBeenCalledTimes(2);
  });

  it.each([
    ["Per run (USD)", "-1", "run usd must be a positive number or blank for unlimited."],
    ["Exploration (% of runs, 0-50)", "60", "Exploration must be between 0 and 50 percent."],
  ])("rejects invalid %s before calling the API", async (label, value, message) => {
    render(<CostsPage />);
    await screen.findByText("Save limits");
    fireEvent.change(screen.getByRole("textbox", { name: label }), { target: { value } });
    fireEvent.click(screen.getByRole("button", { name: "Save limits" }));
    expect((await screen.findByRole("alert")).textContent).toBe(message);
    expect(models.updateBudget).not.toHaveBeenCalled();
  });

  it("rejects malformed provider limits and can discard the draft", async () => {
    render(<CostsPage />);
    await screen.findByText("Save limits");
    const providers = screen.getByRole("textbox", { name: /Monthly per provider/ }) as HTMLTextAreaElement;
    fireEvent.change(providers, { target: { value: "openai=lots" } });
    fireEvent.click(screen.getByRole("button", { name: "Save limits" }));
    expect((await screen.findByRole("alert")).textContent).toContain('Invalid provider limit "openai=lots"');
    fireEvent.click(screen.getByRole("button", { name: "Discard" }));
    expect(providers.value).toBe("openai=40");
    expect(screen.queryByRole("button", { name: "Discard" })).toBeNull();
  });

  it("keeps the draft when saving fails", async () => {
    models.updateBudget.mockRejectedValueOnce(new Error("Budget locked by policy"));
    render(<CostsPage />);
    await screen.findByText("Save limits");
    fireEvent.change(screen.getByRole("textbox", { name: "Monthly (USD)" }), { target: { value: "150" } });
    fireEvent.click(screen.getByRole("button", { name: "Save limits" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Budget locked by policy");
    expect((screen.getByRole("textbox", { name: "Monthly (USD)" }) as HTMLInputElement).value).toBe("150");
    await waitFor(() => expect(models.overview).toHaveBeenCalledTimes(1));
  });

  it("shows no limits when none are configured", async () => {
    models.overview.mockResolvedValue(overview({ budget: budget({ settings: { run_usd: null, run_tokens: null, daily_usd: null, monthly_usd: null, provider_monthly_usd: {}, exploration_rate: 0 }, provider_month_usd: {}, spent_today_usd: 0, spent_month_usd: 0 }) }));
    render(<CostsPage />);
    await screen.findByText("Save limits");
    expect(metric("Spent today")).toContain("no daily limit");
    expect(metric("Spent this month")).toContain("no monthly limit");
    expect(metric("Per-run limit")).toContain("Unlimited");
    expect(metric("Per-run limit")).toContain("no token limit");
  });
});
