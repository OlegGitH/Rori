import http from "node:http";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { resolve } from "node:path";
import { createHash } from "node:crypto";
import {validCollection} from "./workspace.mjs";
export const VERSION="0.1.2";
// Go's JSON encoder may expand '<', '>' and '&' to six-byte Unicode escapes.
const MAX_BODY=256*1024, MAX_RESPONSE=MAX_BODY*6+8192;
const files=new Map([["/","index.html"],["/index.html","index.html"],["/styles.css","styles.css"],["/data.js","data.js"],["/app.js","app.js"],["/workspace.mjs","workspace.mjs"]]);
const types={html:"text/html; charset=utf-8",css:"text/css; charset=utf-8",js:"application/javascript; charset=utf-8"};
const COOKIE="flybrain_access";
function page(message=""){return `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Fly-Brain · Sign in</title><style>body{margin:0;background:#f5f1e8;color:#2a2824;font:16px system-ui}main{max-width:440px;margin:12vh auto;padding:30px;background:#fcfaf5;border:1px solid #ddd5c9;border-radius:16px}h1{font-size:32px}label,input{display:block}input{box-sizing:border-box;width:100%;padding:12px;margin:8px 0 18px;border:1px solid #ddd5c9;border-radius:8px}button{background:#59695b;color:white;border:0;padding:12px 20px;border-radius:8px}p{line-height:1.7;color:#6f6961}.error{color:#b85f4b}</style><main><p>FLY-BRAIN NEUROAI · PRIVATE PROJECT</p><h1>Sign in to the idea map</h1><p>Use your Rori personal access token. Website access is controlled from the project’s dashboard.</p><form method="post" action="/login"><label>Personal access token<input name="token" type="password" required maxlength="2048" autocomplete="current-password"></label><button>Sign in</button></form>${message?`<p class="error" role="alert">${message}</p>`:""}<p>The token is kept in an HTTP-only cookie. Private ideas sync to your organization’s server workspace. Public access shows bundled demonstration ideas.</p></main></html>`}
function send(res,status,body,type="text/plain; charset=utf-8"){
 res.writeHead(status,{"Content-Type":type,"Cache-Control":"private, no-store","X-Content-Type-Options":"nosniff","Referrer-Policy":"same-origin","X-App-Version":VERSION,"Content-Security-Policy":"default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"});res.end(body);
}
function json(res,status,data){send(res,status,JSON.stringify(data),"application/json; charset=utf-8")}
async function bounded(stream,max){let size=0;const parts=[];for await(const chunk of (stream?.iterator?stream.iterator({destroyOnReturn:false}):stream??[])){size+=chunk.length;if(size>max){const error=Error("Size limit");error.status=413;throw error}parts.push(Buffer.from(chunk))}return Buffer.concat(parts).toString("utf8")}
function originURL(value){const url=new URL(value);if(url.username||url.password||url.search||url.hash||!["","/"].includes(url.pathname)||!["http:","https:"].includes(url.protocol))throw Error("Configure an origin URL");if(url.protocol!=="https:"&&!["127.0.0.1","localhost","[::1]","host.docker.internal"].includes(url.hostname))throw Error("Remote API requires HTTPS");return url.origin}
function redirect(res,path,cookie){res.writeHead(303,{Location:path,"Cache-Control":"no-store",...(cookie?{"Set-Cookie":cookie}:{})});res.end()}
function cookieToken(req){const cookie=req.headers.cookie??"";const part=cookie.split(";").map(v=>v.trim()).find(v=>v.startsWith(COOKIE+"="));return part?.slice(COOKIE.length+1)??""}
export function createProjectApp({projectID=process.env.FLY_BRAIN_PROJECT_ID??"",apiOrigin=process.env.JARVIS_API_URL??"http://127.0.0.1:8080",publicURL=process.env.FLY_BRAIN_PUBLIC_URL??"",directory=fileURLToPath(new URL(".",import.meta.url)),fetcher=fetch}={}){
 const attempts=new Map();const base=originURL(apiOrigin);if(publicURL)originURL(publicURL);
 async function call(path,token,method="GET",body){const response=await fetcher(base+path,{method,body,cache:"no-store",redirect:"error",signal:AbortSignal.timeout(5000),headers:{Accept:"application/json",...(token?{Authorization:`Bearer ${token}`}:{}) ,...(body?{"Content-Type":"application/json"}:{})}});if(response.status>=300&&response.status<400)throw Error("Backend redirect rejected");return response}
 async function dataOf(response){let raw;try{raw=await bounded(response.body,MAX_RESPONSE)}catch{throw Error("Backend response exceeds size limit")}return JSON.parse(raw)}
 async function identityAllowed(token){if(!token||token.length>2048||!/^[\x21-\x7e]+$/.test(token))return false;const response=await call(`/v1/projects/${encodeURIComponent(projectID)}/site-access`,token);return response.ok}
 function sameOrigin(req){try{const expected=publicURL?new URL(publicURL).origin:`http://${req.headers.host}`;return !!req.headers.origin&&new URL(req.headers.origin).origin===expected}catch{return false}}
 const secure=publicURL.startsWith("https://")?"; Secure":"";
 return http.createServer(async(req,res)=>{
  try{
   const path=new URL(req.url,"http://localhost").pathname;
   if(path==="/health"&&req.method==="GET"){json(res,200,{app:"fly-brain",version:VERSION,status:"ok"});return}
   if(!/^[A-Za-z0-9_-]{1,128}$/.test(projectID)){send(res,503,"Configure FLY_BRAIN_PROJECT_ID before serving this app.");return}
   if(path==="/login"&&req.method==="GET"){send(res,200,page(),types.html);return}
   if(path==="/logout"&&req.method==="POST"){
    if(!sameOrigin(req)){send(res,403,"Cross-origin request blocked");return}
    redirect(res,"/login",`${COOKIE}=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0${secure}`);return;
   }
   if(path==="/login"&&req.method==="POST"){
    if(!sameOrigin(req)){send(res,403,"Cross-origin request blocked");return}
    if(!(req.headers["content-type"]??"").startsWith("application/x-www-form-urlencoded")){send(res,415,"Form content required");return}
    const ip=req.socket.remoteAddress??"unknown",now=Date.now();let entry=attempts.get(ip);
    if(!entry||now-entry.start>=60000){if(attempts.size>=1000)attempts.delete(attempts.keys().next().value);entry={start:now,count:0};attempts.set(ip,entry)}
    if(++entry.count>5){res.setHeader("Retry-After","60");send(res,429,"Too many sign-in attempts. Try again in a minute.");return}
    let body="";for await(const chunk of req){body+=chunk.toString();if(Buffer.byteLength(body)>4096){send(res,413,"Form too large");return}}
    const token=new URLSearchParams(body).get("token")??"";
    if(!await identityAllowed(token)){send(res,401,page("Invalid token or no access to this project."),types.html);return}
    redirect(res,"/",`${COOKIE}=${token}; Path=/; HttpOnly; SameSite=Lax; Max-Age=86400${secure}`);return;
   }
   if(path==="/api/workspace"){
    if(!["GET","PUT"].includes(req.method)){json(res,405,{error:"Method not allowed"});return}
    if(req.method==="PUT"&&!sameOrigin(req)){json(res,403,{error:"Same-origin request required."});return}
    const token=cookieToken(req);if(!token){json(res,401,{error:"Sign in to open the private workspace."});return}
    if(!await identityAllowed(token)){json(res,403,{error:"Project access denied."});return}
    const identity=await call("/v1/auth/me",token);if(!identity.ok){json(res,identity.status===401?401:403,{error:"Sign in again to continue."});return}
    const who=await dataOf(identity);const canWrite=["admin","operator"].includes(who.role)&&(!Array.isArray(who.permissions)||who.permissions.includes("write"));
    let body;
    if(req.method==="PUT"){
     if(!canWrite){json(res,403,{error:"Write access required."});return}
     if(!(req.headers["content-type"]??"").startsWith("application/json")){json(res,415,{error:"JSON body required."});return}
     body=await bounded(req,MAX_BODY);let input;try{input=JSON.parse(body)}catch{json(res,400,{error:"Invalid JSON."});return}
     if(!input||Object.keys(input).some(key=>!["base_version","operation_key","ideas"].includes(key))||!Number.isSafeInteger(input.base_version)||input.base_version<0||typeof input.operation_key!=="string"||!/^[A-Za-z0-9._:-]{1,128}$/.test(input.operation_key)||!validCollection(input.ideas)){json(res,400,{error:"Invalid workspace snapshot."});return}
    }
    const response=await call(`/v1/projects/${encodeURIComponent(projectID)}/fly-workspace`,token,req.method,body);
    if(response.status!==200){json(res,[400,401,403,404,409,413].includes(response.status)?response.status:503,{error:response.status===409?"Workspace changed. Your unsaved draft is preserved; export it or reload the latest server version.":"Workspace request could not be completed."});return}
    const data=await dataOf(response);if(data.project_id!==projectID||!Number.isSafeInteger(data.version)||data.version<0||!validCollection(data.ideas)||!(data.updated_at===null||typeof data.updated_at==="string")||typeof data.updated_by!=="string")throw Error("Invalid workspace response");
    const userID=who.user?.id??who.id;const orgID=who.active_organization_id??who.organization_id??who.organization?.id??who.user?.organization_id??"";
    if(typeof userID!=="string"||!userID||typeof orgID!=="string"||!orgID)throw Error("Invalid identity response");
    const draftScope=createHash("sha256").update(`${orgID}/${userID}/${projectID}`).digest("hex");
    json(res,200,{project_id:data.project_id,version:data.version,ideas:data.ideas,updated_at:data.updated_at,updated_by:data.updated_by,can_write:canWrite,draft_scope:draftScope,...(typeof data.revision_id==="string"?{revision_id:data.revision_id}:{}),...(typeof data.ref==="string"?{ref:data.ref}:{})});return;
   }
   if(req.method!=="GET"&&req.method!=="HEAD"){send(res,405,"Method not allowed");return}
   const file=files.get(path);if(!file){send(res,404,"Not found");return}
   const policy=await call(`/v1/project-sites/${encodeURIComponent(projectID)}/policy`);
   if(!policy.ok)throw new Error("policy unavailable");
   const data=await dataOf(policy);if(typeof data.require_auth!=="boolean")throw new Error("invalid policy");
   if(data.require_auth){
    const token=cookieToken(req);
    if(!await identityAllowed(token)){redirect(res,"/login");return}
   }
   let content=await readFile(resolve(directory,file));
   if(file==="index.html"){
    const control=data.require_auth?'<form action="/logout" method="post"><button class="control-link" type="submit">SIGN OUT</button></form>':'<a class="control-link" href="/login">SIGN IN</a>';
    content=Buffer.from(content.toString().replace('<body>',`<body data-workspace-mode="${data.require_auth?"private":"public"}">`).replace('</header>',control+'</header>'));
   }
   send(res,200,req.method==="HEAD"?null:content,types[file.endsWith("mjs")?"js":file.split(".").at(-1)]);
  }catch(error){if(req.url?.startsWith("/api/"))json(res,error.status===413?413:503,{error:error.status===413?"Workspace exceeds the 256 KiB size limit.":"Workspace service unavailable. Your unsaved draft is preserved."});else send(res,503,"Website access unavailable. Try again shortly.")}
 });
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){
 const server=createProjectApp();server.listen(Number(process.env.PORT??3200),process.env.HOST??"0.0.0.0");
 for(const signal of ["SIGTERM","SIGINT"])process.on(signal,()=>{server.close(()=>process.exit(0));setTimeout(()=>process.exit(1),10000).unref()});
}
