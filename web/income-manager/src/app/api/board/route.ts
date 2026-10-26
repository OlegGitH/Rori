import { incomeBoardResponse } from "@income/lib/load-board";
export async function GET() { try {const response=await incomeBoardResponse();return new Response(await response.text(),{status:response.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});}catch{return Response.json({error:"Rori backend unavailable"},{status:503});} }
