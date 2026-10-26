"use client";
import { useEffect, useRef, useState } from "react";
import { HTTPMarketService } from "@lab/services/market";
import { activeImpact, mergeImpactRuns } from "@lab/services/news-impact";
import type { NewsImpactRun } from "@lab/types/market";
const service=new HTTPMarketService();
export function useNewsImpact(initial:NewsImpactRun[]) {
 const [updates,setRuns]=useState<NewsImpactRun[]>([]),[busy,setBusy]=useState(false),[error,setError]=useState(""),[notice,setNotice]=useState(""),[submitted,setSubmitted]=useState(false);
 const runs=mergeImpactRuns(initial,updates);
 const keys=useRef(new Map<string,string>());
 const polling=submitted||runs.some((r)=>activeImpact(r.status)&&r.status!=="saved");
 useEffect(()=>{
  if(!polling)return;let active=true;
  const id=setInterval(()=>{void service.impacts().then((next)=>{if(active){setRuns(next);setSubmitted(false)}}).catch(()=>{/* Retain saved state; the next poll recovers without resubmitting paid work. */})},3000);
  return()=>{active=false;clearInterval(id)};
 },[polling]);
 async function analyze(ids:string[]) {
  if(!ids.length||busy)return;setBusy(true);setError("");setNotice("");
  const selection=[...ids].sort().join(":");const key=keys.current.get(selection)??crypto.randomUUID();keys.current.set(selection,key);
  try {const result=await service.analyzeNews(ids,key);keys.current.delete(selection);setSubmitted(true);setNotice(`Rori accepted ${ids.length} news item${ids.length===1?"":"s"}. Run ${result.run.id} continues after you close this page.`);try{setRuns(await service.impacts());setSubmitted(false)}catch{/* The accepted run is durable; status polling reconnects. */}}
  catch(e){setError(e instanceof Error?e.message:"News analysis could not be submitted.")}
  finally{setBusy(false)}
 }
 return {runs,busy,error,notice,analyze};
}
