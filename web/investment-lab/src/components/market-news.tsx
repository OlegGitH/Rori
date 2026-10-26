"use client";
import { ExternalLink, Newspaper, RefreshCw, Radio, Sparkles } from "lucide-react";
import { useState } from "react";
import type { MarketNews, NewsImpactRun, MarketConfig } from "@lab/types/market";
import { dateUTC } from "@lab/services/market";

import { NewsImpact } from "./news-impact";
import { useNewsImpact } from "./use-news-impact";
import { latestImpact, pendingNews } from "@lab/services/news-impact";
export function EconomicNews({ news, busy, canMutate, onRefresh, impacts, config, controlURL }: {news:MarketNews|null;busy:boolean;canMutate:boolean;onRefresh:()=>void;impacts:NewsImpactRun[];config:MarketConfig;controlURL:string}) {
 const agent=useNewsImpact(impacts);
 const pending=pendingNews(news?.items??[],agent.runs,config.watchlist,config.model);
  const [filter,setFilter]=useState("All");
  const items=(news?.items??[]).filter((n)=>filter==="All"||(filter==="People"?n.kind==="commentary":n.region===filter));
  return <section id="economic-news" className="market-panel news-panel">
    <div className="market-section-heading"><div><p className="eyebrow"><Radio size={13}/>Official sources · periodically refreshed</p><h2>Economics & influential voices</h2></div><button className="market-secondary" disabled={!canMutate||busy} onClick={onRefresh}><RefreshCw size={14} className={busy?"spin":""}/>{busy?"Checking sources…":"Check latest news"}</button></div>
    <p className="market-muted">Fed and ECB releases, speeches and interviews. Rori can assess potential materiality, affected markets and evidence confidence. Topics are keyword classifications; scores appear only after a validated, independently reviewed run. Broader corporate and investor commentary is not connected.</p>
    <div className="feed-statuses">{news?.feeds.map((f)=><a key={f.url} href={f.url} target="_blank" rel="noopener noreferrer" className={f.status==="connected"?"feed-ok":"feed-error"}><span className="status-dot"/>{f.name} · {f.status==="connected"?`${f.count} retrieved`:"unavailable"}</a>)}<span>Last check: {dateUTC(news?.retrieved_at)}{news?` · ${news.ref}`:""}</span></div>
    <div className="impact-toolbar"><button className="primary" disabled={!canMutate||agent.busy||pending.length===0} onClick={()=>void agent.analyze(pending)}><Sparkles size={14}/>{agent.busy?"Submitting to Rori…":`Analyze latest news${pending.length?` (${pending.length})`:""}`}</button><span>The impact agent estimates what each item could affect, in which direction and how strongly. Up to 6 items per run · source snapshots saved · model usage is billed to your configured provider</span></div>{agent.error&&<p role="alert" className="impact-error">{agent.error}</p>}{agent.notice&&<p role="status" className="impact-notice">{agent.notice}</p>}
    <div className="market-tabs" role="group" aria-label="News filters">{["All","US","Europe","People"].map((v)=><button key={v} aria-pressed={filter===v} onClick={()=>setFilter(v)}>{v}</button>)}</div>
    {items.length===0?<div className="market-empty"><Newspaper size={26}/><h3>No saved updates in this view</h3><p>{news?"Select another region or inspect the source connection states.":"Check the official feeds to save current headlines and source links."}</p></div>:<div className="economic-grid">{items.map((n)=><article className="economic-card" key={n.id}><div className="economic-meta"><span>{n.region}</span><span>{n.kind==="commentary"?"Speech / interview":"Official release"}</span></div><a href={n.url} target="_blank" rel="noopener noreferrer"><h3>{n.title}<ExternalLink size={13}/></h3></a>{n.speaker&&<p className="speaker-name">{n.speaker} · name supplied in the source headline</p>}<div className="economic-relevance"><strong>{n.topic}</strong><p>{n.relevance}</p></div><NewsImpact newsID={n.id} run={latestImpact(n,agent.runs,config.watchlist,config.model)} controlURL={controlURL} disabled={!canMutate||agent.busy} onAnalyze={()=>void agent.analyze([n.id])}/><footer><span>{n.source}</span><time>{dateUTC(n.published_at)}</time></footer></article>)}</div>}
  </section>;
}
