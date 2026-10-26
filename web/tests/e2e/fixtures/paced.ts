import { test as base } from "@playwright/test";

export { expect } from "@playwright/test";
export type { Page } from "@playwright/test";

// The suite signs in as one identity, and the API limits reads per user with a
// token bucket (120 per minute, refilling evenly). Live pages poll several
// endpoints, so back-to-back tests can drain it and fail with HTTP 429. Before
// each test, wait until the identity's budget can absorb another page. The
// limit itself is unchanged; the API reports the tightest policy in its
// RateLimit headers. Without a token or a reachable API this is a no-op.
const api = process.env.JARVIS_E2E_API_URL ?? process.env.JARVIS_API_URL ?? "http://127.0.0.1:8080";
const token = process.env.JARVIS_E2E_TOKEN;
const reserve = Number(process.env.JARVIS_E2E_READ_RESERVE ?? 60);

async function readBudget() {
  const response = await fetch(`${api}/v1/auth/me`, { headers: { Authorization: `Bearer ${token}` }, signal: AbortSignal.timeout(5_000) });
  const limit = Number(response.headers.get("RateLimit-Limit"));
  const remaining = Number(response.headers.get("RateLimit-Remaining"));
  return limit > 0 && Number.isFinite(remaining) ? { limit, remaining } : null;
}

export async function waitForReadBudget(maxWaitMs = 90_000) {
  if (!token) return;
  const deadline = Date.now() + maxWaitMs;
  while (Date.now() < deadline) {
    const budget = await readBudget().catch(() => null);
    if (!budget) return;
    const needed = Math.min(reserve, budget.limit);
    if (budget.remaining >= needed) return;
    // The next budget probe also spends a read. Without this extra token,
    // remaining=59, needed=60 can loop forever at the refill boundary.
    const waitMs = Math.ceil(((needed - budget.remaining + 1) * 60_000) / budget.limit);
    console.log(`[e2e pacing] ${budget.remaining}/${budget.limit} reads left; waiting ${Math.ceil(waitMs / 1000)} s`);
    await new Promise((resolve) => setTimeout(resolve, Math.min(waitMs, Math.max(0, deadline - Date.now()))));
  }
}

export const test = base.extend<{ readBudget: void }>({
  readBudget: [async ({}, use) => { await waitForReadBudget(); await use(); }, { auto: true, timeout: 120_000 }],
});
