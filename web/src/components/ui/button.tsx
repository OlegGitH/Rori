import type { ButtonHTMLAttributes } from "react";
import { cn } from "@/lib/utils";

type Variant = "default" | "secondary" | "outline" | "danger" | "ghost";

const variants: Record<Variant, string> = {
  default: "border-accent-fill bg-accent-fill text-white hover:border-accent-fill-hover hover:bg-accent-fill-hover",
  secondary: "border-line-strong bg-surface-3 text-ink hover:bg-hover",
  outline: "border-line-strong bg-transparent text-ink-2 hover:bg-hover hover:text-ink",
  danger: "border-bad-fill bg-bad-fill text-white hover:brightness-110",
  ghost: "border-transparent bg-transparent text-ink-2 hover:bg-hover hover:text-ink",
};

export function Button({ className, variant = "default", type = "button", ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return <button type={type} className={cn("inline-flex h-9 shrink-0 items-center whitespace-nowrap justify-center gap-2 rounded-md border px-3 text-xs font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text disabled:cursor-not-allowed disabled:opacity-50", variants[variant], className)} {...props} />;
}
