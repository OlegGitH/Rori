"use client";

import { useEffect, useState } from "react";
import { ExternalLink, Share2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { tenancyService, type SharedProject } from "@/services/tenancy";

const words = (value: string) => value.replace(/_/g, " ");
/** Only web links are rendered as links; a project field can never become a script URL. */
const safeLink = (value: string) => /^https?:\/\//i.test(value) ? value : "";

export function SharedProjectsPage() {
  const [items, setItems] = useState<SharedProject[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    tenancyService.sharedProjects().then((list) => { if (active) setItems(list); }).catch((cause: unknown) => { if (active) setError(cause instanceof Error ? cause.message : "Could not load shared projects"); });
    return () => { active = false; };
  }, []);

  return <>
    <PageHeader eyebrow="Overview" title="Shared Projects" description="Projects another organization has chosen to show you. They are read-only: you see their status, not their tasks, code, logs or costs." status={items ? `${items.length} shared` : undefined} />
    {error && <div role="alert" className="mb-4 rounded-md border border-bad-line bg-bad-soft px-4 py-3 text-xs text-bad">{error}</div>}
    {items?.length === 0 && <Card><CardContent className="py-10 text-center text-sm text-muted"><Share2 className="mx-auto mb-2" size={20} />Nothing has been shared with this organization yet.</CardContent></Card>}
    <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      {(items ?? []).map((item) => {
        const link = safeLink(item.application_url);
        return <Card key={item.grant_id}><CardHeader><CardTitle>{item.title}</CardTitle><Badge severity={item.deployment_status === "online" ? "safe" : "inactive"}>{words(item.deployment_status)}</Badge></CardHeader><CardContent>
          {item.description && <p className="mb-3 text-xs text-ink-2">{item.description}</p>}
          <dl className="grid grid-cols-2 gap-2 text-xs"><dt className="text-muted">Stage</dt><dd className="capitalize text-ink">{words(item.development_status)}</dd><dt className="text-muted">Version</dt><dd className="text-ink">{item.version || "—"}</dd><dt className="text-muted">Shared by</dt><dd className="text-ink">{item.source_organization_name}</dd></dl>
          {link && <a href={link} target="_blank" rel="noopener noreferrer" className="mt-3 inline-flex items-center gap-1 text-xs text-accent-text">Open application <ExternalLink size={12} /></a>}
        </CardContent></Card>;
      })}
    </div>
  </>;
}
