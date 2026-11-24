"use client";
import { useState } from "react";
import { Check, Lock, Shield, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Badge, severityForRisk } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useControlPlane } from "@/hooks/use-control-plane";

export function ApprovalsPage() {
  const { snapshot, actOnApproval } = useControlPlane();
  const [busy, setBusy] = useState("");
  const approvals = snapshot.approvals;
  const decide = async (id: string, action: "approve" | "deny") => {
    setBusy(id);
    try { await actOnApproval(id, action); } finally { setBusy(""); }
  };
  return <><PageHeader eyebrow="Governance" title="Human Approval Center" description="Bind elevated authority to an exact action, target, and immutable proposal before work can execute." status={`${approvals.length} pending`} />{approvals.length === 0 && <Card><CardContent className="py-12 text-center"><Lock className="mx-auto mb-3 text-faint" /><b className="text-sm">No pending approval requests</b><p className="mx-auto mt-2 max-w-lg text-xs leading-5 text-muted">Commands that request device execution will appear here. Approval creates the durable job from the exact saved payload; denial leaves no executable job.</p></CardContent></Card>}<ApprovalGate /><div className="space-y-3">{approvals.map((a) => <Card key={a.id}><CardContent><div className="grid gap-5 xl:grid-cols-[1.2fr_1fr_auto]"><div><div className="flex items-center gap-2"><Badge severity={severityForRisk(a.risk)}>Risk {a.risk}</Badge><span className="font-mono text-[9px] text-faint">{a.id}</span></div><h2 className="mt-2 text-base font-semibold">{a.action}</h2><p className="mt-1 text-xs text-muted">{a.agent} · {a.mission}</p><p className="mt-3 text-xs leading-5 text-ink-2">{a.reason}</p></div><div className="grid grid-cols-2 gap-x-6 gap-y-3 text-[10px]">{[["Target system", a.target], ["Policy", a.policy || "—"], ["Blast radius", a.blastRadius], ["Sensitivity", a.sensitivity], ["Expected impact", a.impact], ["Reversible", a.reversible ? "Yes" : "No"], ["Proposal hash", a.proposalHash ? `${a.proposalHash.slice(0, 16)}…` : "—"], ["Evidence", `${a.evidence} records`]].map(([k, v]) => <div key={k}><span className="block text-faint">{k}</span><b className={k === "Proposal hash" ? "font-mono" : ""}>{v}</b></div>)}</div><div className="flex min-w-44 flex-col gap-2"><Button disabled={busy === a.id} onClick={() => void decide(a.recordId || a.id, "approve")}><Check size={13} />{busy === a.id ? "Applying…" : "Approve once"}</Button><Button variant="danger" disabled={busy === a.id} onClick={() => void decide(a.recordId || a.id, "deny")}><X size={13} />Deny</Button></div></div></CardContent></Card>)}</div></>;
}

const gateSteps = ["Validate the typed action and payload", "Resolve the active device identity", "Check the granted capability", "Save an immutable proposal and audit event", "Wait for an authenticated decision", "Create the job from the saved proposal", "Dispatch durable work"];

/** The one enforced command policy, formerly its own Policies page. */
function ApprovalGate() {
  return <details className="mb-4 rounded-lg border border-line bg-surface px-4 py-3 text-xs text-ink-2">
    <summary className="flex cursor-pointer items-center gap-2 font-semibold text-ink"><Shield size={14} className="text-ok" />How the approval gate works<Badge className="ml-auto" severity="safe">Enforced</Badge></summary>
    <p className="mt-3 max-w-3xl leading-5">Every <code>command.run</code> submission is saved as an immutable proposal bound by its SHA-256 hash. No device job exists until an authenticated operator approves it, and direct repository submissions are refused with <code>human approval required</code>, so no caller can bypass the gate.</p>
    <ol className="mt-3 grid gap-1.5 sm:grid-cols-2 xl:grid-cols-4">{gateSteps.map((step, index) => <li key={step} className="flex items-center gap-2 rounded border border-line bg-surface-2 px-2.5 py-2 text-[11px]"><span className="grid size-5 shrink-0 place-items-center rounded-full bg-canvas text-[10px] font-bold text-ink">{index + 1}</span>{step}</li>)}</ol>
  </details>;
}
