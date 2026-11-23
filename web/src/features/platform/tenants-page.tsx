"use client";

import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { Building2, Check, Copy, KeyRound, Share2, ShieldCheck, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { tenancyService, type IssuedOnboardingToken, type PlatformAdmin, type PlatformOrganization, type ProjectChoice, type ProjectGrant } from "@/services/tenancy";

const field = "h-10 w-full rounded-md border border-line-strong bg-surface px-3 text-sm outline-none focus:border-accent focus:ring-2 focus:ring-accent/30";
const blank = { name: "", slug: "", admin_name: "", admin_email: "", max_users: "0", max_projects: "0" };

const limit = (value: number) => (value === 0 ? "unlimited" : String(value));
const slugOf = (name: string) => name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 63);
const message = (cause: unknown, fallback: string) => (cause instanceof Error ? cause.message : fallback);

export function TenantsPage() {
  const [organizations, setOrganizations] = useState<PlatformOrganization[]>([]);
  const [grants, setGrants] = useState<ProjectGrant[]>([]);
  const [admins, setAdmins] = useState<PlatformAdmin[]>([]);
  const [form, setForm] = useState(blank);
  const [slugTouched, setSlugTouched] = useState(false);
  const [issued, setIssued] = useState<{ label: string; token: IssuedOnboardingToken } | null>(null);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  const [edit, setEdit] = useState({ name: "", max_users: "0", max_projects: "0", reason: "", email: "" });
  const [share, setShare] = useState({ source: "", project: "", target: "", note: "" });
  const [choices, setChoices] = useState<ProjectChoice[]>([]);
  const [adminEmail, setAdminEmail] = useState("");

  const reload = useCallback(async () => {
    const [orgs, granted, people] = await Promise.all([tenancyService.organizations(), tenancyService.grants(), tenancyService.admins()]);
    setOrganizations(orgs); setGrants(granted); setAdmins(people);
  }, []);

  useEffect(() => {
    let active = true;
    Promise.all([tenancyService.organizations(), tenancyService.grants(), tenancyService.admins()])
      .then(([orgs, granted, people]) => { if (active) { setOrganizations(orgs); setGrants(granted); setAdmins(people); } })
      .catch((cause: unknown) => { if (active) setError(message(cause, "Could not load tenants")); });
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (!share.source) return;
    let active = true;
    tenancyService.projects(share.source).then((items) => { if (active) setChoices(items); }).catch((cause: unknown) => { if (active) { setChoices([]); setError(message(cause, "Could not load projects")); } });
    return () => { active = false; };
  }, [share.source]);

  async function run(work: () => Promise<void>, fallback: string) {
    setBusy(true); setError(""); setNotice("");
    try { await work(); } catch (cause) { setError(message(cause, fallback)); } finally { setBusy(false); }
  }

  const activeOrganizations = useMemo(() => organizations.filter((item) => item.status === "active"), [organizations]);
  const activeGrants = grants.filter((grant) => !grant.revoked_at);

  function create(event: FormEvent) {
    event.preventDefault();
    void run(async () => {
      const created = await tenancyService.createOrganization({ ...form, max_users: Number(form.max_users) || 0, max_projects: Number(form.max_projects) || 0 });
      setForm(blank); setSlugTouched(false);
      if (created.token) setIssued({ label: `First administrator of ${created.organization.name}`, token: created.token });
      setNotice(created.token_error ?? `${created.organization.name} was created.`);
      await reload();
    }, "Could not create the organization");
  }

  function startEdit(item: PlatformOrganization) {
    setEditing(editing === item.id ? null : item.id);
    setEdit({ name: item.name, max_users: String(item.max_users), max_projects: String(item.max_projects), reason: item.status_reason, email: "" });
  }

  function save(item: PlatformOrganization) {
    void run(async () => {
      await tenancyService.updateOrganization(item.id, { name: edit.name, max_users: Number(edit.max_users) || 0, max_projects: Number(edit.max_projects) || 0 });
      setNotice(`Saved ${edit.name}.`); setEditing(null); await reload();
    }, "Could not save the organization");
  }

  function setStatus(item: PlatformOrganization, status: "active" | "suspended") {
    void run(async () => {
      await tenancyService.updateOrganization(item.id, status === "suspended" ? { status, reason: edit.reason } : { status });
      setNotice(status === "suspended" ? `${item.name} is suspended; its people are signed out of the API.` : `${item.name} is active again.`);
      await reload();
    }, "Could not change the status");
  }

  function reissue(item: PlatformOrganization) {
    void run(async () => {
      const token = await tenancyService.onboardingToken(item.id, edit.email);
      setIssued({ label: `Administrator of ${item.name}`, token });
    }, "Could not issue a token");
  }

  function grant(event: FormEvent) {
    event.preventDefault();
    void run(async () => {
      await tenancyService.grant({ project_id: share.project, source_organization_id: share.source, target_organization_id: share.target, note: share.note });
      setShare({ source: share.source, project: "", target: "", note: "" });
      setNotice("The project is now visible to that organization, read-only."); await reload();
    }, "Could not share the project");
  }

  const copy = (value: string) => void navigator.clipboard.writeText(value).then(() => { setCopied(true); setTimeout(() => setCopied(false), 1500); });

  return <>
    <PageHeader eyebrow="System" title="Tenants" description="Create organizations, set their limits, suspend them, and decide which projects each one can see. Only platform administrators can open this page." status={`${activeOrganizations.length} active of ${organizations.length}`} />
    {error && <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-4 py-3 text-xs text-bad">{error}</div>}
    {notice && <div role="status" className="mb-4 rounded-md border border-ok-line bg-ok-soft px-4 py-3 text-xs text-ok">{notice}</div>}
    {issued && <Card className="mb-4 border-warn-line bg-warn-soft"><CardHeader><CardTitle className="flex items-center gap-2 text-warn"><KeyRound size={15} />Copy this token now: {issued.label}</CardTitle><Badge severity="warning">Shown once</Badge></CardHeader><CardContent>
      <p className="mb-3 text-xs text-warn">Send it to that person over a private channel. They paste it on the sign-in page. Rori stores only its hash and it expires in 7 days.</p>
      <div className="flex gap-2"><code className="min-w-0 flex-1 overflow-x-auto rounded border border-warn-line bg-surface p-3 text-xs">{issued.token.token}</code><Button variant="outline" onClick={() => copy(issued.token.token)}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? "Copied" : "Copy"}</Button><Button variant="ghost" onClick={() => setIssued(null)}>Dismiss</Button></div>
    </CardContent></Card>}

    <div className="grid gap-4 xl:grid-cols-[2fr_1fr]">
      <Card><CardHeader><CardTitle className="flex items-center gap-2"><Building2 size={15} />Organizations</CardTitle></CardHeader><CardContent className="overflow-x-auto">
        <table className="w-full min-w-[560px] text-left text-xs"><thead className="text-[10px] uppercase tracking-wide text-muted"><tr><th className="py-2">Organization</th><th>Status</th><th>Users</th><th>Projects</th><th /></tr></thead><tbody>
          {organizations.map((item) => <tr key={item.id} className="border-t border-line align-top">
            <td className="py-2"><b className="block text-ink">{item.name}</b><span className="text-muted">{item.slug}</span></td>
            <td><Badge severity={item.status === "active" ? "safe" : "critical"}>{item.status}</Badge>{item.status_reason && <span className="mt-1 block text-muted">{item.status_reason}</span>}</td>
            <td>{item.users} / {limit(item.max_users)}</td><td>{item.projects} / {limit(item.max_projects)}</td>
            <td className="text-right"><Button variant="outline" onClick={() => startEdit(item)} aria-expanded={editing === item.id}>{editing === item.id ? "Close" : "Manage"}</Button></td>
          </tr>).concat(organizations.length === 0 ? [<tr key="none"><td colSpan={5} className="py-6 text-center text-muted">No organizations yet.</td></tr>] : [])}
        </tbody></table>
        {organizations.filter((item) => item.id === editing).map((item) => <div key={item.id} className="mt-4 grid gap-3 rounded-md border border-line bg-surface-2 p-4 md:grid-cols-3">
          <label className="text-xs text-muted">Name<input className={field} value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} maxLength={128} /></label>
          <label className="text-xs text-muted">Max users (0 = unlimited)<input className={field} inputMode="numeric" value={edit.max_users} onChange={(e) => setEdit({ ...edit, max_users: e.target.value.replace(/\D/g, "") })} /></label>
          <label className="text-xs text-muted">Max projects (0 = unlimited)<input className={field} inputMode="numeric" value={edit.max_projects} onChange={(e) => setEdit({ ...edit, max_projects: e.target.value.replace(/\D/g, "") })} /></label>
          <div className="md:col-span-3"><Button disabled={busy || !edit.name.trim()} onClick={() => save(item)}>Save changes</Button><span className="ml-3 text-[11px] text-muted">Lowering a limit never removes anyone; it only blocks new users or projects.</span></div>
          <label className="text-xs text-muted md:col-span-2">Reason shown when suspending<input className={field} value={edit.reason} onChange={(e) => setEdit({ ...edit, reason: e.target.value })} maxLength={500} /></label>
          <div className="flex items-end">{item.status === "active" ? <Button variant="danger" disabled={busy} onClick={() => setStatus(item, "suspended")}>Suspend organization</Button> : <Button disabled={busy} onClick={() => setStatus(item, "active")}>Reactivate</Button>}</div>
          <label className="text-xs text-muted md:col-span-2">New sign-in token for an administrator (email)<input className={field} type="email" placeholder="admin@their-company.com" value={edit.email} onChange={(e) => setEdit({ ...edit, email: e.target.value })} /></label>
          <div className="flex items-end"><Button variant="secondary" disabled={busy || !edit.email.includes("@")} onClick={() => reissue(item)}><KeyRound size={14} />Issue token</Button></div>
        </div>)}
      </CardContent></Card>

      <Card><CardHeader><CardTitle>New organization</CardTitle></CardHeader><CardContent>
        <form onSubmit={create} className="grid gap-3">
          <label className="text-xs text-muted">Name<input required className={field} value={form.name} maxLength={128} onChange={(e) => setForm({ ...form, name: e.target.value, slug: slugTouched ? form.slug : slugOf(e.target.value) })} /></label>
          <label className="text-xs text-muted">Short name (letters, digits, hyphens)<input required className={field} pattern="[a-z0-9][a-z0-9\-]{1,62}" value={form.slug} onChange={(e) => { setSlugTouched(true); setForm({ ...form, slug: e.target.value.toLowerCase() }); }} /></label>
          <label className="text-xs text-muted">First administrator name<input required className={field} value={form.admin_name} maxLength={128} onChange={(e) => setForm({ ...form, admin_name: e.target.value })} /></label>
          <label className="text-xs text-muted">First administrator email<input required type="email" className={field} value={form.admin_email} onChange={(e) => setForm({ ...form, admin_email: e.target.value })} /></label>
          <div className="grid grid-cols-2 gap-3">
            <label className="text-xs text-muted">Max users<input className={field} inputMode="numeric" value={form.max_users} onChange={(e) => setForm({ ...form, max_users: e.target.value.replace(/\D/g, "") })} /></label>
            <label className="text-xs text-muted">Max projects<input className={field} inputMode="numeric" value={form.max_projects} onChange={(e) => setForm({ ...form, max_projects: e.target.value.replace(/\D/g, "") })} /></label>
          </div>
          <Button type="submit" disabled={busy}>Create organization</Button>
        </form>
      </CardContent></Card>
    </div>

    <Card className="mt-4"><CardHeader><CardTitle className="flex items-center gap-2"><Share2 size={15} />Which project shows on which tenant</CardTitle></CardHeader><CardContent>
      <p className="mb-3 text-xs text-muted">A shared project appears on the other organization&apos;s <b>Shared Projects</b> page as a read-only card: title, status, version and link. They never see its tasks, repository, logs, owner or costs, and cannot change it.</p>
      <form onSubmit={grant} className="grid gap-3 md:grid-cols-4">
        <label className="text-xs text-muted">From organization<select required className={field} value={share.source} onChange={(e) => { setChoices([]); setShare({ ...share, source: e.target.value, project: "", target: "" }); }}><option value="">Choose…</option>{activeOrganizations.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
        <label className="text-xs text-muted">Project<select required className={field} value={share.project} onChange={(e) => setShare({ ...share, project: e.target.value })} disabled={!share.source}><option value="">Choose…</option>{choices.map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}</select></label>
        <label className="text-xs text-muted">Show to organization<select required className={field} value={share.target} onChange={(e) => setShare({ ...share, target: e.target.value })} disabled={!share.source}><option value="">Choose…</option>{activeOrganizations.filter((item) => item.id !== share.source).map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
        <label className="text-xs text-muted">Note (optional)<input className={field} value={share.note} maxLength={500} onChange={(e) => setShare({ ...share, note: e.target.value })} /></label>
        <div className="md:col-span-4"><Button type="submit" disabled={busy || !share.project || !share.target}>Share project</Button></div>
      </form>
      <div className="mt-4 overflow-x-auto"><table className="w-full min-w-[560px] text-left text-xs"><thead className="text-[10px] uppercase tracking-wide text-muted"><tr><th className="py-2">Project</th><th>From</th><th>Shown to</th><th>Since</th><th /></tr></thead><tbody>
        {activeGrants.map((item) => <tr key={item.id} className="border-t border-line"><td className="py-2 text-ink">{item.project_title}{item.note && <span className="block text-muted">{item.note}</span>}</td><td>{item.source_organization_name}</td><td>{item.target_organization_name}</td><td>{new Date(item.created_at).toLocaleDateString()}</td>
          <td className="text-right"><Button variant="outline" disabled={busy} aria-label={`Stop showing ${item.project_title} to ${item.target_organization_name}`} onClick={() => void run(async () => { await tenancyService.revokeGrant(item.id); setNotice("That organization can no longer see the project."); await reload(); }, "Could not stop sharing")}><Trash2 size={13} />Stop sharing</Button></td></tr>)}
        {activeGrants.length === 0 && <tr><td colSpan={5} className="py-6 text-center text-muted">No project is shared between organizations.</td></tr>}
      </tbody></table></div>
    </CardContent></Card>

    <Card className="mt-4"><CardHeader><CardTitle className="flex items-center gap-2"><ShieldCheck size={15} />Platform administrators</CardTitle></CardHeader><CardContent>
      <p className="mb-3 text-xs text-muted">These people can open this page and manage every organization. This is separate from being an administrator of one organization. The person must already have an account.</p>
      <ul className="mb-4 divide-y divide-line text-xs">{admins.map((item) => <li key={item.user_id} className="flex items-center justify-between gap-3 py-2"><span><b className="text-ink">{item.name}</b> <span className="text-muted">{item.email} · added by {item.granted_by}</span></span>
        <Button variant="outline" disabled={busy || admins.length < 2} title={admins.length < 2 ? "At least one platform administrator must remain" : undefined} aria-label={`Remove ${item.name} as platform administrator`} onClick={() => void run(async () => { await tenancyService.removeAdmin(item.user_id); setNotice(`${item.name} is no longer a platform administrator.`); await reload(); }, "Could not remove the administrator")}>Remove</Button></li>)}</ul>
      <form className="flex flex-wrap gap-2" onSubmit={(event) => { event.preventDefault(); void run(async () => { await tenancyService.addAdmin(adminEmail); setAdminEmail(""); setNotice("Added."); await reload(); }, "Could not add the administrator"); }}>
        <input required type="email" aria-label="Email of an existing user" placeholder="person@company.com" className={`${field} max-w-xs`} value={adminEmail} onChange={(e) => setAdminEmail(e.target.value)} /><Button type="submit" disabled={busy}>Add platform administrator</Button>
      </form>
    </CardContent></Card>
  </>;
}
