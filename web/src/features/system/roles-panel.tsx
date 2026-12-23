"use client";

import { useEffect, useState } from "react";
import { Check, Minus } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { tenancyService, type PlatformOrganization, type RoleTable } from "@/services/tenancy";

const limit = (used: number, max: number) => (max === 0 ? `${used} (no limit)` : `${used} of ${max}`);

/** What each role can do, read from the same checks the API enforces, plus
 *  this organization's usage against the limits its platform administrator set. */
export function RolesPanel() {
  const [table, setTable] = useState<RoleTable | null>(null);
  const [own, setOwn] = useState<PlatformOrganization | null>(null);

  useEffect(() => {
    let active = true;
    tenancyService.roles().then((value) => { if (active) setTable(value); }).catch(() => undefined);
    tenancyService.ownOrganization().then((value) => { if (active) setOwn(value); }).catch(() => undefined);
    return () => { active = false; };
  }, []);

  if (!table) return null;
  const mark = (allowed: boolean, label: string) => allowed ? <Check size={14} className="mx-auto text-ok" aria-label={`${label}: allowed`} /> : <Minus size={14} className="mx-auto text-muted" aria-label={`${label}: not allowed`} />;
  return <Card className="mb-4"><CardHeader><CardTitle>Roles in {own?.name ?? "this organization"}</CardTitle>{own && <span className="text-xs text-muted">Users {limit(own.users, own.max_users)} · Projects {limit(own.projects, own.max_projects)}</span>}</CardHeader><CardContent>
    <ul className="mb-4 grid gap-2 text-xs md:grid-cols-3">{table.roles.map((role) => <li key={role.id} className="rounded-md border border-line bg-surface-2 p-3"><b className="block text-ink">{role.label}</b><span className="text-muted">{role.description}</span></li>)}</ul>
    <div className="overflow-x-auto"><table className="w-full min-w-[480px] text-xs"><thead className="text-[10px] uppercase tracking-wide text-muted"><tr><th className="py-2 text-left">Can they…</th>{table.roles.map((role) => <th key={role.id} className="w-24">{role.label}</th>)}</tr></thead><tbody>
      {table.capabilities.map((row) => <tr key={row.id} className="border-t border-line"><td className="py-2 text-ink">{row.label}</td><td>{mark(row.admin, `${row.label} for administrators`)}</td><td>{mark(row.operator, `${row.label} for operators`)}</td><td>{mark(row.viewer, `${row.label} for viewers`)}</td></tr>)}
    </tbody></table></div>
    <p className="mt-3 text-[11px] text-muted">Roles are fixed on purpose: one rule set, enforced by the API, not a second permission editor that could disagree with it.</p>
  </CardContent></Card>;
}
