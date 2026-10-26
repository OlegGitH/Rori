import { cn } from "@/lib/utils";

/** Dashed ring means an external collaborator, never a proven live process. */
export function AlienAgentDot({ active = false, interrupted = false, className, label = "Alien Agent · external collaborator" }: { active?: boolean; interrupted?: boolean; className?: string; label?: string }) {
  return <span role="img" aria-label={label} title={label} data-alien-marker="dashed-dot" className={cn("inline-flex size-3 shrink-0 items-center justify-center rounded-full border-2 border-dashed", interrupted ? "border-warn" : "border-accent", className)}>
    {active && <span className="h-1/3 w-1/3 rounded-full bg-ok-fill" />}
  </span>;
}
