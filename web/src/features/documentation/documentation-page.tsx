"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import ReactMarkdown from "react-markdown";
import rehypeSlug from "rehype-slug";
import remarkGfm from "remark-gfm";
import { ArrowLeft, ArrowRight, BookOpen, Check, ChevronRight, Clock3, Copy, ExternalLink, FileImage, FileText, Search, ShieldCheck } from "lucide-react";
import generatedDocuments from "@/content/documentation.generated.json";
import { documentationCategories, documentationEntries, documentationEntry } from "@/content/documentation-catalog";
import { cn } from "@/lib/utils";

interface GeneratedDocument {
  source: string;
  content: string;
  headings: { depth: number; title: string; id: string }[];
  words: number;
}

const documents = generatedDocuments as Record<string, GeneratedDocument>;

function readingMinutes(words: number) {
  return Math.max(1, Math.ceil(words / 220));
}

function documentationHref(href?: string) {
  if (!href) return "#";
  if (/^https?:\/\//.test(href) || href.startsWith("#")) return href;
  const [file, hash] = href.split("#");
  const slug = file === "README.md" ? "overview" : file.replace(/\.(md|txt)$/i, "");
  return `/docs/${slug}${hash ? `#${hash}` : ""}`;
}

function CopyPageLink() {
  const [copied, setCopied] = useState(false);
  return <button type="button" onClick={async () => {
    await navigator.clipboard.writeText(window.location.href);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1800);
  }} className="inline-flex h-9 items-center gap-2 rounded-md border border-line bg-surface px-3 text-xs font-semibold text-ink-2 hover:border-line-strong hover:bg-surface-2">
    {copied ? <Check size={14} className="text-ok" /> : <Copy size={14} />}{copied ? "Copied" : "Copy link"}
  </button>;
}

function DocumentNavigation({ active }: { active: string }) {
  return <nav aria-label="Documentation sections" className="space-y-5">
    {documentationCategories.map((category) => <section key={category}>
      <h2 className="mb-1.5 px-2 text-[10px] font-bold uppercase tracking-[.16em] text-faint">{category}</h2>
      <div className="space-y-0.5">{documentationEntries.filter((entry) => entry.category === category).map((entry) => {
        const Icon = entry.icon;
        return <Link key={entry.slug} href={`/docs/${entry.slug}`} className={cn("flex items-center gap-2.5 rounded-md px-2 py-2 text-xs font-medium transition-colors", active === entry.slug ? "bg-accent-soft text-accent-text" : "text-ink-2 hover:bg-hover hover:text-ink")}>
          <Icon size={14} className={active === entry.slug ? "text-accent-text" : "text-faint"} />{entry.shortTitle}
        </Link>;
      })}</div>
    </section>)}
  </nav>;
}

