"use client";

import { useState } from "react";
import Link from "next/link";
import { CloudCog, Copy, Plus, Save, Send, Settings, Webhook as WebhookIcon } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { MetricCard } from "@/components/ui/metric-card";
import { cn } from "@/lib/utils";
import { platform } from "@/services/platform";
import type { OrganizationSettings } from "@/types/platform";
import { Empty, Loading, Notice, StatusBadge, Table, Toggle, field, label, td, th, useAction, useResource, when } from "./shared";
import {APINexPanel} from "../system/apinex-panel";
import { WorkingRulesPanel } from "./working-rules-panel";

/** Every external system the control plane talks to, plus signed webhooks
 *  for pushing audit events out. */
export function IntegrationsPage() {
  const { data, error, reload } = useResource(platform.integrations, 30_000);
  const action = useAction(reload);
  const [url, setURL] = useState("");
  const [events, setEvents] = useState<string[]>(["approval.requested", "security.finding", "incident.opened"]);
  const [secret, setSecret] = useState("");
  const connected = data?.integrations.filter((i) => i.status === "connected").length ?? 0;
  return <>
    <PageHeader eyebrow="System" title="Integrations" description="Model providers, identity, durable execution, rate limiting, MCP servers, and outbound webhooks — with their live connection state." />
    <Notice error={error || action.error} notice={action.notice} />
    <APINexPanel />
    {secret && <div role="status" className="mb-4 grid gap-2 rounded-md border border-ok-line bg-ok-soft px-3 py-3 text-sm text-ok"><b>Signing secret — shown once</b><div className="flex flex-wrap items-center gap-2"><code className="break-all rounded bg-surface px-2 py-1 font-mono text-xs text-ink">{secret}</code><Button variant="secondary" onClick={() => void navigator.clipboard.writeText(secret)}><Copy size={13} />Copy</Button><Button variant="ghost" onClick={() => setSecret("")}>Done</Button></div><span className="text-xs text-ink-2">Verify each delivery: HMAC-SHA256 over &quot;Jarvis-Timestamp.body&quot; must equal the v1 value in Jarvis-Signature.</span></div>}
    {!data ? <Loading /> : <>
      <div className="mb-4 grid gap-3 sm:grid-cols-3"><MetricCard icon={CloudCog} label="Connected" value={`${connected} / ${data.integrations.length}`} caption="Integrations reachable" /><MetricCard icon={WebhookIcon} label="Webhooks" value={data.webhooks.length} caption={`${data.webhooks.filter((w) => w.consecutive_failures > 0).length} failing`} severity={data.webhooks.some((w) => w.consecutive_failures > 0) ? "warning" : "safe"} /><MetricCard icon={Settings} label="Event types" value={data.event_types.length} caption="Available to subscribe" /></div>
      <Card className="mb-4"><Table><thead><tr><th className={th}>Integration</th><th className={th}>Kind</th><th className={th}>Status</th><th className={th}>Detail</th><th className={th}><span className="sr-only">Manage</span></th></tr></thead>
        <tbody>{data.integrations.map((i) => <tr key={i.key} className="border-t border-line"><td className={cn(td, "font-medium text-ink")}>{i.name}</td><td className={td}>{i.kind}</td><td className={td}><StatusBadge status={i.status} label={i.status.replace("_", " ")} /></td><td className={cn(td, "max-w-80 truncate")} title={i.detail}>{i.detail}</td><td className={cn(td, "text-right")}>{i.manage && <Link className="text-xs font-semibold text-accent-text hover:underline" href={i.manage}>Manage</Link>}</td></tr>)}</tbody></Table></Card>
      <Card><CardHeader><CardTitle>Webhooks</CardTitle></CardHeader><CardContent className="grid gap-4">
        <form className="grid gap-3" onSubmit={(event) => { event.preventDefault(); void action.run("create", async () => { const created = await platform.createWebhook(url.trim(), events); setSecret(created.secret); setURL(""); }); }}>
          <label className={label}>Endpoint (HTTPS)<input required type="url" className={field} placeholder="https://hooks.example.com/jarvis" value={url} onChange={(event) => setURL(event.target.value)} /></label>
          <fieldset><legend className="mb-1 text-xs font-medium text-ink-2">Events</legend><div className="flex flex-wrap gap-1.5">{data.event_types.map((type) => { const on = events.includes(type); return <button key={type} type="button" aria-pressed={on} onClick={() => setEvents(on ? events.filter((e) => e !== type) : [...events, type])} className={cn("rounded-full border px-2.5 py-1 font-mono text-[11px] transition", on ? "border-accent-line bg-accent-soft text-accent-text" : "border-line text-ink-2 hover:bg-hover")}>{type}</button>; })}</div></fieldset>
          <Button type="submit" className="w-fit" disabled={!events.length || action.busy !== ""}><Plus size={13} />Add webhook</Button></form>
        {data.webhooks.length === 0 ? <Empty title="No webhooks">Deliveries are batched, signed, retried with back-off, and pass through the network allowlist.</Empty> :
          <Table><thead><tr><th className={th}>Endpoint</th><th className={th}>Events</th><th className={th}>Last delivery</th><th className={th}>Status</th><th className={th}><span className="sr-only">Actions</span></th></tr></thead>
            <tbody>{data.webhooks.map((hook) => <tr key={hook.id} className="border-t border-line"><td className={cn(td, "font-mono")}>{hook.url}</td><td className={td}>{hook.event_types.join(", ")}</td><td className={td}>{hook.last_delivery_at ? `${when(hook.last_delivery_at)} · ${hook.last_status}` : hook.last_status || "never"}{hook.consecutive_failures > 0 && <span className="block text-bad">{hook.consecutive_failures} failures · retry {when(hook.next_attempt_at)}</span>}</td><td className={td}><StatusBadge status={hook.status === "active" ? "enabled" : "disabled"} label={hook.status} /></td>
              <td className={cn(td, "whitespace-nowrap text-right")}><Button variant="ghost" disabled={action.busy !== ""} onClick={() => void action.run(hook.id, async () => { const r = await platform.testWebhook(hook.id); if (!r.delivered) throw new Error(`Test delivery failed: ${r.error ?? r.status}`); action.setNotice(`Test delivered (${r.status}).`); })}><Send size={13} />Test</Button><Button variant="ghost" disabled={action.busy !== ""} onClick={() => void action.run(`s-${hook.id}`, () => platform.setWebhookStatus(hook.id, hook.status === "active" ? "paused" : "active"))}>{hook.status === "active" ? "Pause" : "Resume"}</Button></td></tr>)}</tbody></Table>}
      </CardContent></Card>
    </>}
  </>;
}

