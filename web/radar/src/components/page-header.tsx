import { Badge } from "@radar/components/ui/badge";

export function PageHeader({ eyebrow, title, description, actions, status }: { eyebrow?: string; title: string; description: string; actions?: React.ReactNode; status?: string }) {
  return <header className="mb-6 flex flex-col justify-between gap-4 border-b border-[#ddd5c9] pb-6 lg:flex-row lg:items-end">
    <div>{eyebrow && <div className="mb-1 text-[10px] font-bold uppercase tracking-[.16em] text-[#8b5f3e]">{eyebrow}</div>}<div className="flex flex-wrap items-center gap-3"><h1 className="text-2xl font-semibold tracking-tight text-[#2a2824]">{title}</h1>{status && <Badge severity="info">{status}</Badge>}</div><p className="mt-1 max-w-3xl text-sm text-[#6f6961]">{description}</p></div>
    {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
  </header>;
}
