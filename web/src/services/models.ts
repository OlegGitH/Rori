import type { BudgetSettings, BudgetStatus, ModelOverview, ModelProfile, ModelProfileUpdate } from "@/types/models";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane${path}`, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(typeof body.error === "string" ? body.error : `Model steward request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}

export const modelService = {
  overview: () => request<ModelOverview>("/models"),
  update: (input: ModelProfileUpdate) => request<ModelProfile>("/models", { method: "PUT", body: JSON.stringify(input) }),
  refresh: () => request<{ published: boolean; routes: number }>("/models/refresh", { method: "POST" }),
  updateBudget: (settings: BudgetSettings) => request<BudgetStatus>("/budgets", { method: "PUT", body: JSON.stringify(settings) }),
};
