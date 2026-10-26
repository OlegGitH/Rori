import { Badge } from "@/components/ui/badge";
import type { Severity } from "@/types/control-plane";

/** Page title block. `status` is a page-specific fact (for example "3 pending");
 *  module truth (live, derived, demonstration) is shown by ModuleStatusBanner. */
export function PageHeader({ eyebrow, title, description, actions, status, statusSeverity = "info" }: { eyebrow?: string; title: string; description: string; actions?: React.ReactNode; status?: string; statusSeverity?: Severity }) {
  return <header className="mb-5 flex flex-col justify-between gap-4 border-b border-line pb-5 lg:flex-row lg:items-end">
    <div className="min-w-0">{eyebrow && <div className="mb-1 text-[10px] font-bold uppercase tracking-[.16em] text-accent-text">{eyebrow}</div>}<div className="flex flex-wrap items-center gap-3"><h1 className="text-2xl font-semibold tracking-tight text-ink">{title}</h1>{status && <Badge severity={statusSeverity}>{status}</Badge>}</div><p className="mt-1 max-w-3xl text-sm text-ink-2">{description}</p></div>
    {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
  </header>;
}
