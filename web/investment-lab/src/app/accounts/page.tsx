import Link from "next/link";
import { redirect } from "next/navigation";
import { backend,projectID } from "@lab/lib/backend";
import { BrokerAccounts } from "@lab/components/broker-accounts";
export const dynamic="force-dynamic";
export default async function Accounts(){
 let data;
 try {const [response,auth]=await Promise.all([backend(`/v1/projects/${projectID()}/investment-workspace/brokers`),backend("/v1/auth/me")]);if(response.status===401||auth.status===401)data={login:true};else if(response.ok&&auth.ok){const me=await auth.json();data={workspace:await response.json(),canManage:me.permissions?.includes("credentials:manage")??false,canSync:me.permissions?.includes("write")??false}}}catch{/* Show recovery instructions, never invent account data. */}
 if(data?.login)redirect("/login");
 if(!data?.workspace)return <main className="login-shell"><h1>Broker accounts unavailable</h1><p>Check the Rori backend and your project permissions. Saved connections remain in PostgreSQL.</p><Link href="/">Return to the investment workspace</Link></main>;
 return <BrokerAccounts initial={data.workspace} canManage={data.canManage} canSync={data.canSync}/>;
}
