"use client";
import { useState } from "react";
import { Bot, Check, ChevronRight, Lock, Shield, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge, severityForRisk } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useControlPlane } from "@/hooks/use-control-plane";

export function PassportsPage() { const { snapshot } = useControlPlane(); const agents = snapshot.agents; return <><PageHeader eyebrow="Governance" title="Agent Passport Registry" description="Cryptographically bound identity, ownership, runtime, capabilities, and attestation for every agent." status="Backend records" /><div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">{agents.map((a) => <Card key={a.id}><CardContent><div className="flex items-start gap-3"><span className="grid size-10 place-items-center rounded-lg bg-canvas text-white"><Bot size={18} /></span><div><b>{a.name}</b><small className="block font-mono text-[9px] text-faint">{a.id}</small></div><Badge className="ml-auto" severity={a.attestation === "Verified" ? "safe" : "critical"}>{a.attestation}</Badge></div><div className="my-4 grid grid-cols-2 gap-3 text-[10px]">{[["Owner", a.owner], ["Model", a.model], ["Runtime", a.runtime], ["Risk class", a.risk > 70 ? "High" : a.risk > 35 ? "Medium" : "Low"], ["Delegation", a.authority], ["Reputation", `${a.trust}/100`]].map(([k, v]) => <div key={k}><span className="block text-faint">{k}</span><b>{v}</b></div>)}</div><div className="flex items-center gap-2 border-t pt-3 text-[9px] text-muted"><Shield size={12} className="text-ok" />Derived from durable execution identity<ChevronRight className="ml-auto" size={13} /></div></CardContent></Card>)}</div></>; }

export function ApprovalsPage() {
  const { snapshot, actOnApproval } = useControlPlane();
  const [busy, setBusy] = useState("");
  const approvals = snapshot.approvals;
  const decide = async (id: string, action: "approve" | "deny") => {
    setBusy(id);
    try { await actOnApproval(id, action); } finally { setBusy(""); }
  };
  return <><PageHeader eyebrow="Governance" title="Human Approval Center" description="Bind elevated authority to an exact action, target, and immutable proposal before work can execute." status={`${approvals.length} pending`} />{approvals.length === 0 && <Card><CardContent className="py-12 text-center"><Lock className="mx-auto mb-3 text-faint" /><b className="text-sm">No pending approval requests</b><p className="mx-auto mt-2 max-w-lg text-xs leading-5 text-muted">Commands that request device execution will appear here. Approval creates the durable job from the exact saved payload; denial leaves no executable job.</p></CardContent></Card>}<div className="space-y-3">{approvals.map((a) => <Card key={a.id}><CardContent><div className="grid gap-5 xl:grid-cols-[1.2fr_1fr_auto]"><div><div className="flex items-center gap-2"><Badge severity={severityForRisk(a.risk)}>Risk {a.risk}</Badge><span className="font-mono text-[9px] text-faint">{a.id}</span></div><h2 className="mt-2 text-base font-semibold">{a.action}</h2><p className="mt-1 text-xs text-muted">{a.agent} · {a.mission}</p><p className="mt-3 text-xs leading-5 text-ink-2">{a.reason}</p></div><div className="grid grid-cols-2 gap-x-6 gap-y-3 text-[10px]">{[["Target system", a.target], ["Policy", a.policy || "—"], ["Blast radius", a.blastRadius], ["Sensitivity", a.sensitivity], ["Expected impact", a.impact], ["Reversible", a.reversible ? "Yes" : "No"], ["Proposal hash", a.proposalHash ? `${a.proposalHash.slice(0, 16)}…` : "—"], ["Evidence", `${a.evidence} records`]].map(([k, v]) => <div key={k}><span className="block text-faint">{k}</span><b className={k === "Proposal hash" ? "font-mono" : ""}>{v}</b></div>)}</div><div className="flex min-w-44 flex-col gap-2"><Button disabled={busy === a.id} onClick={() => void decide(a.recordId || a.id, "approve")}><Check size={13} />{busy === a.id ? "Applying…" : "Approve once"}</Button><Button variant="danger" disabled={busy === a.id} onClick={() => void decide(a.recordId || a.id, "deny")}><X size={13} />Deny</Button></div></div></CardContent></Card>)}</div></>;
}

export function PoliciesPage() {
  return <><PageHeader eyebrow="Governance" title="Policy Enforcement" description="Code-backed controls evaluated before an agent action can become executable work." status="1 enforced" />
    <div className="grid gap-4 xl:grid-cols-[1.2fr_.8fr]">
      <Card><CardHeader><div><CardTitle>POL-DEVICE-COMMAND-01</CardTitle><p className="mt-1 text-[10px] text-muted">Device command execution</p></div><Badge severity="safe">Enforced</Badge></CardHeader><CardContent>
        <div className="rounded-lg border border-ok-line bg-ok-soft p-4"><div className="flex items-center gap-2 text-xs font-semibold text-ok"><Shield size={15} />Explicit human approval required</div><p className="mt-2 text-[10px] leading-5 text-ok">Every <code>command.run</code> submission is saved as an immutable approval proposal. No device job exists until an authenticated operator approves the proposal.</p></div>
        <div className="mt-4 grid gap-3 sm:grid-cols-2">{[["Subject", "Registered device identity"], ["Action", "command.run"], ["Decision", "Approval required"], ["Risk score", "72 / elevated"], ["Binding", "SHA-256 proposal hash"], ["Enforcement point", "Transactional repository"]].map(([key, value]) => <div key={key} className="rounded border p-3 text-[10px]"><span className="block uppercase text-faint">{key}</span><b className="mt-1 block">{value}</b></div>)}</div>
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Evaluation path</CardTitle><Badge severity="info">Fail closed</Badge></CardHeader><CardContent><div className="space-y-2">{["Validate typed action and payload", "Resolve active device identity", "Verify granted capability", "Persist immutable proposal + audit event", "Wait for authenticated decision", "Create job atomically from saved proposal", "Dispatch durable work"].map((step, index) => <div key={step} className="flex items-center gap-3 rounded border bg-surface-2 p-3 text-[10px]"><span className="grid size-6 shrink-0 place-items-center rounded-full bg-canvas font-bold text-white">{index + 1}</span>{step}</div>)}</div><p className="mt-4 text-[10px] leading-4 text-muted">Direct repository submission of <code>command.run</code> returns <code>human approval required</code>, so API and future internal callers cannot bypass the gate.</p></CardContent></Card>
    </div>
  </>;
}
