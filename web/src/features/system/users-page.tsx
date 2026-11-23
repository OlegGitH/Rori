"use client";

import { FormEvent, useEffect, useState } from "react";
import { Check, Copy, KeyRound, ShieldCheck, Trash2, UserPlus, Users } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { userAccessService } from "@/services/users";
import { RolesPanel } from "./roles-panel";
import type { AuthUser, IssuedUserToken, UserToken } from "@/types/auth";

const field = "h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm outline-none focus:border-accent focus:ring-2 focus:ring-accent/30";
const empty = { name: "", email: "", role: "viewer" as AuthUser["role"] };

function when(value: string | null) {
  return value ? new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)) : "Never";
}

export function UsersPage() {
  const [users, setUsers] = useState<AuthUser[]>([]);
  const [form, setForm] = useState(empty);
  const [selected, setSelected] = useState<string | null>(null);
  const [tokens, setTokens] = useState<UserToken[]>([]);
  const [issued, setIssued] = useState<IssuedUserToken | null>(null);
  const [tokenName, setTokenName] = useState("Browser access");
  const [expiryDays, setExpiryDays] = useState("90");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let active = true;
    userAccessService.list().then((items) => { if (active) setUsers(items); }).catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : "Could not load users"); });
    return () => { active = false; };
  }, []);

  async function create(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError("");
    try { const user = await userAccessService.create(form); setUsers((current) => [...current, user]); setForm(empty); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not create user"); }
    finally { setBusy(false); }
  }

  async function update(user: AuthUser, input: Partial<Pick<AuthUser, "role" | "status">>) {
    setBusy(true); setError("");
    try { const changed = await userAccessService.update(user.id, input); setUsers((current) => current.map((item) => item.id === changed.id ? changed : item)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not update user"); }
    finally { setBusy(false); }
  }

  async function manage(user: AuthUser) {
    setSelected(user.id); setIssued(null); setError("");
    try { setTokens(await userAccessService.tokens(user.id)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load tokens"); }
  }

  async function issue(event: FormEvent) {
    event.preventDefault();
    if (!selected) return;
    setBusy(true); setError(""); setIssued(null);
    try {
      const days = Number(expiryDays);
      const expires_at = days > 0 ? new Date(Date.now() + days * 86_400_000).toISOString() : undefined;
      const created = await userAccessService.issue(selected, { name: tokenName, expires_at });
      setIssued(created); setTokens((current) => [created, ...current]);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not issue token"); }
    finally { setBusy(false); }
  }

  async function revoke(token: UserToken) {
    setBusy(true); setError("");
    try { await userAccessService.revoke(token.id); setTokens((current) => current.map((item) => item.id === token.id ? { ...item, revoked_at: new Date().toISOString() } : item)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not revoke token"); }
    finally { setBusy(false); }
  }

  return <>
    <PageHeader eyebrow="System" title="Users & Access" description="Create individual identities, assign control-plane roles, and issue revocable personal access tokens." status={`${users.length} identities`} />
    <RolesPanel />
    {error && <div className="mb-4 rounded-md border border-bad-line bg-bad-soft px-4 py-3 text-xs text-bad">{error}</div>}
    {issued && <Card className="mb-4 border-warn-line bg-warn-soft"><CardHeader><CardTitle className="flex items-center gap-2 text-warn"><KeyRound size={15} />Copy this token now</CardTitle><Badge severity="warning">Shown once</Badge></CardHeader><CardContent><p className="mb-3 text-xs text-warn">Rori stores only its SHA-256 hash. This secret cannot be recovered after you leave this page.</p><div className="flex gap-2"><code className="min-w-0 flex-1 overflow-x-auto rounded border border-warn-line bg-surface p-3 text-xs">{issued.token}</code><Button variant="outline" onClick={() => void navigator.clipboard.writeText(issued.token).then(() => { setCopied(true); setTimeout(() => setCopied(false), 1500); })}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? "Copied" : "Copy"}</Button></div></CardContent></Card>}
    <div className="grid gap-5 xl:grid-cols-[1.5fr_1fr]">
      <Card><CardHeader><div><CardTitle>Control-plane identities</CardTitle><p className="mt-1 text-[10px] text-muted">Admin manages identities and secrets; operator controls work; viewer has read-only access.</p></div><Users size={18} className="text-accent-text" /></CardHeader><div className="divide-y">{users.map((user) => <div key={user.id} className="grid gap-3 p-4 md:grid-cols-[1fr_130px_130px_auto] md:items-center"><div><div className="flex items-center gap-2"><b className="text-xs text-ink">{user.name}</b><Badge severity={user.status === "active" ? "safe" : "inactive"}>{user.status}</Badge></div><span className="text-[10px] text-muted">{user.email} · <code>{user.id}</code></span></div><select aria-label={`${user.name} role`} disabled={busy || user.id === "owner"} value={user.role} onChange={(event) => void update(user, { role: event.target.value as AuthUser["role"] })} className="h-9 rounded-md border border-line-strong bg-surface px-2 text-xs"><option value="admin">Admin</option><option value="operator">Operator</option><option value="viewer">Viewer</option></select><select aria-label={`${user.name} status`} disabled={busy || user.id === "owner"} value={user.status} onChange={(event) => void update(user, { status: event.target.value as AuthUser["status"] })} className="h-9 rounded-md border border-line-strong bg-surface px-2 text-xs"><option value="active">Active</option><option value="suspended">Suspended</option></select><Button variant={selected === user.id ? "secondary" : "outline"} onClick={() => void manage(user)}><KeyRound size={13} />Tokens</Button></div>)}</div></Card>
      <div className="space-y-5"><Card><CardHeader><CardTitle className="flex items-center gap-2"><UserPlus size={15} />Add user</CardTitle></CardHeader><CardContent><form onSubmit={create} className="space-y-3"><input className={field} required maxLength={128} placeholder="Full name" value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} /><input className={field} required type="email" maxLength={320} placeholder="name@company.com" value={form.email} onChange={(event) => setForm({ ...form, email: event.target.value })} /><select className={field} value={form.role} onChange={(event) => setForm({ ...form, role: event.target.value as AuthUser["role"] })}><option value="viewer">Viewer · read only</option><option value="operator">Operator · control work</option><option value="admin">Admin · manage security</option></select><Button type="submit" disabled={busy} className="w-full"><ShieldCheck size={14} />Create identity</Button></form></CardContent></Card>
        {selected && <Card><CardHeader><CardTitle>Personal tokens</CardTitle><Badge severity="info">{tokens.filter((token) => !token.revoked_at).length} active</Badge></CardHeader><CardContent><form onSubmit={issue} className="grid gap-2 sm:grid-cols-[1fr_90px_auto]"><input className={field} required maxLength={128} value={tokenName} onChange={(event) => setTokenName(event.target.value)} placeholder="Token name" /><select className={field} value={expiryDays} onChange={(event) => setExpiryDays(event.target.value)}><option value="30">30 days</option><option value="90">90 days</option><option value="365">1 year</option><option value="0">No expiry</option></select><Button type="submit" disabled={busy}><KeyRound size={13} />Issue</Button></form><div className="mt-4 space-y-2">{tokens.length === 0 && <p className="text-xs text-muted">No personal tokens issued.</p>}{tokens.map((token) => <div key={token.id} className="flex items-center gap-2 rounded-md border border-line p-3"><div className="min-w-0 flex-1"><b className="block truncate text-xs">{token.name}</b><span className="text-[9px] text-muted">Last used: {when(token.last_used_at)} · Expires: {when(token.expires_at)}</span></div>{token.revoked_at ? <Badge severity="inactive">Revoked</Badge> : <Button variant="ghost" disabled={busy} onClick={() => void revoke(token)} aria-label={`Revoke ${token.name}`}><Trash2 size={13} /></Button>}</div>)}</div></CardContent></Card>}
      </div>
    </div>
  </>;
}
