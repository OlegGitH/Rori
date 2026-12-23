import type { HTMLAttributes } from "react";
import { cn } from "@/lib/utils";
import type { Severity } from "@/types/control-plane";

const styles: Record<Severity, string> = {
  safe: "border-ok-line bg-ok-soft text-ok",
  info: "border-info-line bg-info-soft text-info",
  warning: "border-warn-line bg-warn-soft text-warn",
  elevated: "border-warn-line bg-bad-soft text-warn",
  critical: "border-bad-line bg-bad-soft text-bad",
  restricted: "border-violet-line bg-violet-soft text-violet",
  inactive: "border-line bg-surface-3 text-muted",
};

export function Badge({ severity = "inactive", className, ...props }: HTMLAttributes<HTMLSpanElement> & { severity?: Severity }) {
  return <span className={cn("inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide", styles[severity], className)} {...props} />;
}
export function severityForRisk(risk: number): Severity { return risk >= 80 ? "critical" : risk >= 60 ? "elevated" : risk >= 35 ? "warning" : "safe"; }
