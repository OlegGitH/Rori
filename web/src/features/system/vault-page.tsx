"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { CheckCircle2, CircleX, EyeOff, KeyRound, LockKeyhole, PlugZap, RefreshCw, ShieldCheck, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ProviderAdvisorPanel } from "./provider-advisor-panel";
import { APINexPanel } from "./apinex-panel";
import { ProviderFinder } from "@/features/system/provider-finder";
import { vaultService } from "@/services/vault";
import type { CreateVaultCredential, VaultCredential, VaultCredentialTestResult } from "@/types/vault";

const providers = [
  ["openai", "OpenAI"], ["codex", "Codex / OpenAI compatible"], ["anthropic", "Anthropic / Claude"],
  ["google-gemini", "Google Gemini"], ["perplexity", "Perplexity Agent API"], ["mistral", "Mistral"], ["groq", "Groq"],
  ["twelvedata", "Twelve Data · market research"], ["openrouter", "OpenRouter"], ["huggingface", "Hugging Face Inference Providers"], ["apinex", "APINex · free-category models"], ["custom", "Custom provider"],
] as const;

const emptyForm: CreateVaultCredential = { provider: "openai", label: "Primary", base_url: "", workspace_id: "", secret: "" };
const field = "h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm outline-none transition focus:border-accent focus:ring-2 focus:ring-accent/30";
const defaultTestModels: Record<string, string> = {
  openai: "gpt-4.1-mini", codex: "gpt-4.1-mini", anthropic: "claude-haiku-4-5-20251001",
  "google-gemini": "gemini-3.5-flash-lite", mistral: "mistral-small-latest", groq: "llama-3.1-8b-instant",
  perplexity: "openai/gpt-5.6-luna", openrouter: "openai/gpt-oss-20b", custom: "",
  huggingface: "openai/gpt-oss-120b:fastest", apinex: "free/kimi-k3",
};

const runtimeProviders = new Set(["openai", "codex", "anthropic", "google-gemini", "perplexity", "mistral", "groq", "openrouter", "huggingface", "apinex"]);

function date(value: string | null) {
  return value ? new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)) : "Never";
}

