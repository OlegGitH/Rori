import Link from "next/link";
import { redirect } from "next/navigation";
import { backend, projectID } from "@income/lib/backend";
import { IncomeBoard } from "@income/components/income-board";
import { incomeBoardResponse } from "@income/lib/load-board";
import type { Board } from "@income/types";
export const dynamic = "force-dynamic";
export default async function Page() {
 let data:Board|undefined;let role="viewer";let unauthorized=false;
 try {const [response,auth]=await Promise.all([incomeBoardResponse(),backend("/v1/auth/me")]);if([response.status,auth.status].includes(401))unauthorized=true;if(response.ok&&auth.ok){data=await response.json();role=(await auth.json()).role;}}
 catch{}
 if(unauthorized)redirect("/login");
 if(!data)return <main className="login-shell"><p className="eyebrow">INCOMEMANAGER</p><h1>Workspace unavailable</h1><p>Check your project access and the Rori backend. Saved plans remain in PostgreSQL.</p><Link href="/login">Sign in again</Link></main>;
 return <IncomeBoard canAdmin={role==="admin"} initial={data} canMutate={role==="admin"||role==="operator"} controlURL={process.env.JARVIS_CONTROL_URL??"http://127.0.0.1:3000"} projectID={projectID()}/>;
}