function DocumentationHome() {
  const [query, setQuery] = useState("");
  const filtered = useMemo(() => {
    const value = query.trim().toLowerCase();
    if (!value) return documentationEntries;
    const terms = value.split(/\s+/).filter(Boolean);
    return documentationEntries.filter((entry) => {
      const document = documents[entry.slug];
      const searchable = [entry.title, entry.summary, entry.audience, ...entry.tags, document?.content ?? ""].join(" ").toLowerCase();
      return terms.every((term) => searchable.includes(term));
    });
  }, [query]);

  const paths = [
    { title: "I am setting up Rori", description: "Install the stack, configure secrets, and verify service health.", href: "/docs/operations", label: "Open setup guide", icon: ShieldCheck },
    { title: "I am connecting a computer", description: "Provision a signed macOS, Linux, or Windows computer agent.", href: "/docs/computer-agents", label: "Open provisioning guide", icon: FileText },
    { title: "I am connecting an Alien Agent", description: "Connect an external assistant, save project context and transfer work to a successor.", href: "/docs/alien-agents", label: "Open Alien Agent guide", icon: FileText },
    { title: "I need to understand a decision", description: "Trace authority, evidence, approvals, and durable execution records.", href: "/docs/security-and-authority", label: "Review the security model", icon: BookOpen },
  ];

  return <div className="mx-auto max-w-[1380px]">
    <section className="overflow-hidden rounded-xl border border-line bg-surface-2 text-ink shadow-sm">
      <div className="grid gap-8 px-6 py-8 md:grid-cols-[1fr_340px] md:px-9 md:py-10">
        <div>
          <div className="mb-3 flex items-center gap-2 text-[10px] font-bold uppercase tracking-[.18em] text-accent-text"><BookOpen size={15} />Rori knowledge base</div>
          <h1 className="max-w-3xl text-3xl font-semibold tracking-tight sm:text-4xl">Operate autonomous agents with clear authority and evidence.</h1>
          <p className="mt-3 max-w-2xl text-sm leading-6 text-faint">Use these guides to install Rori, connect computers, understand durable agent work, investigate decisions, and distinguish live controls from demonstration modules.</p>
          <div className="relative mt-6 max-w-2xl"><Search className="absolute left-3.5 top-3.5 text-faint" size={17} /><input aria-label="Search documentation" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search setup, approvals, Temporal, API routes…" className="h-11 w-full rounded-lg border border-line bg-surface px-10 text-sm text-ink outline-none ring-accent placeholder:text-faint focus:ring-2" /></div>
        </div>
        <div className="grid grid-cols-2 gap-3 self-end">
          <div className="rounded-lg border border-line bg-ink/[.06] p-4"><b className="block text-2xl">{documentationEntries.length}</b><span className="text-xs text-faint">complete guides</span></div>
          <div className="rounded-lg border border-line bg-ink/[.06] p-4"><b className="block text-2xl">{Object.values(documents).reduce((sum, document) => sum + document.words, 0).toLocaleString("en-US")}</b><span className="text-xs text-faint">documented words</span></div>
          <div className="col-span-2 rounded-lg border border-ok-line bg-ok-soft p-4 text-xs leading-5 text-ok"><b className="block text-ok">Synchronized with the repository</b>Each published guide is generated from the maintained documentation source.</div>
        </div>
      </div>
    </section>

    {!query && <>
      <section className="mt-7"><div className="mb-3"><h2 className="text-lg font-semibold text-ink">Choose your path</h2><p className="text-xs text-muted">Start with the outcome you need.</p></div><div className="grid gap-3 md:grid-cols-2 2xl:grid-cols-4">{paths.map(({ title, description, href, label, icon: Icon }) => <Link key={href} href={href} className="group rounded-lg border border-line bg-surface p-5 shadow-sm transition hover:-translate-y-0.5 hover:border-accent hover:shadow-md"><span className="grid size-9 place-items-center rounded-md bg-accent-soft text-accent-text"><Icon size={17} /></span><h3 className="mt-4 font-semibold text-ink">{title}</h3><p className="mt-1 min-h-10 text-xs leading-5 text-muted">{description}</p><span className="mt-4 flex items-center gap-1 text-xs font-semibold text-accent-text">{label}<ArrowRight size={13} className="transition group-hover:translate-x-0.5" /></span></Link>)}</div></section>
      <section className="mt-7 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {[{ label: "Operational", color: "bg-ok-fill", text: "Backed by a working backend path." }, { label: "Derived", color: "bg-accent-fill", text: "Calculated from live backend records." }, { label: "Demonstration", color: "bg-warn-fill", text: "Static data that explains the intended UI." }, { label: "Planned", color: "bg-faint", text: "Architecture and scope without runtime behavior." }].map((item) => <div key={item.label} className="rounded-lg border border-line bg-surface p-4"><div className="flex items-center gap-2 text-xs font-semibold text-ink"><span className={`size-2 rounded-full ${item.color}`} />{item.label}</div><p className="mt-1.5 text-[11px] leading-4 text-muted">{item.text}</p></div>)}
      </section>
    </>}

    <section className="mt-8">
      <div className="mb-4 flex items-end justify-between"><div><h2 className="text-lg font-semibold text-ink">{query ? "Search results" : "Browse all documentation"}</h2><p className="text-xs text-muted">{filtered.length} {filtered.length === 1 ? "guide" : "guides"}</p></div>{query && <button onClick={() => setQuery("")} className="text-xs font-semibold text-accent-text hover:text-info">Clear search</button>}</div>
      {filtered.length === 0 ? <div className="rounded-xl border border-dashed border-line-strong bg-surface px-6 py-14 text-center"><Search className="mx-auto text-faint" size={28} /><h3 className="mt-3 font-semibold text-ink">No documentation matched “{query}”</h3><p className="mt-1 text-xs text-muted">Try a broader term such as agent, approval, setup, or security.</p></div> : <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">{filtered.map((entry) => {
        const Icon = entry.icon; const document = documents[entry.slug];
        return <Link key={entry.slug} href={`/docs/${entry.slug}`} className="group flex min-h-44 flex-col rounded-lg border border-line bg-surface p-5 shadow-sm transition hover:border-accent hover:shadow-md"><div className="flex items-start justify-between"><span className="grid size-9 place-items-center rounded-md bg-surface-3 text-ink-2 group-hover:bg-accent-soft group-hover:text-accent-text"><Icon size={17} /></span><span className="rounded bg-surface-3 px-2 py-1 text-[9px] font-bold uppercase tracking-wide text-muted">{entry.category}</span></div><h3 className="mt-4 font-semibold text-ink">{entry.title}</h3><p className="mt-1 text-xs leading-5 text-muted">{entry.summary}</p><div className="mt-auto flex items-center gap-3 pt-4 text-[10px] text-faint"><span>{entry.audience}</span><span className="ml-auto flex items-center gap-1"><Clock3 size={11} />{readingMinutes(document?.words ?? 0)} min</span></div></Link>;
      })}</div>}
    </section>
  </div>;
}

