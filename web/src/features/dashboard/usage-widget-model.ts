import { hasFreshHeartbeat } from "@/lib/heartbeat";
import type { BudgetStatus } from "@/types/models";
import type { SessionWorker } from "@/types/session-workers";
import type { AlienAgent } from "@/types/alien-agents";
import type { ProviderAdvisor } from "@/services/provider-advisor";

export function remainingBudget(spent: number, limit: number | null | undefined): number | null {
  return limit == null || !Number.isFinite(limit) || limit <= 0 ? null : Math.max(0, limit - spent);
}

export function budgetWindows(budget: BudgetStatus) {
  return [
    { label: "Daily", spent: budget.spent_today_usd, limit: budget.settings.daily_usd, resets: budget.day_resets_at },
    { label: "Monthly", spent: budget.spent_month_usd, limit: budget.settings.monthly_usd, resets: budget.month_resets_at },
  ].map(window => ({ ...window, remaining: remainingBudget(window.spent, window.limit) }));
}

/** Union includes configured credentials with no attempts and historical routes without credentials. */
export function providerRows(data: ProviderAdvisor) {
  const providers = new Set([...data.connections.map(row => row.provider), ...data.usage.providers.map(row => row.provider)]);
  return [...providers].sort().map(provider => {
    const connection = data.connections.find(row => row.provider === provider);
    const usage = data.usage.providers.find(row => row.provider === provider);
    const disabled = provider === "apinex" && !data.apinex.enabled;
    return { provider, connection, usage, state: disabled ? "Disabled" : !connection?.configured ? "No credential" : connection.last_test_status === "connected" ? "Last test passed" : connection.last_test_status === "failed" ? "Last test failed" : "Configured · untested" };
  });
}

export function workerUsage(worker: SessionWorker, now: number) {
  const stale = !hasFreshHeartbeat(worker.last_seen, now);
  const expired = worker.deadline_at != null && Date.parse(worker.deadline_at) <= now;
  const tasksLeft = Math.max(0, worker.max_tasks - worker.tasks_started);
  const tokens = (worker.observed_token_chunks ?? 0) > 0 ? worker.observed_tokens_total ?? null : null;
  let state = worker.observed_state.replaceAll("_", " ");
  if (worker.quota_blocked) state = "Quota wait";
  if (tasksLeft === 0) state = "Task limit reached";
  if (expired) state = "Window ended";
  if (worker.desired_state !== "running") state = worker.desired_state;
  if (stale) state = `Heartbeat stale · ${state}`;
  return { stale, expired, tasksLeft, tokens, state };
}

/** Worker counters cover the whole worker, even when its identity can join multiple projects. */
export function scopedWorkers(workers: SessionWorker[], agents: AlienAgent[] | null, projectID?: string) {
  if (!projectID) return workers;
  return workers.filter(worker => agents?.find(agent => agent.id === worker.agent_id)?.project_ids.includes(projectID) ?? worker.project_id === projectID);
}

export function usagePreferenceKey(userID: string, organizationID: string) {
  return `rori:usage-widget:v1:${encodeURIComponent(organizationID)}:${encodeURIComponent(userID)}`;
}
