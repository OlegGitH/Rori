"use client";

import { useRef, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Activity, ArrowDownRight, ArrowUpRight, BookOpen, Boxes, Check, CircleHelp, ExternalLink, FlaskConical, Lightbulb, Link2, Plus, Search, ShieldCheck, SlidersHorizontal, X } from "lucide-react";
import type { IdeaContent, IdeaKind, InvestmentIdea, ResearchProject } from "@lab/types/investment";
import { filterIdeas, riskSize } from "@lab/lib/research";
import { HTTPIdeaService } from "@lab/services/ideas";

import { IdeaStatus } from "./idea-status";
import { ResearchExplanation, ResearchHandoffs } from "./research-workflow";
import type { ResearchQueue } from "@lab/services/research-assignments";

const kinds = { pattern: { label: "Pattern", icon: Activity }, logic: { label: "Strategy logic", icon: Boxes }, idea: { label: "Investment idea", icon: Lightbulb } };
const textFields = [
  ["hypothesis", "Hypothesis", "What could happen, and why?"],
  ["logic", "Reasoning and conditions", "Which observations would support this idea?"],
  ["evidence", "Evidence and gaps", "What is known? State clearly if this has not been tested."],
  ["risks", "Downside and uncertainty", "What could go wrong? Include concentration, costs and liquidity."],
  ["invalidation", "What would prove it wrong?", "Define a falsifiable condition."],
  ["next_check", "Next research step", "What must be checked before taking it further?"],
] as const;
const service = new HTTPIdeaService();