/** Organization-wide settings in one place; each section links to the page
 *  that explains it in depth. */
export function SettingsPage() {
  const { data, error, setData } = useResource(platform.settings, 0);
  const action = useAction();
  const [draft, setDraft] = useState<OrganizationSettings | null>(null);
  const value = draft ?? data;
  const update = (patch: Partial<OrganizationSettings>) => value && setDraft({ ...value, ...patch });
  return <>
    <PageHeader eyebrow="System" title="Settings" description="Organization-wide controls. Administrators can change them; every change is audited, and runs keep the limits they started with." actions={draft && <Button disabled={action.busy !== ""} onClick={() => void action.run("save", async () => { setData(await platform.updateSettings(draft)); setDraft(null); }, "Settings saved.")}><Save size={13} />Save changes</Button>} />
    <WorkingRulesPanel />
    <Notice error={error || action.error} notice={action.notice} />
    {!value ? <Loading /> : <div className="grid gap-4 xl:grid-cols-2">
      <Card><CardHeader><CardTitle>Autonomy</CardTitle><Link className="text-xs font-semibold text-accent-text hover:underline" href="/autonomy">Details</Link></CardHeader><CardContent className="grid gap-3 sm:grid-cols-3">
        {([["max_jobs", "Jobs per run", 50], ["max_manager_rounds", "Manager rounds", 30], ["max_specialist_turns", "Specialist turns", 30]] as const).map(([key, text, max]) => <label key={key} className={label}>{text}<input className={field} type="number" min={1} max={max} value={value[key]} onChange={(event) => update({ [key]: Number(event.target.value) })} /></label>)}
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Computers</CardTitle><Link className="text-xs font-semibold text-accent-text hover:underline" href="/devices">Computers</Link></CardHeader><CardContent className="grid gap-2">
        <Toggle checked={value.device_reads} onChange={(checked) => update({ device_reads: checked })} label="Agents may read computers" />
        <Toggle checked={value.device_commands} onChange={(checked) => update({ device_commands: checked })} label="Agents may propose commands" description="Always approval-gated." />
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Memory firewall</CardTitle><Link className="text-xs font-semibold text-accent-text hover:underline" href="/security/memory">Test rules</Link></CardHeader><CardContent><label className={label}>Mode<select className={field} value={value.firewall_mode} onChange={(event) => update({ firewall_mode: event.target.value as OrganizationSettings["firewall_mode"] })}><option value="off">Off</option><option value="flag">Flag</option><option value="redact">Redact</option><option value="block">Block</option></select></label></CardContent></Card>
      <Card><CardHeader><CardTitle>Network</CardTitle><Link className="text-xs font-semibold text-accent-text hover:underline" href="/network-access">Allowlist</Link></CardHeader><CardContent><Toggle checked={value.egress_enforced} onChange={(checked) => update({ egress_enforced: checked })} label="Enforce the egress allowlist" description="Requires at least one allowed host." /></CardContent></Card>
      <Card className="xl:col-span-2"><CardContent className="flex flex-wrap gap-x-6 gap-y-2 text-xs">{[["/costs", "Budgets and spending limits"], ["/models", "Model routing"], ["/tools", "Tool policies"], ["/settings/vault", "Credential vault"], ["/users", "Users and tokens"], ["/integrations", "Integrations and webhooks"]].map(([href, text]) => <Link key={href} href={href} className="font-semibold text-accent-text hover:underline">{text}</Link>)}<span className="ml-auto text-muted">Last changed {when(value.updated_at)}{value.updated_by ? ` by ${value.updated_by}` : ""}</span></CardContent></Card>
    </div>}
  </>;
}
