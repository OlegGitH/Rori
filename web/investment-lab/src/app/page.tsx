import { cookies } from "next/headers";
import { websiteRequiresAuth } from "../../../shared/project-site-access";
import { PublicInvestmentWebsite } from "@lab/components/public-website";
import { LAB_COOKIE,apiOrigin } from "@lab/lib/backend";
import { redirect } from "next/navigation";
import Link from "next/link";
import { backend, projectID } from "@lab/lib/backend";
import { MarketWorkspace } from "@lab/components/market-workspace";
import type { MarketWorkspace as Workspace } from "@lab/types/market";
import type { ResearchProject } from "@lab/types/investment";
export const dynamic = "force-dynamic";
export default async function Home() {
 if(!(await cookies()).has(LAB_COOKIE)){
  let required=true,unavailable=false;
  try { required=await websiteRequiresAuth(apiOrigin(),projectID()); }catch{unavailable=true}
  if(unavailable)return <main className="login-shell"><h1>Website access unavailable</h1><p>Try again when the Rori backend is available.</p></main>;
  if(!required)return <PublicInvestmentWebsite/>;
  redirect("/login");
 }
  let data: {project:ResearchProject;workspace:Workspace;canMutate:boolean}|undefined;
  let status=503;
  try {
    const [project,workspace,auth]=await Promise.all([backend(`/v1/projects/${projectID()}`),backend(`/v1/projects/${projectID()}/investment-workspace`),backend("/v1/auth/me")]);
    status=[project,workspace,auth].some((r)=>r.status===401)?401:workspace.status;
    if(project.ok&&workspace.ok&&auth.ok){const me=await auth.json();data={project:await project.json(),workspace:await workspace.json(),canMutate:me.role==="admin"||me.role==="operator"};}
  } catch { status=503; }
  if(status===401)redirect("/login");
  if(!data)return <main className="login-shell"><h1>Investment workspace unavailable</h1><p>Check the Rori backend and project access. Saved research remains in PostgreSQL.</p><Link href="/research">Open saved idea board</Link><Link href="/login">Sign in again</Link></main>;
  return <MarketWorkspace initial={data.workspace} project={data.project} canMutate={data.canMutate} controlURL={process.env.JARVIS_CONTROL_URL??"http://127.0.0.1:3000"}/>;
}
