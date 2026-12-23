"use client";

import Link from "next/link";
import { useState } from "react";
import { ClipboardCheck, Save } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { platform } from "@/services/platform";
import type { WorkingRulesInput } from "@/types/platform";
import { label, textArea, Loading, Notice, Toggle, useAction, useResource, when } from "./shared";

async function loadRole() {
  const response = await fetch("/api/auth/me", { cache: "no-store" });
  if (!response.ok) throw new Error("Unable to verify your settings permissions.");
  return (await response.json()).role as string;
}

export const releaseRulesTemplate = "Keep each project a separate application. After delivering a batch of changes, update the version and changelog, run relevant tests, and redeploy to the authorized target. Report the deployed version, website, logs and test evidence. If a check fails or deployment is blocked, show the blocker; never claim a successful release. Preserve project context so another worker can continue.";

export function WorkingRulesPanel() {
  const resource = useResource(platform.workingRules, 0);
  const role = useResource(loadRole, 0);
  const action = useAction();
  const [draft, setDraft] = useState<WorkingRulesInput | null>(null);
  const saved = resource.data;
  const editing = draft !== null;
  const canEdit = role.data === "admin";
  const start = () => saved && setDraft({ ...saved.content, base_version: saved.version, operation_key: crypto.randomUUID() });
  const patch = (values: Partial<WorkingRulesInput>) => draft && setDraft({ ...draft, ...values });
  return <Card className="mb-4" id="working-rules"><CardHeader><CardTitle><span className="flex items-center gap-2"><ClipboardCheck size={16} />Rori working rules</span></CardTitle><Link href="/docs/web-console#working-rules" className="text-xs font-semibold text-accent-text hover:underline">How rules work</Link></CardHeader><CardContent>
    <p className="mb-3 text-sm text-ink-2">Set standing instructions for all projects in this organization. New Rori runs and Alien Agent claims receive a saved revision; project-specific restrictions still apply.</p>
    <Notice error={resource.error || role.error || action.error} notice={action.notice} />
    {!saved ? <Loading label="Loading working rules" /> : <>
      <p className="mb-3 text-xs text-muted">{saved.version ? `Revision ${saved.version} · ${when(saved.created_at)} · ${saved.actor}` : "No organization-wide rules saved yet."}</p>
      {editing ? <form className="grid gap-3" onSubmit={(event) => { event.preventDefault(); void action.run("save-working-rules", async () => { const next = await platform.saveWorkingRules(draft); resource.setData(next); setDraft(null); }, "Working rules saved. New runs and new Alien claims will receive this revision."); }}>
        <label className={label}>Standing instructions<textarea className={textArea} maxLength={12000} value={draft.rules} disabled={!!action.busy} onChange={(event) => patch({ rules: event.target.value })} placeholder="For example: preserve project boundaries, run tests and cite saved results." /></label>
        <Toggle checked={draft.bump_version} disabled={!!action.busy} onChange={(checked) => patch({ bump_version: checked })} label="Require a version bump for delivered changes" description="Patch for fixes, minor for compatible features, major for breaking changes. One bump per release batch; none for read-only work or duplicate retries." />
        <Toggle checked={draft.verify_deployment} disabled={!!action.busy} onChange={(checked) => patch({ verify_deployment: checked })} label="Require verified redeployment after changes" description="Check the deployed version, health and relevant smoke tests. Report pending, blocked or failed deployment honestly." />
        <p className="text-xs text-muted">These are agent instructions, not a deployment executor or an authority grant. A configured target and required approvals are still necessary. Saving preserves earlier revisions and rejects conflicting edits.</p>
        <div className="flex flex-wrap gap-2"><Button type="button" variant="outline" disabled={!!action.busy} onClick={() => patch({ rules: releaseRulesTemplate, bump_version: true, verify_deployment: true })}>Use release checklist</Button><Button type="submit" disabled={!!action.busy}><Save size={13} />Save working rules</Button><Button type="button" variant="ghost" disabled={!!action.busy} onClick={() => { setDraft(null); void resource.reload(); }}>Cancel / reload</Button></div>
      </form> : <>
        {saved.content.rules && <p className="mb-3 whitespace-pre-wrap text-sm text-ink">{saved.content.rules}</p>}
        <ul className="mb-3 space-y-1 text-xs text-ink-2"><li>Version bump: {saved.content.bump_version ? "Required in agent instructions" : "Not configured"}</li><li>Verified redeployment: {saved.content.verify_deployment ? "Required in agent instructions" : "Not configured"}</li></ul>
        {canEdit ? <Button variant="outline" onClick={start}>{saved.version ? "Edit working rules" : "Set working rules"}</Button> : <p className="text-xs text-muted">An organization administrator can edit these rules.</p>}
      </>}
    </>}
  </CardContent></Card>;
}
