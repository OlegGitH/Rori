import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

interface ProjectApplicationOverview {
  dataset: string;
  generated_at: string;
  last_analysis: string;
  next_analysis: string | null;
  counts: Record<string, number>;
  domains: unknown[];
  latest_report: { id: string; ref: string; title: string; week_ending: string; executive_summary: string; published_at: string };
}

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

export async function GET() {
  const internalURL = (process.env.RADAR_APP_INTERNAL_URL ?? "http://127.0.0.1:3100").replace(/\/$/, "");
  const publicURL = (process.env.RADAR_APP_PUBLIC_URL ?? "http://127.0.0.1:3100").replace(/\/$/, "");
  try {
    const [overview, health] = await Promise.all([
      jarvisAPI<ProjectApplicationOverview>("/v1/radar?period=7d"),
      fetch(`${internalURL}/api/health`, { cache: "no-store", signal: AbortSignal.timeout(2500) })
        .then(async (response) => response.ok ? response.json() as Promise<{ status: string; version: string }> : null)
        .catch(() => null),
    ]);
    return NextResponse.json({
      id: "world-future-radar",
      name: "World Future Radar",
      status: health?.status === "ok" ? "online" : "unreachable",
      version: health?.version ?? "0.1.0",
      public_url: `${publicURL}/radar`,
      report_url: `${publicURL}/reports/weekly/latest`,
      dataset: overview.dataset,
      generated_at: overview.generated_at,
      last_analysis: overview.last_analysis,
      next_analysis: overview.next_analysis,
      counts: { ...overview.counts, domains: overview.domains.length },
      latest_report: overview.latest_report,
    }, { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const status = error instanceof JarvisAPIError ? error.status : 503;
    return NextResponse.json({ error: error instanceof Error ? error.message : "Project application unavailable" }, { status });
  }
}
