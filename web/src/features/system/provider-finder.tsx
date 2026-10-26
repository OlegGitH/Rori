"use client";

import { FormEvent, useMemo, useState } from "react";
import Link from "next/link";
import { BookOpen, Boxes, CheckCircle2, ChevronDown, ExternalLink, KeyRound, Search, Sparkles } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { modelProviderCatalog, type ModelProviderCatalogEntry } from "@/config/model-provider-catalog";
import type { CatalogModel } from "@/services/model-catalog";

const field = "h-10 rounded-md border border-line-strong bg-surface px-3 text-sm outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30";

function money(value: number | null) {
  if (value === null) return "—";
  return value === 0 ? "Free route" : `$${value < 0.01 ? value.toFixed(4) : value.toFixed(2)}`;
}

export function ProviderFinder() {
  const [directoryQuery, setDirectoryQuery] = useState("");
  const [onlyGateways, setOnlyGateways] = useState(false);
  const [catalogProvider, setCatalogProvider] = useState<"openrouter" | "huggingface">("huggingface");
  const [modelQuery, setModelQuery] = useState("");
  const [models, setModels] = useState<CatalogModel[]>([]);
  const [resultProvider, setResultProvider] = useState<"openrouter" | "huggingface">("huggingface");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [fetchedAt, setFetchedAt] = useState("");

  const entries = useMemo(() => {
    const needle = directoryQuery.trim().toLowerCase();
    return modelProviderCatalog.filter((entry) => (!onlyGateways || entry.access === "multi-model") && (!needle || `${entry.name} ${entry.summary} ${entry.examples.join(" ")}`.toLowerCase().includes(needle)));
  }, [directoryQuery, onlyGateways]);

  async function searchModels(event: FormEvent) {
    event.preventDefault();
    setLoading(true); setError("");
    try {
      const response = await fetch(`/api/model-catalog?provider=${catalogProvider}&query=${encodeURIComponent(modelQuery)}`);
      const body = await response.json() as { models?: CatalogModel[]; fetchedAt?: string; error?: string };
      if (!response.ok) throw new Error(body.error ?? "Model catalog is unavailable");
      setModels(body.models ?? []); setResultProvider(catalogProvider); setFetchedAt(body.fetchedAt ?? "");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Model catalog is unavailable"); }
    finally { setLoading(false); }
  }

  return <Card className="mb-4 overflow-hidden border-accent-line">
    <CardHeader className="bg-gradient-to-r from-surface-2 via-surface to-accent-soft text-ink">
      <div><CardTitle className="flex items-center gap-2 text-ink"><Sparkles size={17} className="text-warn" />Provider and model finder</CardTitle><p className="mt-1 max-w-3xl text-xs leading-5 text-faint">Find an official API token, compare multi-model gateways, and copy an exact model route into Rori. Keys are created on provider-owned pages and then stored in the encrypted vault below.</p></div>
      <Badge severity="info">Official sources</Badge>
    </CardHeader>
    <CardContent className="space-y-5 p-4">
      <div className="flex flex-col gap-2 md:flex-row">
        <label className="relative flex-1"><Search className="absolute left-3 top-3 text-faint" size={15} /><input aria-label="Search provider directory" className={`${field} w-full pl-9`} value={directoryQuery} onChange={(event) => setDirectoryQuery(event.target.value)} placeholder="Search providers, capabilities, or model names" /></label>
        <label className="flex h-10 items-center gap-2 rounded-md border border-line bg-surface-2 px-3 text-xs font-semibold text-ink-2"><input type="checkbox" checked={onlyGateways} onChange={(event) => setOnlyGateways(event.target.checked)} />One key, many models</label>
        <Link href="/docs/model-providers-and-token-efficiency" className="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-line bg-surface px-3 text-xs font-semibold text-ink-2 hover:border-accent hover:text-accent"><BookOpen size={14} />Full token guide</Link>
      </div>
      <div className="overflow-hidden rounded-lg border border-line bg-surface">
        <div className="flex items-center justify-between border-b bg-surface-2 px-4 py-2.5"><div><h3 className="text-xs font-bold text-ink">Provider directory</h3><p className="text-[10px] text-muted">Expand a provider only when you need its token instructions.</p></div><span className="text-[10px] font-semibold text-muted">{entries.length} shown</span></div>
        {entries.map((entry) => <ProviderRow key={entry.id} entry={entry} />)}
        {entries.length === 0 && <div className="px-4 py-10 text-center text-xs text-muted">No providers match this search.</div>}
      </div>
      <form onSubmit={searchModels} className="rounded-lg border border-line bg-surface-2 p-4">
        <div className="flex flex-col gap-2 lg:flex-row lg:items-end"><label className="text-xs font-semibold text-ink-2">Live catalog<select className={`${field} mt-1 block w-full lg:w-56`} value={catalogProvider} onChange={(event) => setCatalogProvider(event.target.value as "openrouter" | "huggingface")}><option value="huggingface">Hugging Face</option><option value="openrouter">OpenRouter</option></select></label><label className="flex-1 text-xs font-semibold text-ink-2">Model or provider<input className={`${field} mt-1 block w-full`} value={modelQuery} onChange={(event) => setModelQuery(event.target.value)} placeholder="Try: reasoning, qwen, deepseek, anthropic…" /></label><Button type="submit" disabled={loading}><Search size={13} />{loading ? "Searching…" : "Search live models"}</Button></div>
        <p className="mt-2 text-[10px] text-muted">Results come from the provider&apos;s public model endpoint and are cached for ten minutes. Prices are shown per million tokens when published.</p>
        {error && <p role="alert" className="mt-3 text-xs text-bad">{error}</p>}
        {models.length > 0 && <div className="mt-4 overflow-x-auto rounded-md border bg-surface"><table className="w-full min-w-[760px] text-left text-xs"><thead><tr className="border-b bg-surface-2 text-[10px] uppercase tracking-wide text-muted"><th className="px-3 py-2">Model route</th><th className="px-3 py-2">Context</th><th className="px-3 py-2">Input / 1M</th><th className="px-3 py-2">Output / 1M</th><th className="px-3 py-2">Capabilities</th><th className="px-3 py-2">Upstreams</th></tr></thead><tbody>{models.map((model) => <tr key={model.id} className="border-b last:border-0"><td className="px-3 py-2"><b className="block text-ink">{model.name}</b><code className="text-[10px] text-accent-text">{resultProvider}::{model.id}</code></td><td className="px-3 py-2 text-ink-2">{model.contextLength?.toLocaleString("en-US") ?? "—"}</td><td className="px-3 py-2 text-ink-2">{money(model.inputPricePerMillion)}</td><td className="px-3 py-2 text-ink-2">{money(model.outputPricePerMillion)}</td><td className="px-3 py-2"><span className="text-ink-2">{[model.free && "free", model.tools && "tools", model.structuredOutput && "structured"].filter(Boolean).join(" · ") || "chat"}</span></td><td className="max-w-52 px-3 py-2 text-[10px] text-muted">{model.providers.slice(0, 4).join(", ")}{model.providers.length > 4 ? ` +${model.providers.length - 4}` : ""}</td></tr>)}</tbody></table></div>}
        {fetchedAt && <p className="mt-2 text-right text-[10px] text-faint">Catalog checked {new Date(fetchedAt).toLocaleString("en-US")}</p>}
      </form>
    </CardContent>
  </Card>;
}

function ProviderRow({ entry }: { entry: ModelProviderCatalogEntry }) {
  const Icon = entry.access === "multi-model" ? Boxes : KeyRound;
  return <details className="group border-b border-line last:border-0 open:bg-surface-2">
    <summary className="grid cursor-pointer list-none items-center gap-3 px-4 py-3 transition hover:bg-surface-2 sm:grid-cols-[minmax(210px,270px)_minmax(0,1fr)_auto]">
      <div className="flex min-w-0 items-center gap-3"><span className="grid size-8 shrink-0 place-items-center rounded-md bg-accent-soft text-accent-text"><Icon size={15} /></span><div className="min-w-0"><h4 className="truncate text-xs font-bold text-ink">{entry.name}</h4><span className="text-[9px] font-semibold uppercase tracking-wide text-faint">{entry.access === "multi-model" ? "Multi-model gateway" : "Direct provider"}</span></div></div>
      <p className="hidden truncate text-[11px] text-muted sm:block">{entry.summary}</p>
      <div className="flex items-center justify-end gap-2"><Badge severity={entry.runtime === "enabled" ? "safe" : "inactive"}>{entry.id === "apinex" ? "Opt-in · see switch" : entry.runtime === "enabled" ? "Enabled" : "Catalog only"}</Badge><ChevronDown size={14} className="text-faint transition group-open:rotate-180" /></div>
    </summary>
    <div className="grid gap-4 border-t border-line px-4 py-4 md:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)]">
      <div><p className="text-xs leading-5 text-ink-2 sm:hidden">{entry.summary}</p><p className="flex items-start gap-1.5 text-[10px] leading-4 text-ok"><CheckCircle2 size={12} className="mt-0.5 shrink-0" />{entry.freeUsage}</p><p className="mt-3 text-[10px] text-muted"><b className="text-ink-2">Credential:</b> {entry.tokenType}</p><code className="mt-2 block overflow-x-auto rounded bg-canvas px-2.5 py-2 text-[10px] text-faint">{entry.id}::{entry.examples[0]}</code><p className="mt-3 rounded-md border border-accent-line bg-accent-soft p-2.5 text-[10px] leading-4 text-info"><b className="block">Connect to Rori</b>{entry.jarvisSetup}</p></div>
      <div><h5 className="text-[10px] font-bold uppercase tracking-wide text-muted">Get the token</h5><ol className="mt-2 space-y-2">{entry.tokenSteps.map((step, index) => <li key={step} className="flex gap-2 text-[10px] leading-4 text-ink-2"><span className="grid size-4 shrink-0 place-items-center rounded-full bg-accent-soft text-[9px] font-bold text-accent-text">{index + 1}</span><span>{step}</span></li>)}</ol><div className="mt-3 flex flex-wrap gap-2"><a className="inline-flex items-center gap-1 rounded-md bg-accent-fill px-2.5 py-1.5 text-[10px] font-bold text-white hover:bg-accent-fill-hover" href={entry.keyUrl} target="_blank" rel="noreferrer">Create token <ExternalLink size={10} /></a><a className="rounded-md border border-line bg-surface px-2.5 py-1.5 text-[10px] font-semibold text-ink-2 hover:border-accent hover:text-accent" href={entry.modelsUrl} target="_blank" rel="noreferrer">Browse models</a><a className="rounded-md border border-line bg-surface px-2.5 py-1.5 text-[10px] font-semibold text-ink-2 hover:border-accent hover:text-accent" href={entry.docsUrl} target="_blank" rel="noreferrer">Official docs</a></div></div>
    </div>
  </details>;
}
