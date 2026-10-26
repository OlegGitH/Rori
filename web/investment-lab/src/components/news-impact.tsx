"use client";
import { ExternalLink, ShieldCheck, Sparkles } from "lucide-react";
import { dateUTC } from "@lab/services/market";
import { activeImpact, impactStatus } from "@lab/services/news-impact";
import type { NewsImpactRun } from "@lab/types/market";

export function NewsImpact({run,newsID,controlURL,onAnalyze,disabled}:{run?:NewsImpactRun;newsID:string;controlURL:string;onAnalyze:()=>void;disabled:boolean}) {
 const assessment=run?.status==="completed"&&run.reviewed?run.items.find((i)=>i.news_id===newsID):undefined;
 return <div className={`news-impact ${assessment?"impact-recorded":""}`} data-impact-band={assessment?assessment.score>80?"systemic":assessment.score>60?"high":"normal":undefined}>
  <div className="impact-heading"><span><Sparkles size={14}/>{run?impactStatus(run.status):"Rori impact agent"}</span><button className="market-secondary" disabled={disabled||!!run&&activeImpact(run.status)&&run.status!=="saved"} onClick={onAnalyze}>{!run?"Analyze impact":run.status==="saved"?"Analyze again":activeImpact(run.status)?"In progress":"Analyze again"}</button></div>
  {run?.status==="waiting_provider"&&<p className="impact-wait">Waiting for model access, credits or concurrency. No impact score is available yet.</p>}
  {run?.error&&<p className="impact-error">{run.error}</p>}
  {assessment&&<>
   <div className="impact-metrics"><div><span>Potential impact</span><strong>{assessment.score}<small>/100</small></strong><b>{assessment.label}</b></div><div><span>Evidence confidence</span><strong>{assessment.confidence}<small>/100</small></strong><b>Subjective support</b></div></div>
   <meter min={0} max={100} value={assessment.score} aria-label="Potential news impact"/>
   <p className="impact-summary">{assessment.summary}</p>
   <div className="impact-exposures">{assessment.affected.map((e,i)=><div key={i}><details><summary><span className={`impact-direction direction-${e.direction}`}>{e.direction}</span><strong>{e.target}</strong><small>{e.kind.replaceAll("_"," ")}</small></summary><p>{e.mechanism}</p></details></div>)}</div>
   <p className="market-small">Horizon: {assessment.horizon} · Price change: not measured</p>
   <details><summary>Why this score? Evidence & limitations</summary><p>{assessment.rationale}</p><p><strong>Counterargument:</strong> {assessment.counterargument}</p><div className="impact-factors">{Object.entries(assessment.factors).map(([k,v])=><span key={k}>{k}: {v}/4</span>)}</div><p>Score = round((breadth + severity + likelihood + surprise) × 6.25). It measures potential materiality, not expected return or a calibrated probability.</p><a href={assessment.source_url} target="_blank" rel="noopener noreferrer">Captured source · {assessment.source_record_ref}<ExternalLink size={12}/></a><p>{assessment.source_coverage==="headline_only"?"Headline only · confidence capped at 40/100. Full article could not be captured.":"Official article excerpt captured; the full document may contain additional context."} Source check: {dateUTC(assessment.source_retrieved_at)}.</p></details>
  </>}
  {run&&<div className="impact-receipt"><span>{run.reviewed&&<ShieldCheck size={12}/>} {run.work_ref} · {dateUTC(run.updated_at)} · {run.models?.length?run.models.join(" · "):run.model||"Automatic routing"}</span>{run.run_id&&<a href={`${controlURL}/missions?run=${encodeURIComponent(run.run_id)}`} target="_blank" rel="noopener noreferrer">Run, sources & cost<ExternalLink size={12}/></a>}</div>}
 </div>;
}