export function VaultPage() {
  const [credentials, setCredentials] = useState<VaultCredential[]>([]);
  const [form, setForm] = useState<CreateVaultCredential>(emptyForm);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [rotating, setRotating] = useState<string | null>(null);
  const [rotationSecret, setRotationSecret] = useState("");
  const [confirmRevoke, setConfirmRevoke] = useState<string | null>(null);
  const [testing, setTesting] = useState<string | null>(null);
  const [testRunning, setTestRunning] = useState(false);
  const [testModel, setTestModel] = useState("");
  const [testWorkspace, setTestWorkspace] = useState("");
  const [testResults, setTestResults] = useState<Record<string, VaultCredentialTestResult>>({});

  const load = useCallback(async () => {
    try { setCredentials(await vaultService.list()); setError(""); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load credentials"); }
    finally { setLoading(false); }
  }, []);

  useEffect(() => {
    let active = true;
    vaultService.list().then((items) => {
      if (active) { setCredentials(items); setError(""); }
    }).catch((cause: unknown) => {
      if (active) setError(cause instanceof Error ? cause.message : "Could not load credentials");
    }).finally(() => {
      if (active) setLoading(false);
    });
    return () => { active = false; };
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true); setError(""); setNotice("");
    try {
      const created = await vaultService.create(form);
      setCredentials((current) => [...current, created].sort((a, b) => a.provider.localeCompare(b.provider)));
      setForm({ ...emptyForm, provider: form.provider });
      setTesting(created.provider === "twelvedata" ? null : created.id); setTestModel(defaultTestModels[created.provider] ?? ""); setTestWorkspace(created.workspace_id ?? "");
      setNotice(created.provider === "twelvedata" ? `${created.label} was encrypted and stored. Select it in Investment Idea Lab → Data & AI connections, save settings, then refresh a symbol to test actual exchange access.` : `${created.label} was encrypted and stored. Run the connection test below to verify the key and model.`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not store credential"); }
    finally { setSaving(false); }
  }

  async function rotate(item: VaultCredential) {
    setSaving(true); setError(""); setNotice("");
    try {
      const updated = await vaultService.rotate(item.id, rotationSecret, item.base_url, item.workspace_id ?? "");
      setCredentials((current) => current.map((credential) => credential.id === item.id ? updated : credential));
      setRotating(null); setRotationSecret("");
      setTestResults((current) => { const next = { ...current }; delete next[item.id]; return next; });
      setNotice(`${item.label} was rotated. The previous encrypted value was replaced.`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not rotate credential"); }
    finally { setSaving(false); }
  }

  async function revoke(item: VaultCredential) {
    setSaving(true); setError(""); setNotice("");
    try {
      const updated = await vaultService.revoke(item.id);
      setCredentials((current) => current.map((credential) => credential.id === item.id ? updated : credential));
      setConfirmRevoke(null);
      setTestResults((current) => { const next = { ...current }; delete next[item.id]; return next; });
      setNotice(`${item.label} was revoked and its encrypted payload was removed.`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not revoke credential"); }
    finally { setSaving(false); }
  }

  async function test(item: VaultCredential) {
    setTestRunning(true); setError(""); setNotice("");
    try {
      const result = await vaultService.test(item.id, testModel.trim(), testWorkspace.trim());
      setTestResults((current) => ({ ...current, [item.id]: result }));
      if (result.status === "connected") {
        setCredentials((current) => current.map((credential) => credential.id === item.id ? { ...credential, workspace_id: testWorkspace.trim() || credential.workspace_id, last_used_at: result.checked_at, last_tested_at: result.checked_at, last_test_status: "connected", last_test_model: result.model, last_test_latency_ms: result.latency_ms } : credential));
      }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Credential test failed"); }
    finally { setTestRunning(false); }
  }

  return <>
    <PageHeader eyebrow="System / Secrets" title="Provider Credential Vault" description="Store model-provider credentials behind the control plane. Secrets are encrypted before PostgreSQL persistence and never returned by the API." status="Encrypted" />
    <ProviderAdvisorPanel />
    <APINexPanel credentialRevision={credentials.map(item=>`${item.id}:${item.status}:${item.updated_at}`).join(",")} /><ProviderFinder />
    <div className="mb-4 flex flex-wrap items-center gap-x-5 gap-y-2 rounded-lg border border-line bg-surface px-4 py-3" aria-label="Credential lifecycle guide">
      <b className="mr-auto text-xs text-ink">Credential workflow</b>
      {[["1", "Add encrypted key"], ["2", "Run model test"], ["3", "Assign route"], ["4", "Rotate or revoke"]].map(([number, title]) => <div key={number} className="flex items-center gap-2 text-[10px] font-semibold text-ink-2"><span className="grid size-5 place-items-center rounded-full bg-accent-soft text-[9px] font-bold text-accent-text">{number}</span>{title}</div>)}
    </div>
    {error && <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-4 py-3 text-xs text-bad">{error}</div>}
    {notice && <div role="status" className="mb-4 flex items-center gap-2 rounded-md border border-ok-line bg-ok-soft px-4 py-3 text-xs text-ok"><CheckCircle2 size={15} />{notice}</div>}
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_370px]">
      <Card>
        <CardHeader><div><CardTitle>Stored credentials</CardTitle><p className="mt-1 text-xs text-muted">Only masked metadata is available after storage.</p></div><Button variant="outline" onClick={() => { setLoading(true); void load(); }} disabled={loading}><RefreshCw size={13} className={loading ? "animate-spin" : ""} />Refresh</Button></CardHeader>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[820px] text-left text-xs">
            <thead><tr className="border-b bg-surface-2 text-[10px] uppercase tracking-wide text-muted">{["Provider", "Credential", "Endpoint", "Last used", "State", "Actions"].map((name) => <th key={name} className="px-4 py-3">{name}</th>)}</tr></thead>
            <tbody>
              {!loading && credentials.length === 0 && <tr><td colSpan={6} className="px-5 py-14 text-center text-muted"><LockKeyhole className="mx-auto mb-3 text-faint" size={28} /><b className="block text-ink-2">No provider credentials stored</b><span>Add the first key using the secured form.</span></td></tr>}
              {credentials.map((item) => <tr key={item.id} className="border-b align-top last:border-0">
                <td className="px-4 py-4"><b>{providers.find(([id]) => id === item.provider)?.[1] ?? item.provider}</b><span className="mt-1 block font-mono text-[9px] text-faint">{item.id.slice(0, 12)}</span></td>
                <td className="px-4 py-4"><b>{item.label}</b><span className="mt-1 flex items-center gap-1 font-mono text-muted"><EyeOff size={11} />•••• •••• •••• {item.last_four}</span></td>
                <td className="max-w-60 px-4 py-4 text-muted"><span className="break-all">{item.base_url || "Provider default"}</span>{item.workspace_id && <small className="mt-1 block font-mono">{item.workspace_id}</small>}<small className="mt-1 block">Updated {date(item.updated_at)}</small></td>
                <td className="px-4 py-4 text-muted">{date(item.last_used_at)}</td>
                <td className="px-4 py-4"><Badge severity={item.status === "active" ? "safe" : "critical"}>{item.status}</Badge>{item.last_test_status && <Badge className="ml-1" severity={item.last_test_status === "connected" ? "safe" : "critical"}>{item.last_test_status}</Badge>}<small className="mt-1 block text-faint">AES key v{item.key_version}{item.last_test_model ? ` · ${item.last_test_model}` : ""}</small></td>
                <td className="px-4 py-4">
                  {item.status === "active" && rotating !== item.id && confirmRevoke !== item.id && testing !== item.id && <div className="flex gap-2"><Button disabled={item.provider === "stripe-store" || item.provider === "twelvedata" || item.provider.startsWith("broker-")} title={item.provider === "stripe-store" ? "Verify merchant payments in IncomeManager; this is not a model credential." : item.provider.startsWith("broker-") ? "Verify this account under Investment Idea Lab → Broker accounts; this is not a model credential." : item.provider === "twelvedata" ? "Test market access by refreshing an instrument in Investment Idea Lab." : undefined} onClick={() => { setTesting(item.id); setTestModel(item.last_test_model || defaultTestModels[item.provider] || ""); setTestWorkspace(item.workspace_id ?? ""); setRotating(null); setRotationSecret(""); setConfirmRevoke(null); }}><PlugZap size={12} />{item.provider === "stripe-store" ? "Verify in IncomeManager" : item.provider.startsWith("broker-") ? "Verify in Investment Lab" : item.provider === "twelvedata" ? "Test in Investment Lab" : "Test"}</Button><Button variant="outline" disabled={item.provider === "stripe-store"} title={item.provider === "stripe-store" ? "Use IncomeManager to disable and replace the merchant connection." : undefined} onClick={() => { setRotating(item.id); setRotationSecret(""); setTesting(null); setConfirmRevoke(null); }}><RefreshCw size={12} />Rotate</Button><Button variant="ghost" className="text-bad" onClick={() => { setConfirmRevoke(item.id); setTesting(null); setRotating(null); setRotationSecret(""); }}><Trash2 size={12} />Revoke</Button></div>}
                  {testing === item.id && <div className="w-72 space-y-2 rounded-lg border border-accent-line bg-accent-soft p-3"><label className="block text-[10px] font-semibold uppercase tracking-wide text-info">Test model<input aria-label={`Test model for ${item.label}`} value={testModel} onChange={(event) => setTestModel(event.target.value)} className={`${field} mt-1 bg-surface font-mono text-xs`} placeholder="Provider model ID" /></label>{item.provider === "anthropic" && <label className="block text-[10px] font-semibold uppercase tracking-wide text-info">Workspace ID<input aria-label={`Workspace ID for ${item.label}`} value={testWorkspace} onChange={(event) => setTestWorkspace(event.target.value)} className={`${field} mt-1 bg-surface font-mono text-xs`} placeholder="wrkspc_…" /><span className="mt-1 block normal-case font-normal text-accent-text">Required for Anthropic keys that can access multiple workspaces. Find it in Claude Console → Settings → Workspaces.</span></label>}<p className="text-[10px] leading-4 text-accent-text">Runs one tiny generation and may use a small amount of provider quota.</p><div className="flex gap-2"><Button disabled={testRunning || !testModel.trim()} onClick={() => void test(item)}><PlugZap size={12} />{testRunning ? "Testing…" : "Run test"}</Button><Button variant="ghost" disabled={testRunning} onClick={() => setTesting(null)}>Close</Button></div>{testResults[item.id] && <CredentialTestStatus result={testResults[item.id]} />}</div>}
                  {rotating === item.id && <div className="w-64 space-y-2">{item.provider.startsWith("broker-") && <p className="text-xs text-ink-2">Enter a JSON pair with api_key and api_secret from the same broker environment. Then verify again in Investment Lab → Broker accounts.</p>}<input type="password" autoComplete="new-password" value={rotationSecret} onChange={(event) => setRotationSecret(event.target.value)} className={field} placeholder="New secret" /><div className="flex gap-2"><Button disabled={saving || rotationSecret.length < 8} onClick={() => void rotate(item)}>Replace key</Button><Button variant="ghost" onClick={() => { setRotating(null); setRotationSecret(""); }}>Cancel</Button></div></div>}
                  {confirmRevoke === item.id && <div className="w-64 rounded border border-bad-line bg-bad-soft p-3"><b className="text-bad">Remove this secret permanently?</b><p className="my-2 text-[10px] text-bad">Audit metadata remains available.</p><div className="flex gap-2"><Button variant="danger" disabled={saving} onClick={() => void revoke(item)}>Confirm revoke</Button><Button variant="ghost" onClick={() => setConfirmRevoke(null)}>Cancel</Button></div></div>}
                </td>
              </tr>)}
            </tbody>
          </table>
        </div>
      </Card>
      <div className="space-y-4">
        <Card><CardHeader><CardTitle>Add provider credential</CardTitle><KeyRound className="text-accent-text" size={18} /></CardHeader><CardContent>
          <form className="space-y-4" onSubmit={submit}>
            <label className="block text-xs font-semibold text-ink-2">Provider<select className={`${field} mt-1`} value={form.provider} onChange={(event) => setForm({ ...form, provider: event.target.value })}>{providers.map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select><span className="mt-1.5 block text-[10px] font-normal leading-4 text-muted">{form.provider === "twelvedata" ? "Read-only market adapter. Get a key at twelvedata.com, store it here, then select it and refresh an instrument in Investment Idea Lab. Exchange access and quotas depend on your plan." : runtimeProviders.has(form.provider) ? "Runtime enabled. Test the credential, then assign it to a specialist route using provider::model." : "Secure storage and connection testing are available; this custom endpoint is not eligible for automatic runtime routing."}</span></label>
            <label className="block text-xs font-semibold text-ink-2">Label<input className={`${field} mt-1`} maxLength={128} required value={form.label} onChange={(event) => setForm({ ...form, label: event.target.value })} placeholder="Production" /></label>
            <label className="block text-xs font-semibold text-ink-2">API key or token<input className={`${field} mt-1 font-mono`} type="password" autoComplete="new-password" minLength={8} required value={form.secret} onChange={(event) => setForm({ ...form, secret: event.target.value })} placeholder="Secret is write only" /></label>
            {form.provider === "anthropic" && <label className="block text-xs font-semibold text-ink-2">Workspace ID <span className="font-normal text-faint">for multi-workspace keys</span><input className={`${field} mt-1 font-mono`} value={form.workspace_id} onChange={(event) => setForm({ ...form, workspace_id: event.target.value })} pattern="wrkspc_[A-Za-z0-9]+" placeholder="wrkspc_…" /><span className="mt-1.5 block text-[10px] font-normal leading-4 text-muted">Claude Console → Settings → Workspaces → ID.</span></label>}
            <label className="block text-xs font-semibold text-ink-2">Custom endpoint <span className="font-normal text-faint">optional</span><input className={`${field} mt-1`} type="url" value={form.base_url} onChange={(event) => setForm({ ...form, base_url: event.target.value })} placeholder="https://api.example.com/v1" /></label>
            <Button type="submit" className="w-full" disabled={saving || form.secret.length < 8}><LockKeyhole size={14} />{saving ? "Encrypting…" : "Encrypt and store"}</Button>
          </form>
        </CardContent></Card>
        <Card><CardContent className="space-y-3 text-xs text-ink-2"><div className="flex items-start gap-3"><ShieldCheck className="mt-0.5 shrink-0 text-ok" size={17} /><p><b className="block text-ink">AES-256-GCM at rest</b>Every credential gets a random nonce and authenticated encryption bound to its record and provider.</p></div><div className="flex items-start gap-3"><EyeOff className="mt-0.5 shrink-0 text-accent-text" size={17} /><p><b className="block text-ink">Write-only secret</b>The console receives masked metadata only. Secrets never return to the browser or logs.</p></div><div className="flex items-start gap-3"><PlugZap className="mt-0.5 shrink-0 text-warn" size={17} /><p><b className="block text-ink">Audited model test</b>Each check records provider, model, outcome, and latency. Provider response text and credentials are discarded.</p></div></CardContent></Card>
      </div>
    </div>
  </>;
}

function CredentialTestStatus({ result }: { result: VaultCredentialTestResult }) {
  const connected = result.status === "connected";
  const Icon = connected ? CheckCircle2 : CircleX;
  return <div role="status" className={`flex items-start gap-2 rounded-md border p-2 text-[10px] ${connected ? "border-ok-line bg-ok-soft text-ok" : "border-bad-line bg-bad-soft text-bad"}`}><Icon size={14} className="mt-0.5 shrink-0" /><div><b className="block">{connected ? "Connected" : "Test failed"}</b><span>{result.model} · {result.latency_ms} ms</span>{result.error && <span className="mt-0.5 block">{result.error}</span>}</div></div>;
}