export function ResearchBoard({ project, initialIdeas, queue, controlURL }: { project: ResearchProject; initialIdeas: InvestmentIdea[]; queue: ResearchQueue; controlURL: string }) {
  const router = useRouter();
  const [refreshing, startRefresh] = useTransition();
  const [addedIdeas, setIdeas] = useState<InvestmentIdea[]>([]);
  const ideas = [...addedIdeas.filter((item) => !initialIdeas.some((saved) => saved.id === item.id)), ...initialIdeas];
  const [kind, setKind] = useState<IdeaKind | "all">("all");
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<InvestmentIdea | null>(null);
  const createDialog = useRef<HTMLDialogElement>(null);
  const detailDialog = useRef<HTMLDialogElement>(null);
  const filtered = filterIdeas(ideas, kind, query);
  const manual = ideas.filter((item) => item.content.origin === "manual").length;
  return <div className="workspace">
    <aside className="sidebar"><Link className="brand" href="/"><span className="brand-icon"><ArrowUpRight size={22} /></span><span>IDEA LAB<small>INVESTMENT RESEARCH</small></span></Link>
      <p className="nav-label">WORKSPACE</p><nav aria-label="Workspace"><Link href="/"><ArrowUpRight size={18} />Market terminal</Link><a className="active" href="#board"><Boxes size={18} />Research board<span>{ideas.length}</span></a><a href="#workflow"><CircleHelp size={18} />How it works</a><a href="#research-queue"><FlaskConical size={18} />Proposals & reports</a><a href="#connections"><Link2 size={18} />Connections</a><a href="#method"><BookOpen size={18} />Research method</a><a href="#risk"><SlidersHorizontal size={18} />Risk calculator</a></nav>
      <div className="sidebar-project"><p className="nav-label">Rori PROJECT</p><strong>{project.title}</strong><span>{project.ref} · v{project.version || "0.1.0"}</span><a href={`${controlURL}/projects/${project.id}`} target="_blank" rel="noopener noreferrer">Open project in Rori<ExternalLink size={14} /></a><p>Implementation work and Alien Agent reports are tracked in Mission Control.</p></div>
      <Link className="guide-link" href="/guide"><BookOpen size={15} />User guide & connection setup</Link>
      <div className="sidebar-foot"><ShieldCheck size={18} /><div>Research-only authority<small>No orders or transfers</small></div></div>
    </aside>
    <main><header className="topbar"><span><span className="status-dot" /> PostgreSQL-backed workspace</span><button onClick={() => { void fetch("/api/logout", { method: "POST" }).then((r) => { if (r.ok) { router.replace("/login"); router.refresh(); } }); }}>Sign out</button></header>
      <section className="hero" id="board"><div><p className="eyebrow">Observe. Question. Validate.</p><h1>Research, with a reason.</h1><p>Turn patterns into hypotheses. Make the logic visible.<br className="desktop-break" /> Keep evidence and downside beside every idea.</p></div><button className="primary" onClick={() => createDialog.current?.showModal()}><Plus size={18} />New research card</button></section>
      <div className="metrics"><div><span>Research cards</span><strong>{ideas.length}<small>saved records</small></strong></div><div><span>Your submissions</span><strong>{manual}<small>manual research</small></strong></div><div><span>Verified strategies</span><strong>—<small>validation not connected</small></strong></div><div><span>Trading authority</span><strong className="safe">None<small>research only</small></strong></div></div>
      <div className="research-notice"><FlaskConical size={19} /><p><strong>A hypothesis is a starting point.</strong> Cards marked “Example” are research templates, not current signals. Market prices and technical observations have a separate terminal; these cards remain unvalidated research, not current signals.</p></div>
      <ResearchExplanation />
      <ResearchHandoffs queue={queue} ideas={ideas} controlURL={controlURL} refreshing={refreshing} onRefresh={() => startRefresh(() => router.refresh())} />
      <div className="board-toolbar"><div role="group" aria-label="Filter by card type">{(["all", "pattern", "logic", "idea"] as const).map((value) => <button key={value} className={kind === value ? "selected" : ""} onClick={() => setKind(value)}>{value === "all" ? "All cards" : kinds[value].label}</button>)}</div><label className="search"><Search size={16} /><input aria-label="Search research cards" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search ideas or markets…" /></label></div>
      <div className="card-grid">{filtered.map((idea) => <IdeaCard key={idea.id} idea={idea} onOpen={() => { setSelected(idea); detailDialog.current?.showModal(); }} />)}</div>
      {filtered.length === 0 && <div className="empty"><Lightbulb size={28} /><h2>{ideas.length ? "No matching research" : "Start with a question"}</h2><p>{ideas.length ? "Try another type or search term." : "Create a pattern, strategy logic or investment idea card. It will be saved in your Rori project."}</p></div>}
      <Connections />
      <section className="method-section" id="method"><div className="section-heading"><div><p className="eyebrow">Research protocol</p><h2>A repeatable path from idea to evidence</h2></div><span className="badge">Paper testing planned</span></div><div className="method-grid">{[
        ["01", "Define", "Write a falsifiable hypothesis and a specific market universe."],
        ["02", "Source", "Capture licensed data, source dates and conflicting evidence."],
        ["03", "Test", "Use out-of-sample data, costs, slippage and a baseline. Testing engine is planned."],
        ["04", "Review", "Assess downside and uncertainty. Human review precedes any future trading scope."],
      ].map(([number, title, body]) => <article key={number}><span>{number}</span><h3>{title}</h3><p>{body}</p></article>)}</div></section>
      <RiskCalculator />
      <footer><span>{project.ref} · Separate application · Private workspace</span><p>Research tools cannot guarantee returns. No live execution is available in this release.</p></footer>
    </main>
    <dialog ref={createDialog} className="research-dialog" aria-labelledby="create-title"><div className="dialog-top"><div><p className="eyebrow">New research record</p><h2 id="create-title">Make the idea testable.</h2></div><button aria-label="Close new card" onClick={() => createDialog.current?.close()}><X size={20} /></button></div><IdeaForm onSaved={(idea) => { setIdeas((old) => [idea, ...old.filter((item) => item.id !== idea.id)]); createDialog.current?.close(); }} /></dialog>
    <dialog ref={detailDialog} className="research-dialog" aria-labelledby="detail-title"><div className="dialog-top"><div><p className="eyebrow">{selected?.ref} · {selected?.content.origin === "example" ? "Example template" : "Manual research"}</p><h2 id="detail-title">{selected?.title || "Research details"}</h2></div><button aria-label="Close research details" onClick={() => detailDialog.current?.close()}><X size={20} /></button></div>{selected && <IdeaDetail idea={selected} />}</dialog>
  </div>;
}

