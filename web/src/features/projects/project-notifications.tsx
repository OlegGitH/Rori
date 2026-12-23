"use client";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { AtSign, Bell, Globe, Plug, Send, Webhook } from "lucide-react";
import { useConsoleIdentity } from "@/components/shell/console-identity";
import {
  projectNotifications,
  type ChannelKind,
  type NotificationCategory,
  type NotificationChannel,
  type NotificationChannelList,
} from "@/services/project-notifications";

const KINDS: Record<ChannelKind, { label: string; hint: string; icon: typeof Bell }> = {
  email: { label: "Email", hint: "A short summary to up to five addresses.", icon: AtSign },
  telegram: { label: "Telegram", hint: "A message from your own bot to a chat or channel.", icon: Send },
  webhook: { label: "Webhook", hint: "A signed JSON request. Rori gives you the signing secret once.", icon: Webhook },
  api_call: { label: "API call", hint: "A JSON request to your endpoint, with an optional credential header.", icon: Plug },
};

const CATEGORIES: Record<NotificationCategory, string> = {
  approvals: "Approvals waiting for a decision",
  attention: "Failures and things that need attention",
  security: "Security events",
  tasks: "Task and run progress",
  providers: "Model and provider activity",
};

const INTERVALS: Array<[number, string]> = [[0, "Send immediately"], [60, "At most once a minute"], [300, "At most every 5 minutes"], [900, "At most every 15 minutes"], [3600, "At most once an hour"]];

const field = "mt-1 block min-h-9 w-full rounded-md border border-line-strong bg-surface px-2 text-sm text-ink";
const button = "min-h-9 rounded-md border border-line-strong bg-surface px-3 text-xs font-medium disabled:cursor-not-allowed disabled:opacity-50";

type Form = { kind: ChannelKind; name: string; recipients: string; chatID: string; botToken: string; url: string; method: string; headerName: string; headerValue: string; categories: NotificationCategory[]; interval: number };
const blank = (list: NotificationChannelList | null): Form => ({ kind: list?.kinds[0] ?? "webhook", name: "", recipients: "", chatID: "", botToken: "", url: "", method: "POST", headerName: "", headerValue: "", categories: list?.default_categories ?? ["approvals", "attention", "security"], interval: list?.default_intervals[list.kinds[0] ?? "webhook"] ?? 0 });

function build(form: Form) {
  const base = { kind: form.kind, name: form.name.trim(), categories: form.categories, min_interval_seconds: form.interval };
  switch (form.kind) {
    case "email": return { ...base, config: { recipients: form.recipients.split(/[\s,;]+/).filter(Boolean) } };
    case "telegram": return { ...base, config: { chat_id: form.chatID.trim() }, secret: form.botToken.trim() };
    case "webhook": return { ...base, config: { url: form.url.trim() } };
    case "api_call": return { ...base, config: { url: form.url.trim(), method: form.method, ...(form.headerName.trim() ? { header_name: form.headerName.trim() } : {}) }, ...(form.headerValue ? { secret: form.headerValue } : {}) };
  }
}

function describe(channel: NotificationChannel): { text: string; tone: string } {
  if (channel.status === "paused") return { text: "Paused", tone: "text-muted" };
  if (channel.consecutive_failures > 0) return { text: `Failing — ${channel.last_status || "no answer"}; retrying`, tone: "text-bad" };
  if (channel.last_delivery_at) return { text: `Last sent ${new Date(channel.last_delivery_at).toISOString().slice(0, 16).replace("T", " ")} UTC`, tone: "text-ok" };
  return { text: "Active — waiting for the first event", tone: "text-muted" };
}

/** Where a project's events go: email, Telegram, a signed webhook or an API
 *  call. Everyone in the organization can see the channels; only an
 *  administrator can add, test, pause or remove one. */
