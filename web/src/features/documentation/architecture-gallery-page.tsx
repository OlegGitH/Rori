"use client";

import { useEffect, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { Download, ExternalLink, FileImage, Maximize2, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { LiveArchitectureMap } from "@/features/documentation/live-architecture-map";

interface ArchitectureImage {
  id: string;
  title: string;
  description: string;
  file: string;
  dimensions: string;
	width: number;
	height: number;
}

const images: ArchitectureImage[] = [
  { id: "full-system", title: "Full Rori system architecture", description: "The complete control plane: identity, tenancy, authority, durable execution, model routing, computer agents, evidence, audit, recovery, and deployment boundaries.", file: "jarvis-full-architecture.svg", dimensions: "3200 × 2200 · SVG", width: 3200, height: 2200 },
  { id: "scalable-deployment", title: "Scalable deployment path", description: "A staged route from one low-cost VPS to separated services and a high-availability private SaaS, with measurable extension triggers and portability rules.", file: "11-scalable-deployment-path.svg", dimensions: "3000 × 1500 · SVG", width: 3000, height: 1500 },
  { id: "mind-map", title: "Product mind map", description: "The product domains surrounding Rori: work, agents, authority, trust, security, execution, operations, and coordination.", file: "01-product-mind-map.png", dimensions: "1692 × 1139", width: 1692, height: 1139 },
  { id: "system", title: "Operational system architecture", description: "Experience, protocol, control, orchestration, execution, and persistent data planes.", file: "02-system-architecture.png", dimensions: "1692 × 1208", width: 1692, height: 1208 },
  { id: "execution", title: "Durable execution path", description: "Durable submission, outbox dispatch, Temporal workflows, checkpointed model calls, review, and finalization.", file: "03-durable-execution.png", dimensions: "1692 × 708", width: 1692, height: 708 },
  { id: "authority", title: "Authority decision path", description: "Identity, capability, policy, risk, human approval, bounded execution, and durable receipts.", file: "04-authority-decision-path.png", dimensions: "1692 × 569", width: 1692, height: 569 },
  { id: "persistence", title: "Persistence and secrets", description: "The boundary between PostgreSQL application truth, Temporal execution history, and external key material.", file: "05-persistence-and-secrets.png", dimensions: "1692 × 527", width: 1692, height: 527 },
  { id: "trust", title: "Trust boundaries", description: "The credential, protocol, and responsibility boundary at every entry point into the control plane.", file: "06-trust-boundaries.png", dimensions: "1692 × 593", width: 1692, height: 593 },
  { id: "deployment", title: "Deployment architecture", description: "The current private single-host deployment and the target managed cloud topology.", file: "07-deployment-architecture.png", dimensions: "1692 × 627", width: 1692, height: 627 },
  { id: "status", title: "Architecture readiness", description: "Operational foundations, demonstration interfaces, and capabilities still required for enterprise deployment.", file: "08-readiness-status.png", dimensions: "1692 × 420", width: 1692, height: 420 },
  { id: "roadmap", title: "Evolution roadmap", description: "The path from durable foundations through memory, tools, governance, epistemic security, and autonomous operations.", file: "09-evolution-roadmap.png", dimensions: "1692 × 242", width: 1692, height: 242 },
  { id: "work-intake", title: "Work-intake system", description: "The complete project, task, subtask, supporting-input, mission, and execution intake experience.", file: "10-work-intake-map.png", dimensions: "2700 × 5610", width: 2700, height: 5610 },
];

const asset = (file: string) => `/architecture/${file}`;

export function ArchitectureGalleryPage() {
  const [selected, setSelected] = useState<ArchitectureImage | null>(null);

  useEffect(() => {
    if (!selected) return;
    const onKeyDown = (event: KeyboardEvent) => { if (event.key === "Escape") setSelected(null); };
    window.addEventListener("keydown", onKeyDown);
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => { window.removeEventListener("keydown", onKeyDown); document.body.style.overflow = previous; };
  }, [selected]);

  return <>
    <PageHeader eyebrow="Architecture · Live system atlas" title="Rori Architecture Gallery" description="Inspect the operational control plane in real time, then use the high-resolution diagrams for implementation, security, and deployment reviews." status="Interactive map · 12 diagrams" />

    <LiveArchitectureMap />

    <section className="mb-5 grid gap-4 xl:grid-cols-2">
      <a href={asset("jarvis-full-architecture.svg")} target="_blank" rel="noreferrer" className="group rounded-xl border border-line bg-surface-2 p-6 text-ink shadow-sm transition hover:border-accent hover:shadow-md">
        <div className="flex items-start justify-between gap-4"><span className="grid size-10 place-items-center rounded-lg bg-accent-fill"><FileImage size={19} /></span><ExternalLink size={16} className="text-faint transition group-hover:text-accent-text" /></div>
        <h2 className="mt-5 text-xl font-semibold">Full system architecture</h2>
        <p className="mt-2 max-w-2xl text-sm leading-6 text-faint">Follow identity, authority, durable work, providers, connected computers, and recovery in one view.</p>
        <span className="mt-5 block text-xs font-semibold text-accent-text">3200 × 2200 SVG · Open full image</span>
      </a>
      <div className="rounded-xl border border-line bg-surface p-6 shadow-sm">
        <div className="flex items-start justify-between gap-4"><span className="grid size-10 place-items-center rounded-lg bg-surface-3 text-ink-2"><FileImage size={19} /></span><Link href="/docs/architecture-design" className="inline-flex items-center gap-1 text-xs font-semibold text-accent-text hover:text-info">Read design guide<ExternalLink size={12} /></Link></div>
        <h2 className="mt-5 text-xl font-semibold text-ink">How to use this atlas</h2>
        <p className="mt-2 text-sm leading-6 text-ink-2">Use the individual images during reviews and implementation planning. The design guide explains status labels, boundaries, tradeoffs, and the roadmap behind each visual.</p>
        <a href={asset("jarvis-full-architecture.png")} download className="mt-5 inline-flex h-9 items-center gap-2 rounded-md border border-line px-3 text-xs font-semibold text-ink-2 hover:bg-surface-2"><Download size={14} />Download complete architecture PNG</a>
      </div>
    </section>

    <nav aria-label="Architecture diagrams" className="mb-5 flex flex-wrap gap-2 rounded-lg border border-line bg-surface p-3 shadow-sm">
      {images.map((image) => <a key={image.id} href={`#${image.id}`} className="rounded-md bg-surface-3 px-2.5 py-1.5 text-[11px] font-semibold text-ink-2 hover:bg-accent-soft hover:text-accent">{image.title}</a>)}
    </nav>

    <div className="space-y-5">
      {images.map((image, index) => <section key={image.id} id={image.id} className="scroll-mt-24 overflow-hidden rounded-xl border border-line bg-surface shadow-sm">
        <header className="flex flex-col gap-3 border-b border-line bg-surface-2 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div><div className="text-[10px] font-bold uppercase tracking-[.14em] text-accent-text">Diagram {String(index + 1).padStart(2, "0")}</div><h2 className="mt-1 text-base font-semibold text-ink">{image.title}</h2><p className="mt-1 text-xs leading-5 text-muted">{image.description}</p></div>
          <div className="flex shrink-0 items-center gap-2"><span className="text-[10px] text-faint">{image.dimensions}</span><a href={asset(image.file)} download aria-label={`Download ${image.title}`} className="grid size-8 place-items-center rounded-md border border-line bg-surface text-ink-2 hover:bg-hover"><Download size={14} /></a><button type="button" onClick={() => setSelected(image)} aria-label={`Open ${image.title} full screen`} className="inline-flex h-8 items-center gap-2 rounded-md bg-accent-fill px-3 text-xs font-semibold text-white hover:bg-accent-fill-hover"><Maximize2 size={13} />View full screen</button></div>
        </header>
        <button type="button" onClick={() => setSelected(image)} className="block w-full cursor-zoom-in bg-surface-3 p-3 text-left sm:p-5" aria-label={`Enlarge ${image.title}`}><Image src={asset(image.file)} alt={image.title} width={image.width} height={image.height} priority={index < 2} unoptimized className="mx-auto block h-auto w-full rounded-md border border-line bg-surface" /></button>
      </section>)}
    </div>

    {selected && <div role="dialog" aria-modal="true" aria-label={selected.title} className="fixed inset-0 z-[100] bg-canvas/90 p-3 backdrop-blur-sm sm:p-6">
      <div className="flex h-full flex-col overflow-hidden rounded-xl border border-line bg-canvas shadow-2xl">
        <header className="flex h-14 shrink-0 items-center gap-3 border-b border-line px-4 text-ink"><div className="min-w-0"><b className="block truncate text-sm">{selected.title}</b><span className="text-[10px] text-faint">{selected.dimensions} · original asset</span></div><div className="ml-auto flex items-center gap-2"><a href={asset(selected.file)} download className="inline-flex h-8 items-center gap-2 rounded-md border border-line px-3 text-xs font-semibold hover:bg-ink/10"><Download size={13} />Download</a><button type="button" onClick={() => setSelected(null)} aria-label="Close image viewer" className="grid size-8 place-items-center rounded-md border border-line hover:bg-ink/10"><X size={16} /></button></div></header>
        <div className="flex-1 overflow-auto p-3 sm:p-6"><Image src={asset(selected.file)} alt={selected.title} width={selected.width} height={selected.height} unoptimized className="mx-auto block h-auto max-w-none rounded-md bg-surface shadow-2xl" style={{ width: `min(100%, ${selected.width}px)` }} /></div>
      </div>
    </div>}
  </>;
}
