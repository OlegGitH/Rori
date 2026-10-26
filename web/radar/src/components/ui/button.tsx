import type { ButtonHTMLAttributes } from "react";
import { cn } from "@radar/lib/utils";

type Variant = "default" | "outline" | "ghost";

export function Button({ className, variant = "default", ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  const variants: Record<Variant, string> = {
    default: "border-[#59695b] bg-[#59695b] text-[#fcfaf5] hover:border-[#485748] hover:bg-[#485748]",
    outline: "border-[#cfc6b9] bg-[#fcfaf5] text-[#3f3b36] hover:border-[#aaa194] hover:bg-[#eee8de]",
    ghost: "border-transparent bg-transparent text-[#5f5a53] hover:bg-[#eee8de] hover:text-[#2a2824]",
  };
  return <button className={cn("inline-flex h-9 items-center justify-center gap-2 rounded-md border px-3 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#7c8974] focus-visible:ring-offset-2 focus-visible:ring-offset-[#f5f1e8] disabled:cursor-not-allowed disabled:opacity-50", variants[variant], className)} {...props} />;
}
