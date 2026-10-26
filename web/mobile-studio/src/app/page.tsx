import Link from "next/link";
import {redirect} from "next/navigation";
import {backend,projectID} from "@studio/lib/backend";
import {StudioBoard} from "@studio/components/studio-board";
import type {Board} from "@studio/types";
export const dynamic="force-dynamic";
export default async function Page(){
 let data:Board|undefined;let role="viewer";let unauthorized=false;
 try{const [board,auth]=await Promise.all([backend(`/v1/projects/${projectID()}/mobile-studio`),backend("/v1/auth/me")]);unauthorized=board.status===401||auth.status===401;if(board.ok&&auth.ok){data=await board.json();role=(await auth.json()).role;}}catch{}
 if(unauthorized)redirect("/login");
 if(!data)return <main className="login-shell"><p className="eyebrow">MOBILE APP STUDIO</p><h1>Workspace unavailable</h1><p>Check your Rori connection and project access. Your saved ideas remain in PostgreSQL.</p><Link href="/login">Sign in again</Link></main>;
 return <StudioBoard initial={data} canWrite={role==="admin"||role==="operator"} controlURL={process.env.JARVIS_CONTROL_URL??"http://127.0.0.1:3000"}/>;
}
