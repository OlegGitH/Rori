"use client";

import {useEffect,useRef,useState} from "react";
import {Bot,Save,ShieldCheck,X} from "lucide-react";
import {strategyModels,unavailableStrategyModel} from "@lab/services/market";
import type {Strategy,StrategyAgentModel,StrategyRole,StrategyRules,StrategySetup} from "@lab/types/market";

const roles:{id:StrategyRole;label:string;description:string}[]=[
  {id:"jarvis",label:"Rori coordinator",description:"Delegates the analysis and synthesizes the reviewed result. OpenAI tool-capable models only."},
  {id:"research",label:"Research agent",description:"Examines this strategy's rules and saved evidence. Choose a different provider if useful."},
  {id:"critic",label:"Independent critic",description:"Checks unsupported conclusions, data gaps and risk. Review remains mandatory."},
];
const emptyRules:StrategyRules={source:"",universe:"",timeframe:"",entry:"",exit:"",sizing:"",invalidation:""};
const fields:{key:keyof StrategyRules;label:string;example:string}[]=[
  {key:"source",label:"Rule source",example:"HTTPS reference or your document name"},
  {key:"universe",label:"Instruments & market",example:"Exact stocks, ETFs, exchanges and exclusions"},
  {key:"timeframe",label:"Timeframe & session",example:"Daily bars; evaluate after the exchange closes"},
  {key:"entry",label:"Entry conditions",example:"Exact conditions, thresholds and confirmation"},
  {key:"exit",label:"Exit conditions",example:"Stops, targets and time-based exit"},
  {key:"sizing",label:"Position size & limits",example:"Sizing formula, exposure cap and research assumptions"},
  {key:"invalidation",label:"Invalidation",example:"When the hypothesis fails or must stop being considered"},
];

export function StrategySetupDialog({strategy,saved,models,canMutate,onSave,onClose}:{strategy:Strategy;saved?:StrategySetup;models:StrategyAgentModel[];canMutate:boolean;onSave:(setup:StrategySetup,key:string)=>Promise<StrategySetup>;onClose:()=>void}) {
  const dialog=useRef<HTMLDialogElement>(null);
  const [routes,setRoutes]=useState<StrategySetup["models"]>(saved?.models??{});
  const [rules,setRules]=useState(saved?.rules??emptyRules);
  const [includeRules,setIncludeRules]=useState(!!saved?.rules);
  const [busy,setBusy]=useState(false);const [error,setError]=useState("");
  const delivery=useRef<{body:string;key:string}|null>(null);
  useEffect(()=>{dialog.current?.showModal()},[]);
  async function submit() {
    const setup:StrategySetup={id:"",ref:"",created_at:"",strategy_id:strategy.id,models:routes,rules:includeRules?rules:null};
    const body=JSON.stringify(setup);if(delivery.current?.body!==body)delivery.current={body,key:crypto.randomUUID()};
    setBusy(true);setError("");
    try {await onSave(setup,delivery.current.key);onClose()}catch(e){setError(e instanceof Error?e.message:"Strategy setup could not be saved.")}finally{setBusy(false)}
  }
  return <dialog ref={dialog} className="strategy-dialog" aria-labelledby="strategy-dialog-title" onCancel={(e)=>{e.preventDefault();if(!busy)onClose()}}>
    <header><div><p className="eyebrow"><Bot size={15}/>STRATEGY TEAM & RULES</p><h2 id="strategy-dialog-title">{strategy.name}</h2></div><button type="button" className="icon-button" aria-label="Close strategy setup" disabled={busy} onClick={onClose}><X size={20}/></button></header>
    <p className="market-muted">This setup belongs to this strategy and project. Other strategies keep their own teams. Saving does not start a model call or trade.</p>
    {saved&&<p className="market-small">Saved version {saved.ref} · {saved.created_at?new Date(saved.created_at).toISOString().slice(0,16).replace("T"," ")+" UTC":"date unavailable"}</p>}
    <form onSubmit={(e)=>{e.preventDefault();void submit()}}><fieldset disabled={!canMutate||busy}>
      <div className="strategy-agent-fields">{roles.map((role)=>{
        const options=strategyModels(models,role.id);const selected=routes[role.id]??"";
        return <label key={role.id}><span><Bot size={15}/>{role.label}</span><select aria-label={role.label} value={selected} onChange={(e)=>setRoutes((previous)=>({...previous,[role.id]:e.target.value}))}>
          <option value="">Automatic · inherit Rori policy</option>
          {selected&&!options.some((m)=>m.reference===selected)&&<option value={selected} disabled>{selected} · no longer eligible</option>}
          {[...new Set(options.map((m)=>m.provider))].map((provider)=><optgroup key={provider} label={provider}>{options.filter((m)=>m.provider===provider).map((m)=><option key={m.reference} value={m.reference} disabled={unavailableStrategyModel(m)}>{m.model} · {!m.connected?"credential not connected":m.status}</option>)}</optgroup>)}
        </select><small>{role.description}</small></label>
      })}</div>
      <p className="strategy-boundary"><ShieldCheck size={16}/>Explicit models stay fixed for each submitted run. Automatic roles use the saved routing policy. Changing a model grants no new tools or trading permissions.</p>
      <label className="strategy-rules-toggle"><input type="checkbox" checked={includeRules} onChange={(e)=>setIncludeRules(e.target.checked)}/>Save my complete strategy rules</label>
      {strategy.status==="needs_rules"&&!includeRules&&<p className="market-small">You can save the team now. {strategy.name} remains blocked for research until all rule fields are completed.</p>}
      {includeRules&&<div className="strategy-rule-fields">{fields.map((field)=><label key={field.key}>{field.label}<textarea aria-label={field.label} required maxLength={700} rows={field.key==="source"||field.key==="timeframe"?2:3} value={rules[field.key]} placeholder={field.example} onChange={(e)=>setRules((previous)=>({...previous,[field.key]:e.target.value}))}/></label>)}</div>}
      {error&&<p role="alert" className="market-alert">{error}</p>}
      <footer><button className="market-secondary" type="button" onClick={onClose}>Cancel</button><button className="primary" type="submit"><Save size={16}/>{busy?"Saving…":"Save strategy setup"}</button></footer>
    </fieldset></form>
  </dialog>
}
