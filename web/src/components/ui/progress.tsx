import { cn } from "@/lib/utils";

const fills = { blue: "bg-info", green: "bg-ok-fill", amber: "bg-warn-fill", red: "bg-bad-fill" } as const;

export function Progress({ value, className, tone = "blue", label }: { value: number; className?: string; tone?: keyof typeof fills; label?: string }) {
  const clamped = Math.max(0, Math.min(100, value));
  return <div role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(clamped)} className={cn("h-1.5 overflow-hidden rounded-full bg-surface-3", className)}>
    <div className={cn("h-full rounded-full", fills[tone])} style={{ width: `${clamped}%` }} />
  </div>;
}
