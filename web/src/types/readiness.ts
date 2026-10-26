export type ReadinessStatus = "ready" | "attention" | "blocked";
export type CheckStatus = "ok" | "attention" | "blocked" | "info";

export interface ReadinessCheck { key: string; label: string; status: CheckStatus; detail: string; action?: string; action_label?: string }
export interface Readiness { status: ReadinessStatus; checks: ReadinessCheck[]; generated_at: string }