function IdeaCard({ idea, onOpen }: { idea: InvestmentIdea; onOpen: () => void }) {
  const c = idea.content; const Icon = kinds[c.kind].icon;
  return <article className={`idea-card ${c.kind}`}><div className="card-top"><span className="card-kind"><Icon size={16} />{kinds[c.kind].label}</span><span className={`badge ${c.origin === "example" ? "example" : ""}`}>{c.origin === "example" ? "Example" : "Research"}</span></div><h2>{idea.title}</h2><p className="hypothesis">{c.hypothesis}</p><div className="card-meta"><span>{c.universe}</span><span>{c.horizon}</span></div><IdeaStatus idea={idea} /><div className="card-risk"><ArrowDownRight size={17} /><div><strong>Downside to consider</strong><p>{c.risks}</p></div></div><div className="card-bottom"><span>{c.sources.length} source link{c.sources.length === 1 ? "" : "s"} · unverified</span><button onClick={onOpen} aria-label={`Inspect ${idea.title}`}>Inspect<ArrowUpRight size={16} /></button></div></article>;
}
function IdeaDetail({ idea }: { idea: InvestmentIdea }) {
  return <div className="idea-detail"><div className="detail-tags"><span className="badge">{idea.content.universe}</span><span className="badge">{idea.content.horizon}</span><span className="badge">Saved {idea.created_at.slice(0, 10)}</span></div>{textFields.map(([key, label]) => <section key={key}><h3>{label}</h3><p>{idea.content[key]}</p></section>)}<section><h3>Source links</h3><p className="fine-print">User-supplied references. These links have not been independently verified.</p>{idea.content.sources.map((source) => <a key={source} href={source} target="_blank" rel="noopener noreferrer">{new URL(source).hostname}<ExternalLink size={14} /></a>)}{!idea.content.sources.length && <p>No references supplied. Evidence remains incomplete.</p>}</section><p className="fine-print">Immutable submission · {idea.ref}. Revisions can be submitted as a new card. No approval or execution state is implied.</p></div>;
}
function IdeaForm({ onSaved }: { onSaved: (idea: InvestmentIdea) => void }) {
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  const operation = useRef({ signature: "", key: "" });
  return <form className="idea-form" onSubmit={async (event) => {
    event.preventDefault(); const form = event.currentTarget; const data = new FormData(form);
    const content = Object.fromEntries(["kind", "universe", "horizon", ...textFields.map(([key]) => key)].map((key) => [key, String(data.get(key) ?? "").trim()])) as unknown as IdeaContent;
    content.sources = String(data.get("sources") ?? "").split(/\r?\n/).map((s) => s.trim()).filter(Boolean); content.origin = "manual";
    const input = { title: String(data.get("title") ?? "").trim(), content }; const signature = JSON.stringify(input);
    if (operation.current.signature !== signature) operation.current = { signature, key: crypto.randomUUID() };
    setError(""); setBusy(true);
    try { const idea = await service.create(input, operation.current.key); form.reset(); onSaved(idea); }
    catch (err) { setError(err instanceof Error ? err.message : "Could not save."); } finally { setBusy(false); }
  }}><fieldset disabled={busy}><label>Title<input name="title" required maxLength={160} placeholder="A clear name for your hypothesis" /></label><div className="form-row"><label>Card type<select name="kind"><option value="pattern">Pattern</option><option value="logic">Strategy logic</option><option value="idea">Investment idea</option></select></label><label>Market universe<input name="universe" required maxLength={1500} placeholder="e.g. US equity ETFs" /></label><label>Time horizon<input name="horizon" required maxLength={1500} placeholder="e.g. 3–12 months" /></label></div>{textFields.map(([key, label, placeholder]) => <label key={key}>{label}<textarea name={key} required maxLength={1500} rows={3} placeholder={placeholder} /></label>)}<label>Source URLs <small>Optional · one HTTPS URL per line · up to 8</small><textarea name="sources" rows={3} maxLength={8000} placeholder="https://…" /></label><p className="fine-print">Saved as confidential research input in your Rori project. Saving creates no model call or trade.</p>{error && <p role="alert" className="error">{error}</p>}<button className="primary" type="submit">{busy ? "Saving to Rori…" : "Save research card"}<Check size={16} /></button></fieldset></form>;
}
function Connections() {
  const connectors = [
    { name: "Alpaca", kind: "Official local MCP", description: "Stock data and news. Prepared launcher pins v2.3.2 and excludes all account and trading groups.", href: "https://docs.alpaca.markets/us/docs/trading-api-mcp", keys: "https://app.alpaca.markets/", status: "Prepared · keys needed" },
    { name: "Alpha Vantage", kind: "Official research MCP", description: "Fundamentals, indicators and market research. Check your subscription’s frequency and data entitlements.", href: "https://mcp.alphavantage.co/", keys: "https://www.alphavantage.co/support/#api-key", status: "Documented · not connected" },
    { name: "Interactive Brokers", kind: "Official remote MCP", description: "Portfolio-aware research via broker authorization. Integration and tool allowlist are planned; orders stay under your control.", href: "https://www.interactivebrokers.com/en/trading/ai-integrations.php", keys: "https://www.interactivebrokers.com/en/trading/ai-integrations.php", status: "Planned · account consent needed" },
  ];
  return <section id="connections" className="connections"><div className="section-heading"><div><p className="eyebrow">Data & research tools</p><h2>Connect evidence, then evaluate.</h2></div><span className="badge"><ShieldCheck size={13} />Read-only scope</span></div><div className="connection-grid">{connectors.map((item) => <article key={item.name}><div className="connector-symbol"><Link2 size={22} /></div><h3>{item.name}</h3><span className="connector-type">{item.kind}</span><p>{item.description}</p><span className="connection-status"><span className="idle-dot" />{item.status}</span><div><a href={item.href} target="_blank" rel="noopener noreferrer">Documentation<ArrowUpRight size={14} /></a><a href={item.keys} target="_blank" rel="noopener noreferrer">Get access<ExternalLink size={14} /></a></div></article>)}</div><p className="fine-print">No provider is currently connected in this application. Server credentials and a successful connection test are required before showing market data.</p></section>;
}
function RiskCalculator() {
  const [values, setValues] = useState({ capital: 10000, riskPercent: 1, entry: 100, stop: 95, fees: 5 });
  const result = riskSize(values);
  return <section className="risk-section" id="risk"><div><p className="eyebrow">Illustrative calculation</p><h2>Make downside visible.</h2><p>Long-only position sizing from your own assumptions. This is arithmetic, not a recommendation.</p><p className="fine-print"><CircleHelp size={16} /> Stop orders can fill below the stop price. Gaps, slippage and taxes can increase losses. No live quote is used.</p></div><div className="calculator"><div className="calculator-inputs">{([ ["capital", "Capital ($)"], ["riskPercent", "Risk budget (%)"], ["entry", "Assumed entry ($)"], ["stop", "Assumed stop ($)"], ["fees", "Total fees ($)"] ] as const).map(([key, label]) => <label key={key}>{label}<input type="number" value={Number.isFinite(values[key]) ? values[key] : ""} min={0} step="any" onChange={(e) => setValues((v) => ({ ...v, [key]: e.target.value === "" ? NaN : Number(e.target.value) }))} /></label>)}</div>{result ? <div className="calc-result"><div><span>Illustrative shares</span><strong>{result.shares}</strong></div><div><span>Planned loss incl. fees</span><strong>${result.plannedLoss.toFixed(2)}</strong></div><div><span>Capital used</span><strong>${result.capitalUsed.toFixed(2)}</strong></div></div> : <p role="alert" className="error">Use positive capital and entry, a stop below entry, and a risk budget between 0 and 100%.</p>}</div></section>;
}
