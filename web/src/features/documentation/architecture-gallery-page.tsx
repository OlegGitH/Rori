"use client";

import { useEffect, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { Download, Maximize2, X } from "lucide-react";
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
  { id: "system", title: "System architecture", description: "Clients, the private control plane, connected computers and model providers.", file: "architecture.svg", dimensions: "SVG", width: 1280, height: 744 },
  { id: "run", title: "How a run works", description: "From an objective to a reviewed result, with a checkpoint at every step.", file: "how-it-works.svg", dimensions: "SVG", width: 1280, height: 590 },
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
    <PageHeader title="Rori Architecture Gallery" description="Inspect the operational control plane in real time, then use the high-resolution diagrams when you review or explain how Rori works." status={`Interactive map · ${images.length} diagrams`} />

    <LiveArchitectureMap />

    <p className="mb-5 text-sm text-ink-2">The <Link href="/docs/architecture" className="font-semibold text-accent-text hover:underline">architecture guide</Link> explains the components, trust boundaries and limits behind these diagrams.</p>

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
