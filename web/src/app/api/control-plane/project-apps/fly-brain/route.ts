import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

export async function GET() {
 try {
  const projectID=process.env.FLY_BRAIN_PROJECT_ID??"ffbde33e9019959880cb364540a92eeb";
  const workspace=await jarvisAPI<{version:number;ideas:{phase?:string;impactScore?:number}[]}>(`/v1/projects/${encodeURIComponent(projectID)}/fly-workspace`);
  const internalURL = (process.env.FLY_BRAIN_INTERNAL_URL ?? "http://127.0.0.1:3200").replace(/\/$/, "");
  const publicURL = (process.env.FLY_BRAIN_PUBLIC_URL ?? "http://127.0.0.1:3200").replace(/\/$/, "");
  const health = await fetch(`${internalURL}/health`, { cache: "no-store", signal: AbortSignal.timeout(2500) }).catch(() => null);
  const metadata=health?.ok?await health.json().catch(()=>null) as {version?:string}|null:null;
  return NextResponse.json({
    id: "fly-brain-neuroai", name: "Fly-Brain NeuroAI", status: health?.ok ? "online" : "unreachable", version: metadata?.version??"unreported",
    public_url: publicURL, project_url: `/projects/${projectID}`,
    description: "Persisted project ideas shared across browsers. Ratings and progress are user-maintained; live neuroscience experiments are not connected.",
    counts: { ideas: workspace.ideas.length, active_experiments: null, roadmap_phases: new Set(workspace.ideas.map(idea=>idea.phase).filter(Boolean)).size, high_impact: workspace.ideas.filter(idea=>(idea.impactScore??0)>=90).length },
    data_source:"persisted_user_ideas",workspace_version:workspace.version,
    generated_at: new Date().toISOString(),
  }, { headers: { "Cache-Control": "no-store" } });
 }catch(error){return NextResponse.json({error:"Fly-Brain saved workspace is unavailable"},{status:error instanceof JarvisAPIError?error.status:503})}
}
