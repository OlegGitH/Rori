"use client";

import {useContext,useEffect,useState} from "react";
import Link from "next/link";
import {GitBranch,RefreshCw,ShieldCheck} from "lucide-react";
import {Button} from "@/components/ui/button";
import {Card,CardContent,CardHeader,CardTitle} from "@/components/ui/card";
import {ConsoleIdentity} from "@/components/shell/console-identity";
import {apinexService,type APINexRoutingRule,type APINexModel} from "@/services/apinex";

const field="min-w-0 w-full rounded-md border border-line-strong bg-surface p-2 text-xs text-ink";
export function APINexRoutingPanel({onSaved}:{onSaved:()=>Promise<void>}) {
 const user=useContext(ConsoleIdentity);
 const [rule,setRule]=useState<APINexRoutingRule>();
 const [savedSignature,setSavedSignature]=useState("");
 const [models,setModels]=useState<APINexModel[]>([]);
 const [error,setError]=useState("");const [notice,setNotice]=useState("");const [busy,setBusy]=useState(false);
 useEffect(()=>{let active=true;void apinexService.routing().then(value=>{if(active){setRule(value);setSavedSignature(JSON.stringify({enabled:value.enabled,slots:value.slots}))}}).catch(e=>{if(active)setError(e instanceof Error?e.message:"Routing unavailable")});return()=>{active=false}},[]);
 const editable=user?.role==="admin";
 const dirty=!!rule&&savedSignature!==JSON.stringify({enabled:rule.enabled,slots:rule.slots});
 const options=[...new Set([...models.map(model=>`apinex::${model.id}`),...Object.values(rule?.slots??{}).flat()])].sort();
 async function refresh(){setBusy(true);setError("");try{const catalog=await apinexService.models();setModels(catalog.data);setNotice(`${catalog.data.length} authenticated routes fetched. Catalog availability is not a generation or quality test.`)}catch(e){setError(e instanceof Error?e.message:"Catalog unavailable")}finally{setBusy(false)}}
 async function save(){if(!rule)return;setBusy(true);setError("");setNotice("");try{const saved=await apinexService.saveRouting(rule);setRule(saved);setSavedSignature(JSON.stringify({enabled:saved.enabled,slots:saved.slots}));setNotice(`Rule v${saved.version} saved. ${saved.enabled?"New tasks use these APINex preferences; existing runs retain their saved routes.":"Automatic APINex preferences disabled for new tasks."}`);await onSaved()}catch(e){setError(e instanceof Error?e.message:"Could not save the rule. Reload to resolve a conflicting edit.")}finally{setBusy(false)}}
 function change(slot:string,index:number,value:string){if(!rule)return;const chain=[...(rule.slots[slot]??[])];chain[index]=value;setRule({...rule,slots:{...rule.slots,[slot]:chain.filter(Boolean)}})}
 return <Card id="apinex-routing" className="mb-4" data-testid="apinex-routing"><CardHeader><div><CardTitle><span className="flex items-center gap-2"><GitBranch size={16}/>APINex model selection</span></CardTitle><p className="mt-1 text-xs text-muted">{rule?.version?`Saved rule v${rule.version}`:"Suggested rule · not saved"} · {dirty?"Unsaved changes · not applied":rule?.enabled?"Enabled for new tasks":"Disabled"}</p></div><ShieldCheck size={18} className="text-ok"/></CardHeader><CardContent className="space-y-4">
 <p className="text-xs leading-5 text-ink-2">Rori chooses by task difficulty and specialist role. Healthy routes lead; degraded or exhausted routes move to the end. Disabled routes are skipped. Fallbacks stay inside the saved slot list. An explicit investment strategy team takes precedence.</p>
 <div className="rounded-md border border-line bg-surface-2 p-3 text-xs leading-5 text-ink-2"><b className="text-ink">Text research and independent review.</b> The default leaves engineering and the executive on their existing tool-capable providers. APINex cannot browse, edit files or execute tools through this adapter. Its route names and free category come from the gateway; quality and upstream identity are not independently verified. Unknown prices keep the conservative budget estimate.</div>
 <label className="flex items-center gap-2 text-xs font-semibold"><input type="checkbox" role="switch" aria-label="Use APINex routing rule" checked={rule?.enabled??false} disabled={!rule||!editable||busy} onChange={event=>rule&&setRule({...rule,enabled:event.target.checked})}/>Use APINex preferences for new tasks</label>
 <div className="overflow-x-auto"><table className="w-full min-w-[620px] text-left text-xs"><thead className="text-muted"><tr><th className="pb-2">Specialist / difficulty</th><th className="pb-2">Preferred model</th><th className="pb-2">Fallback</th></tr></thead><tbody>{Object.entries(rule?.slots??{}).sort(([a],[b])=>a.localeCompare(b)).map(([slot,chain])=><tr key={slot} className="border-t border-line"><th className="py-2 pr-3 font-medium capitalize">{slot.replace("/"," · ")}</th>{[0,1].map(index=><td key={index} className="py-2 pr-2"><select aria-label={`${slot} ${index===0?"primary":"fallback"}`} className={field} disabled={!editable||busy} value={chain[index]??""} onChange={event=>change(slot,index,event.target.value)}>{index===1&&<option value="">No fallback</option>}{options.map(ref=><option key={ref} value={ref} disabled={chain[1-index]===ref}>{ref.replace("apinex::free/","")}</option>)}</select></td>)}</tr>)}</tbody></table></div>
 <p className="text-[11px] leading-5 text-muted">Durable requests share one in-flight call per APINex credential, with at least 13 seconds between starts across models and a cooldown after each response (conservative pacing for this account’s 5 RPM). Waiting preserves the three-provider-attempt budget. Manual credential tests also consume provider allowance. This is a throughput guard, not a free-token guarantee.</p>
 {rule?.catalog_checked_at&&<p className="text-[10px] text-muted">Catalog validated when saved: {new Date(rule.catalog_checked_at).toISOString()}</p>}
 {error&&<p role="alert" className="rounded-md border border-bad-line bg-bad-soft p-3 text-xs text-bad">{error}</p>}{notice&&<p role="status" className="text-xs text-ok">{notice}</p>}
 <div className="flex flex-wrap gap-2"><Button disabled={!editable||!rule||busy} onClick={()=>void save()}>Save APINex rule</Button><Button variant="outline" disabled={!editable||busy} onClick={()=>void refresh()}><RefreshCw size={13}/>Refresh model choices</Button><Link href="/docs/apinex" className="self-center px-2 text-xs text-accent-text underline">Routing & setup guide</Link><Link href="/activity" className="self-center text-xs text-accent-text underline">Selection and usage events</Link></div>{!editable&&<p className="text-xs text-muted">An organization administrator can change this rule.</p>}
 </CardContent></Card>;
}
