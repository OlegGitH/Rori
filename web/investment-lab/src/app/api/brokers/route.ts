import { brokerProxy } from "@lab/lib/broker-proxy";
export async function GET(request:Request){return brokerProxy(request,[])}
export async function POST(request:Request){return brokerProxy(request,[])}