function DocumentationArticle({ slug }: { slug: string }) {
  const entry = documentationEntry(slug);
  const article = documents[slug];
  const [progress, setProgress] = useState(0);
  useEffect(() => {
    const update = () => {
      const height = globalThis.document.documentElement.scrollHeight - window.innerHeight;
      setProgress(height > 0 ? Math.min(100, Math.round((window.scrollY / height) * 100)) : 100);
    };
    update(); window.addEventListener("scroll", update, { passive: true }); window.addEventListener("resize", update);
    return () => { window.removeEventListener("scroll", update); window.removeEventListener("resize", update); };
  }, []);

  if (!entry || !article) return <div className="mx-auto max-w-3xl rounded-xl border border-line bg-surface p-10 text-center"><BookOpen className="mx-auto text-faint" size={32} /><h1 className="mt-4 text-xl font-semibold">Documentation page not found</h1><p className="mt-2 text-sm text-muted">The requested guide is unavailable or has moved.</p><Link href="/docs" className="mt-5 inline-flex items-center gap-2 text-sm font-semibold text-accent-text"><ArrowLeft size={14} />Return to documentation</Link></div>;

  const currentIndex = documentationEntries.findIndex((item) => item.slug === slug);
  const previous = documentationEntries[currentIndex - 1];
  const next = documentationEntries[currentIndex + 1];

  return <div className="mx-auto max-w-[1500px]">
    <div className="fixed left-0 right-0 top-16 z-30 h-0.5 bg-transparent lg:left-[252px]"><div className="h-full bg-accent-fill transition-[width]" style={{ width: `${progress}%` }} /></div>
    <div className="mb-4 flex items-center gap-1.5 text-[11px] text-muted"><Link href="/docs" className="hover:text-accent">Documentation</Link><ChevronRight size={12} /><span>{entry.category}</span><ChevronRight size={12} /><span className="text-ink">{entry.shortTitle}</span></div>
    <div className="grid gap-5 xl:grid-cols-[220px_minmax(0,1fr)_210px]">
      <aside className="hidden xl:block"><div className="sticky top-21 max-h-[calc(100vh-7rem)] overflow-y-auto rounded-lg border border-line bg-surface p-3"><DocumentNavigation active={slug} /></div></aside>
      <main className="min-w-0 overflow-hidden rounded-xl border border-line bg-surface shadow-sm">
        <header className="border-b border-line bg-surface-2 px-6 py-7 sm:px-9">
          <div className="flex flex-wrap items-center gap-2 text-[10px] font-bold uppercase tracking-[.14em] text-accent-text"><span>{entry.category}</span><span className="text-faint">•</span><span className="text-muted">{entry.audience}</span></div>
          <div className="mt-2 flex flex-col justify-between gap-4 md:flex-row md:items-end"><div><h1 className="text-3xl font-semibold tracking-tight text-ink">{entry.title}</h1><p className="mt-2 max-w-3xl text-sm leading-6 text-ink-2">{entry.summary}</p></div><div className="flex items-center gap-2">{slug === "architecture-design" && <Link href="/architecture" className="inline-flex h-9 items-center gap-2 rounded-md bg-accent-fill px-3 text-xs font-semibold text-white hover:bg-accent-fill-hover"><FileImage size={14} />View rendered atlas</Link>}<CopyPageLink /></div></div>
          <div className="mt-5 flex flex-wrap gap-3 text-[10px] text-muted"><span className="flex items-center gap-1"><Clock3 size={12} />{readingMinutes(article.words)} minute read</span><span>{article.words.toLocaleString("en-US")} words</span><span>Source: {article.source}</span></div>
        </header>
        <article className="documentation-prose px-6 py-7 sm:px-9 sm:py-9">
          <ReactMarkdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeSlug]} components={{
            a: ({ href, children }) => {
              const external = href?.startsWith("http");
              return <Link href={documentationHref(href)} target={external ? "_blank" : undefined} rel={external ? "noreferrer" : undefined}>{children}{external && <ExternalLink size={11} className="ml-1 inline" />}</Link>;
            },
          }}>{article.content}</ReactMarkdown>
        </article>
        <footer className="grid border-t border-line bg-surface-2 sm:grid-cols-2">
          <div className="p-5">{previous && <Link href={`/docs/${previous.slug}`} className="group block"><span className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wide text-faint"><ArrowLeft size={11} />Previous</span><b className="mt-1 block text-sm text-ink-2 group-hover:text-accent-text">{previous.title}</b></Link>}</div>
          <div className="border-t border-line p-5 text-right sm:border-l sm:border-t-0">{next && <Link href={`/docs/${next.slug}`} className="group block"><span className="flex items-center justify-end gap-1 text-[10px] font-bold uppercase tracking-wide text-faint">Next<ArrowRight size={11} /></span><b className="mt-1 block text-sm text-ink-2 group-hover:text-accent-text">{next.title}</b></Link>}</div>
        </footer>
      </main>
      <aside className="hidden xl:block"><div className="sticky top-21 rounded-lg border border-line bg-surface p-4"><h2 className="text-[10px] font-bold uppercase tracking-[.14em] text-faint">On this page</h2><nav className="mt-3 space-y-2">{article.headings.filter((heading) => heading.depth === 2).map((heading) => <a key={heading.id} href={`#${heading.id}`} className="block border-l border-line pl-3 text-[11px] leading-4 text-muted hover:border-accent hover:text-accent">{heading.title}</a>)}</nav><Link href="/docs" className="mt-5 flex items-center gap-2 border-t border-line pt-4 text-xs font-semibold text-accent-text"><BookOpen size={13} />All documentation</Link></div></aside>
    </div>
  </div>;
}

export function DocumentationPage({ slug }: { slug?: string }) {
  if (!slug || slug === "overview") return slug === "overview" ? <DocumentationArticle slug="overview" /> : <DocumentationHome />;
  return <DocumentationArticle slug={slug} />;
}
