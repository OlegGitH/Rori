import { cn } from "@radar/lib/utils";

export function Progress({ value, className, tone = "blue" }: { value: number; className?: string; tone?: "blue" | "green" | "amber" | "red" }) {
  const colors = { blue: "bg-[#74848c]", green: "bg-[#74856d]", amber: "bg-[#b58a55]", red: "bg-[#b85f4b]" };
  return <div className={cn("h-1.5 overflow-hidden rounded-full bg-[#ddd5c9]", className)}><div className={cn("h-full rounded-full", colors[tone])} style={{ width: `${Math.max(0, Math.min(100, value))}%` }} /></div>;
}
