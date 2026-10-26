import { redirect } from "next/navigation";
import Link from "next/link";
import { backend, projectID } from "@lab/lib/backend";
import { ResearchBoard } from "@lab/components/research-board";
import type { InvestmentIdea, ResearchProject } from "@lab/types/investment";
import { loadResearchAssignments } from "@lab/services/research-assignments";
export const dynamic = "force-dynamic";
export default async function Home() {
  let data: { project: ResearchProject; ideas: InvestmentIdea[] } | undefined;
  let status = 503;
  try {
    const id = projectID();
    const [project, ideas] = await Promise.all([backend(`/v1/projects/${id}`), backend(`/v1/projects/${id}/investment-ideas`)]);
    status = project.status === 401 || ideas.status === 401 ? 401 : project.status;
    if (project.ok && ideas.ok) data = { project: await project.json(), ideas: (await ideas.json()).items };
  } catch { status = 503; }
  if (status === 401) redirect("/login");
  if (!data) return <main className="login-shell"><h1>Research workspace unavailable</h1><p>Check the Rori backend, project configuration and access. Saved ideas remain in PostgreSQL.</p><Link href="/login">Sign in again</Link></main>;
  const queue = await loadResearchAssignments(backend, data.project.id, data.ideas.map((idea) => idea.id));
  return <ResearchBoard project={data.project} initialIdeas={data.ideas} queue={queue} controlURL={process.env.JARVIS_CONTROL_URL ?? "http://127.0.0.1:3000"} />;
}
