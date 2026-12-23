import type { LucideIcon } from "lucide-react";
import { Card } from "./card";
import type { Severity } from "@/types/control-plane";
import { cn } from "@/lib/utils";

const tones: Record<Severity, string> = {
  safe: "bg-ok-soft text-ok", info: "bg-info-soft text-info", warning: "bg-warn-soft text-warn", elevated: "bg-bad-soft text-warn",
  critical: "bg-bad-soft text-bad", restricted: "bg-violet-soft text-violet", inactive: "bg-surface-3 text-muted",
};

/** A stat tile: the number is the chart. The caption explains the number; it
 *  never implies a trend. */
export function MetricCard({ label, value, caption, icon: Icon, severity = "info", children }: { label: string; value: string | number; caption?: string; icon: LucideIcon; severity?: Severity; children?: React.ReactNode }) {
  return <Card className="min-w-0 p-4">
    <div className="flex items-center justify-between gap-2"><span className="truncate text-[11px] font-semibold uppercase tracking-wide text-muted">{label}</span><span aria-hidden className={cn("rounded-md p-1.5", tones[severity])}><Icon size={15} /></span></div>
    <strong className="mt-2 block text-2xl font-semibold tracking-tight text-ink">{value}</strong>
    {caption && <span className="mt-1 block text-xs text-muted">{caption}</span>}
    {children}
  </Card>;
}
