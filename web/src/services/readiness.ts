import type { Readiness } from "@/types/readiness";

export async function fetchReadiness(signal?: AbortSignal): Promise<Readiness> {
  const response = await fetch("/api/control-plane/readiness", { cache: "no-store", signal });
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(body.error ?? `Readiness check failed (${response.status})`);
  }
  return response.json() as Promise<Readiness>;
}

/** Items that need the operator, most severe first. */
export function readinessIssues(readiness: Readiness | null) {
  if (!readiness) return [];
  const rank = { blocked: 0, attention: 1, info: 2, ok: 3 } as const;
  return readiness.checks.filter((check) => check.status === "blocked" || check.status === "attention").sort((a, b) => rank[a.status] - rank[b.status]);
}
