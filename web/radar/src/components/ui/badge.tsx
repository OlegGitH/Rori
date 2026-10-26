import type { HTMLAttributes } from "react";
import { cn } from "@radar/lib/utils";
import type { Severity } from "@radar/types/ui";

const styles: Record<Severity, string> = {
  safe: "border-[#b6c4ae] bg-[#dde5d8] text-[#40503b]",
  info: "border-[#c5ced1] bg-[#e5eaeb] text-[#52646c]",
  analysis: "border-[#c5ced1] bg-[#e3e4dc] text-[#52646c]",
  warning: "border-[#d8bd96] bg-[#f1e3cf] text-[#76562f]",
  elevated: "border-[#cda786] bg-[#f1e3cf] text-[#754d31]",
  critical: "border-[#cfaaa1] bg-[#e6d1cc] text-[#803c31]",
  restricted: "border-[#d1c2b1] bg-[#e5ded2] text-[#695849]",
  inactive: "border-[#d5cec3] bg-[#eee8de] text-[#6f6961]",
};

export function Badge({ severity = "inactive", className, ...props }: HTMLAttributes<HTMLSpanElement> & { severity?: Severity }) {
  return <span className={cn("inline-flex items-center rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide", styles[severity], className)} {...props} />;
}
