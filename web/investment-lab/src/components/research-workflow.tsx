import Link from "next/link";
import { BookOpen, ClipboardCheck, ExternalLink, FileSearch, Lightbulb, RefreshCw, ShieldCheck } from "lucide-react";
import type { InvestmentIdea } from "@lab/types/investment";
import type { ResearchQueue } from "@lab/services/research-assignments";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

export function ResearchExplanation() {
  return <section className="workflow-explanation" aria-labelledby="workflow-title" id="workflow">
    <div className="section-heading"><div><p className="eyebrow">How this workspace works</p><h2 id="workflow-title">An idea becomes useful when you can check it.</h2></div><Link href="/guide"><BookOpen size={15} />Full guide</Link></div>
    <div className="workflow-steps">
      <article><Lightbulb size={20} /><h3>1. Save a question</h3><p>A card stores your hypothesis, market, horizon, downside and what would prove it wrong. Saving alone starts no model call.</p></article>
      <article><FileSearch size={20} /><h3>2. Assign research</h3><p>In Rori, assign the saved card to an Alien Agent with this project grant. It reads the rules and saves progress, so another session can continue.</p></article>
      <article><ClipboardCheck size={20} /><h3>3. Review the evidence</h3><p>Read the report below and inspect its sources in Mission Control. Accept or request changes there. A submitted report is still unreviewed.</p></article>
    </div>
    <p className="workflow-boundary"><ShieldCheck size={16} />Task progress, market-data connection and financial confidence are separate. A research report does not sync prices or authorize a trade.</p>
  </section>;
}

const labels: Record<string, string> = { queued: "Waiting for agent", running: "In progress · check lease in Rori", awaiting_review: "Awaiting your review", accepted: "Handoff accepted", canceled: "Canceled" };
export function ResearchHandoffs({ queue, ideas, controlURL, onRefresh, refreshing }: { queue: ResearchQueue; ideas: InvestmentIdea[]; controlURL: string; onRefresh: () => void; refreshing: boolean }) {
  return <section className="research-handoffs" aria-labelledby="handoffs-title" id="research-queue">
    <div className="section-heading"><div><p className="eyebrow">Saved Rori assignments · up to 10 recent tasks</p><h2 id="handoffs-title">Research proposals & reports</h2></div><button className="queue-refresh" disabled={refreshing} onClick={onRefresh}><RefreshCw size={15} />{refreshing ? "Refreshing…" : "Refresh task status"}</button></div>
    {!queue.available && <p role="status" className="queue-warning">Some research records could not be loaded. This does not mean the work stopped. Open Rori or refresh to check.</p>}
    {queue.available && !queue.assignments.length && <p className="queue-empty">No research task is assigned to a card yet. Save a card, then choose it as the saved work item in Rori → Alien Agents → Assign work.</p>}
    <div className="handoff-grid">{queue.assignments.map((task) => <article className="handoff-card" key={task.id}>
      <div className="card-top"><span className="card-kind">{task.ref}</span><span className={`badge handoff-${task.status}`}>{labels[task.status]}</span></div>
      <h3>{task.title}</h3><p className="handoff-input">Input: {ideas.find((idea) => idea.id === task.work_id)?.ref} · {ideas.find((idea) => idea.id === task.work_id)?.title}</p>
      {task.report ? <><p className="handoff-summary">{task.report.summary.split(/\n\s*\n/)[0]}</p><details className="handoff-report"><summary>Read full research report</summary><Markdown remarkPlugins={[remarkGfm]} components={{ a: ({ href, children }) => <a href={href} target="_blank" rel="noopener noreferrer">{children}</a> }}>{task.report.summary}</Markdown></details>{task.report.next_steps && <p><strong>Next check:</strong> {task.report.next_steps}</p>}<p className="fine-print">{task.report.usage_reported ? "External usage is client-reported; inspect the handoff for totals." : "External tokens and cost: unmeasured. No zero-cost claim."}</p></> : <p>There is no saved report to show yet. Checkpoints and lease details are available in Rori.</p>}
      <a className="handoff-link" href={`${controlURL}/alien-agents#task=${task.id}`} target="_blank" rel="noopener noreferrer">{task.status === "awaiting_review" ? "Inspect & review in Rori" : "Open saved task in Rori"}<ExternalLink size={14} /></a>
    </article>)}</div>
    <p className="fine-print">These are recorded external contributions, not live trading signals. Status updates when you refresh; report acceptance does not validate returns or update a card’s market-data indicators.</p>
  </section>;
}
