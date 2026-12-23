"use client";

import { useState } from "react";
import { Building2 } from "lucide-react";
import type { AuthUser } from "@/lib/auth";

export function OrganizationSwitcher({ user, label = "Active organization", className = "" }: { user: AuthUser; label?: string; className?: string }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const memberships = user.memberships ?? [];
  if (memberships.length < 2) return null;
  const change = async (id: string) => {
    const membership = memberships.find((item) => item.organization_id === id);
    if (!membership?.organization.external_id || busy) return;
    setBusy(true); setError("");
    try {
      const response = await fetch("/api/auth/switch-organization", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ organizationId: membership.organization.external_id }) });
      if (!response.ok) throw Error("Organization switch failed. Your active organization has not changed.");
      window.location.reload();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Organization switch failed"); setBusy(false); }
  };
  return <div className={className}><label className="flex min-h-11 min-w-0 items-center gap-2 rounded-lg border border-line-strong bg-surface px-2 text-xs text-ink-2"><Building2 size={16} className="shrink-0" /><select aria-label={label} disabled={busy} value={user.organization_id} onChange={(event) => void change(event.target.value)} className="min-w-0 max-w-full flex-1 bg-transparent py-2 text-sm font-semibold outline-none">{memberships.map((membership) => <option key={membership.organization_id} value={membership.organization_id} disabled={!membership.organization.external_id}>{membership.organization.name}</option>)}</select></label>{error && <p role="alert" className="mt-2 text-xs text-bad">{error}</p>}</div>;
}