export function ProjectNotifications({ projectID }: { projectID: string }) {
  const user = useConsoleIdentity();
  const canManage = user?.role === "admin" && user.permissions?.includes("admin");
  const [list, setList] = useState<NotificationChannelList | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [secret, setSecret] = useState("");
  const [busy, setBusy] = useState("");
  const [open, setOpen] = useState(false);
  const [confirming, setConfirming] = useState("");
  const [form, setForm] = useState<Form>(() => blank(null));
  const set = <K extends keyof Form>(key: K, value: Form[K]) => setForm((current) => ({ ...current, [key]: value }));

  const load = useCallback(async () => {
    try { setList(await projectNotifications.list(projectID)); setError(""); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Notification channels are unavailable."); }
  }, [projectID]);
  useEffect(() => {
    let active = true;
    void projectNotifications.list(projectID).then((next) => { if (active) { setList(next); setError(""); } })
      .catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : "Notification channels are unavailable."); });
    return () => { active = false; };
  }, [projectID]);

  async function run(id: string, action: () => Promise<void>) {
    if (busy) return;
    setBusy(id); setError(""); setNotice("");
    try { await action(); await load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "The change could not be saved."); }
    finally { setBusy(""); }
  }

  function chooseKind(kind: ChannelKind) { setForm((current) => ({ ...current, kind, interval: list?.default_intervals[kind] ?? current.interval })); }
  function toggle(category: NotificationCategory) {
    set("categories", form.categories.includes(category) ? form.categories.filter((c) => c !== category) : [...form.categories, category]);
  }
  function submit(event: FormEvent) {
    event.preventDefault();
    void run("create", async () => {
      const created = await projectNotifications.create(projectID, build(form));
      setSecret(created.secret ?? "");
      setNotice(`${KINDS[created.channel.kind].label} channel “${created.channel.name}” added. Send a test to confirm it works.`);
      setForm(blank(list)); setOpen(false);
    });
  }

  const available = list?.kinds ?? [];
  return (
    <section aria-label="Notifications" className="mb-4 rounded-lg border border-line bg-surface p-4">
      <div className="flex items-center gap-3">
        <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-info-soft text-info"><Bell size={17} /></span>
        <div className="min-w-0 flex-1">
          <h3 className="text-sm font-semibold text-ink">Notifications</h3>
          <p className="text-xs text-muted">{list ? `${list.channels.length} channel${list.channels.length === 1 ? "" : "s"} · email, Telegram, webhook or API call` : "Loading…"}</p>
        </div>
        {canManage && list && <button type="button" className={button} onClick={() => setOpen((value) => !value)} aria-expanded={open}>{open ? "Cancel" : "Add channel"}</button>}
      </div>
      <p className="mt-2 text-[11px] leading-5 text-muted">Sends this project’s events out of Rori to the places you choose. Messages carry references and titles, never prompts or private content.{!canManage && " Only an administrator can change channels."}</p>

      {error && <p role="alert" className="mt-2 text-xs text-bad">{error} <button type="button" onClick={() => void load()} className="underline">Retry</button></p>}
      {notice && <p role="status" className="mt-2 text-xs text-ok">{notice}</p>}
      {secret && (
        <div role="status" className="mt-2 grid gap-1 rounded-md border border-ok-line bg-ok-soft p-3 text-xs text-ok">
          <b>Signing secret — shown once</b>
          <code className="break-all select-all text-ink">{secret}</code>
          <span>Each request carries Rori-Signature: HMAC-SHA256 of “timestamp.body” with this secret. It cannot be shown again.</span>
          <button type="button" className={`${button} justify-self-start`} onClick={() => setSecret("")}>I have stored it</button>
        </div>
      )}

      {open && canManage && list && (
        <form onSubmit={submit} className="mt-3 grid gap-3 rounded-md border border-line bg-surface-2 p-3" aria-label="New notification channel">
          <fieldset className="grid gap-2">
            <legend className="text-xs font-medium text-ink">Send through</legend>
            <div className="flex flex-wrap gap-2">
              {available.map((kind) => {
                const Icon = KINDS[kind].icon;
                return <button key={kind} type="button" role="radio" aria-checked={form.kind === kind} onClick={() => chooseKind(kind)}
                  className={`${button} inline-flex items-center gap-1.5 ${form.kind === kind ? "border-accent bg-accent-soft text-ink" : ""}`}><Icon size={13} />{KINDS[kind].label}</button>;
              })}
            </div>
            <p className="text-[11px] text-muted">{KINDS[form.kind].hint}{!available.includes("email") && " Email is unavailable until an administrator configures a mail server (RORI_SMTP_*)."}</p>
          </fieldset>
          <label className="text-xs">Name<input required maxLength={120} className={field} value={form.name} onChange={(e) => set("name", e.target.value)} placeholder="On-call, Team chat, Billing alerts…" /></label>
          {form.kind === "email" && <label className="text-xs">Recipients<textarea required rows={2} className={field} value={form.recipients} onChange={(e) => set("recipients", e.target.value)} placeholder="ops@example.com, lead@example.com" /></label>}
          {form.kind === "telegram" && <>
            <label className="text-xs">Chat ID or @channel<input required className={field} value={form.chatID} onChange={(e) => set("chatID", e.target.value)} placeholder="-1001234567890" /></label>
            <label className="text-xs">Bot token<input required type="password" autoComplete="off" className={field} value={form.botToken} onChange={(e) => set("botToken", e.target.value)} placeholder="From @BotFather; stored encrypted" /></label>
          </>}
          {(form.kind === "webhook" || form.kind === "api_call") && <label className="text-xs">Endpoint (HTTPS)<input required type="url" className={field} value={form.url} onChange={(e) => set("url", e.target.value)} placeholder="https://example.com/rori" /></label>}
          {form.kind === "api_call" && <div className="grid gap-3 sm:grid-cols-3">
            <label className="text-xs">Method<select className={field} value={form.method} onChange={(e) => set("method", e.target.value)}><option>POST</option><option>PUT</option><option>PATCH</option></select></label>
            <label className="text-xs">Credential header<input className={field} value={form.headerName} onChange={(e) => set("headerName", e.target.value)} placeholder="Authorization" /></label>
            <label className="text-xs">Credential value<input type="password" autoComplete="off" className={field} value={form.headerValue} onChange={(e) => set("headerValue", e.target.value)} placeholder="Bearer …; stored encrypted" /></label>
          </div>}
          <fieldset className="grid gap-1">
            <legend className="text-xs font-medium text-ink">Tell me about</legend>
            {list.categories.map((category) => (
              <label key={category} className="flex items-center gap-2 text-xs"><input type="checkbox" checked={form.categories.includes(category)} onChange={() => toggle(category)} />{CATEGORIES[category]}</label>
            ))}
          </fieldset>
          <label className="text-xs">Frequency<select className={field} value={form.interval} onChange={(e) => set("interval", Number(e.target.value))}>{INTERVALS.map(([value, text]) => <option key={value} value={value}>{text}</option>)}</select></label>
          <div className="flex gap-2"><button type="submit" disabled={busy !== "" || form.categories.length === 0} className="min-h-9 rounded-md bg-accent-fill px-3 text-xs font-semibold text-white disabled:opacity-50">{busy === "create" ? "Adding…" : "Add channel"}</button></div>
        </form>
      )}

      {list && list.channels.length === 0 && !open && <p className="mt-3 text-xs text-muted">No channels yet. {canManage ? "Add one to be told when this project needs you." : "An administrator can add one."}</p>}
      {list && list.channels.length > 0 && (
        <ul className="mt-3 grid gap-2">
          {list.channels.map((channel) => {
            const Icon = KINDS[channel.kind]?.icon ?? Globe;
            const state = describe(channel);
            return (
              <li key={channel.id} className="rounded-md border border-line p-3">
                <div className="flex flex-wrap items-center gap-2">
                  <Icon size={14} className="shrink-0 text-muted" />
                  <b className="text-sm text-ink">{channel.name}</b>
                  <span className="text-[11px] text-muted">{KINDS[channel.kind]?.label} · {channel.target}</span>
                </div>
                <p className={`mt-1 text-xs ${state.tone}`}>{state.text}</p>
                <p className="mt-1 text-[11px] text-muted">{channel.categories.map((c) => CATEGORIES[c]).join(" · ")}</p>
                {canManage && (
                  <div className="mt-2 flex flex-wrap gap-2">
                    <button type="button" className={button} disabled={busy !== ""} onClick={() => void run(`t-${channel.id}`, async () => {
                      const result = await projectNotifications.test(projectID, channel.id);
                      if (!result.ok) throw new Error(`Test failed: ${result.status}`);
                      setNotice(`Test sent (${result.status}).`);
                    })}>{busy === `t-${channel.id}` ? "Sending…" : "Send test"}</button>
                    <button type="button" className={button} disabled={busy !== ""} onClick={() => void run(`p-${channel.id}`, async () => { await projectNotifications.update(projectID, channel.id, { status: channel.status === "active" ? "paused" : "active" }); })}>{channel.status === "active" ? "Pause" : "Resume"}</button>
                    {confirming === channel.id
                      ? <button type="button" className={`${button} border-bad text-bad`} disabled={busy !== ""} onClick={() => void run(`d-${channel.id}`, async () => { await projectNotifications.remove(projectID, channel.id); setConfirming(""); })}>Confirm remove</button>
                      : <button type="button" className={button} disabled={busy !== ""} onClick={() => setConfirming(channel.id)}>Remove</button>}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
