import type { Instrument, NewsImpactRun, NewsItem } from "@lab/types/market";
export function activeImpact(status:string) {return ["saved","queued","running","waiting_provider","cancel_requested","waiting_approval"].includes(status);}
// A changed headline, publication date, model or watchlist needs a new analysis.
export function latestImpact(news:NewsItem, runs:NewsImpactRun[], watchlist:Instrument[], model:string) {
  return runs.find((r)=>r.request.model===model&&JSON.stringify(r.request.watchlist.map(instrumentIdentity))===JSON.stringify(watchlist.map(instrumentIdentity))&&r.request.sources.some((s)=>s.news.id===news.id&&s.news.title===news.title&&s.news.url===news.url&&s.news.published_at===news.published_at));
}
export function pendingNews(items:NewsItem[],runs:NewsImpactRun[],watchlist:Instrument[],model:string) {return items.filter((n)=>!latestImpact(n,runs,watchlist,model)).slice(0,6).map((n)=>n.id);}
export function impactStatus(status:string) {
 const labels:Record<string,string>={saved:"Submission incomplete",queued:"Queued with Rori",running:"Agent analyzing",waiting_provider:"Waiting for provider",cancel_requested:"Cancellation requested",canceled:"Canceled",failed:"Analysis failed",invalid_report:"Report validation failed",review_required:"Review not accepted",completed:"Reviewed analysis"};
 return labels[status]??status.replaceAll("_"," ");
}

function instrumentIdentity(i:Instrument){return [i.symbol,i.exchange,i.name,i.region,i.kind];}
export function mergeImpactRuns(initial:NewsImpactRun[],updates:NewsImpactRun[]) {
 const records=new Map(initial.map((r)=>[r.work_id,r]));
 for(const r of updates){const old=records.get(r.work_id);if(!old||r.updated_at>=old.updated_at)records.set(r.work_id,r);}
 return [...records.values()].sort((a,b)=>b.created_at.localeCompare(a.created_at)).slice(0,50);
}
