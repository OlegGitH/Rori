import http from 'node:http';
import {readFile} from 'node:fs/promises';
import {randomBytes} from 'node:crypto';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';

export const VERSION='0.2.0';
const COOKIE='rori_inbox_session', MAX_BODY=1024*1024, MAX_RESPONSE=4*1024*1024;
const files=new Map([['/','index.html'],['/app.js','app.js'],['/styles.css','styles.css']]);
const types={html:'text/html; charset=utf-8',js:'application/javascript; charset=utf-8',css:'text/css; charset=utf-8'};
const loginPage=`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/styles.css"><title>Sign in · Telegram Inbox</title></head><body class="login"><main class="login-card"><a class="brand" href="http://127.0.0.1:3000">rori <span>/ inbox</span></a><p class="eyebrow">YOUR KNOWLEDGE, INCOMING</p><h1>A quieter place<br>for everything you save.</h1><p>Sign in with a Rori personal access token to open your Telegram Inbox.</p><form method="post" action="/login"><label>Personal access token<input name="token" type="password" autocomplete="current-password" maxlength="2048" required></label><button type="submit">Open Inbox <span aria-hidden="true">↗</span></button></form><p class="muted small">Your access token stays on the server after sign-in. The browser receives an HTTP-only session cookie.</p><a href="http://127.0.0.1:3000/docs/telegram-intelligence-inbox">Read the project guide ↗</a><footer>TELEGRAM INBOX · v${VERSION}</footer></main></body></html>`;
function origin(value){const u=new URL(value);if(u.username||u.password||u.search||u.hash||!['','/'].includes(u.pathname)||!['http:','https:'].includes(u.protocol))throw Error('Use an origin URL');if(u.protocol!=='https:'&&!['127.0.0.1','localhost','[::1]'].includes(u.hostname))throw Error('Remote origins require HTTPS');return u.origin;}
function reply(res,status,body,type='application/json; charset=utf-8'){
 res.writeHead(status,{'Content-Type':type,'Cache-Control':'private, no-store','X-Content-Type-Options':'nosniff','Referrer-Policy':'same-origin','X-Frame-Options':'DENY','Permissions-Policy':'camera=(), microphone=(), geolocation=()','Content-Security-Policy':"default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"});res.end(typeof body==='object'&&body!==null&&!Buffer.isBuffer(body)?JSON.stringify(body):body);
}
async function bounded(stream,max){const chunks=[];let size=0;for await(const chunk of (stream.iterator?stream.iterator({destroyOnReturn:false}):stream)){size+=chunk.length;if(size>max){const e=Error('Body too large');e.status=413;throw e;}chunks.push(Buffer.from(chunk));}return Buffer.concat(chunks).toString('utf8');}
export function createServer({projectID=process.env.INBOX_PROJECT_ID??'',apiOrigin=process.env.RORI_API_URL??'http://127.0.0.1:8080',publicURL=process.env.INBOX_PUBLIC_URL??'http://127.0.0.1:3300',fetcher=fetch,directory=fileURLToPath(new URL('.',import.meta.url))}={}){
 const base=origin(apiOrigin), site=origin(publicURL), localShortTokens=[base,site].every(value=>['127.0.0.1','localhost','[::1]'].includes(new URL(value).hostname)), secure=new URL(site).protocol==='https:'?'; Secure':'', sessions=new Map(), attempts=new Map();
 const cookie=(value,age)=>`${COOKIE}=${value}; Path=/; HttpOnly; SameSite=Lax; Max-Age=${age}${secure}`;
 const sameOrigin=req=>req.headers.origin===site;
 async function backend(path,token,method='GET',body,download=false){
  const response=await fetcher(base+path,{method,body,redirect:'error',signal:AbortSignal.timeout(20000),cache:'no-store',headers:{Authorization:`Bearer ${token}`,Accept:'application/json',...(body?{'Content-Type':'application/json'}:{})}});
  if(response.status>=300&&response.status<400)throw Error('Backend redirect rejected');
  let raw;try{raw=await bounded(response.body??[],MAX_RESPONSE);}catch{throw Error('Backend response exceeds limit');}let data;
  if(download&&response.ok)return {status:response.status,data:raw,download:true,hash:response.headers.get('x-content-sha256')};
  try{data=raw?JSON.parse(raw):{};}catch{throw Error('Invalid backend response');}
  return {status:response.status,data};
 }
 async function identity(token){const r=await backend('/v1/auth/me',token);if(r.status===401||r.status===403)return null;if(r.status!==200||!r.data||typeof r.data!=='object')throw Error('Identity unavailable');if(r.data.auth_method&& !['personal_token','bootstrap_token','workos_session'].includes(r.data.auth_method))return null;return r.data;}
 function session(req){const id=(req.headers.cookie??'').split(';').map(s=>s.trim()).find(s=>s.startsWith(COOKIE+'='))?.slice(COOKIE.length+1);const saved=sessions.get(id);if(saved&&saved.until>Date.now())return saved;if(id)sessions.delete(id);return null;}
 return http.createServer(async(req,res)=>{try{
  const rawPath=(req.url??'/').split('?')[0];if(/\\|%2e|%2f|%5c|\.\./i.test(rawPath)){reply(res,404,{error:'Not found'});return;}
  const path=new URL(req.url,'http://localhost').pathname;
  if(path==='/health'&&req.method==='GET'){reply(res,200,{app:'telegram-inbox',version:VERSION,status:'ok'});return;}
  if(!/^[A-Za-z0-9_-]{1,128}$/.test(projectID)){reply(res,503,{error:'Configure INBOX_PROJECT_ID before opening Inbox.'});return;}
  if(!['GET','HEAD'].includes(req.method)&&!sameOrigin(req)){reply(res,403,{error:'Same-origin request required.'});return;}
  if(path==='/login'&&req.method==='GET'){reply(res,200,loginPage,types.html);return;}
  if(path==='/styles.css'&&req.method==='GET'){reply(res,200,await readFile(resolve(directory,'styles.css')),types.css);return;}
  if(path==='/logout'&&req.method==='POST'){const s=session(req);if(s)sessions.delete(s.id);res.setHeader('Set-Cookie',cookie('',0));res.setHeader('Location','/login');reply(res,303,'');return;}
  if(path==='/login'&&req.method==='POST'){
   if(!(req.headers['content-type']??'').startsWith('application/x-www-form-urlencoded')){reply(res,415,{error:'Use the sign-in form.'});return;}
   const ip=req.socket.remoteAddress??'local', now=Date.now();let a=attempts.get(ip);if(!a||a.until<now){if(attempts.size>=1000)attempts.delete(attempts.keys().next().value);a={count:0,until:now+60000};attempts.set(ip,a);}if(++a.count>10){res.setHeader('Retry-After','60');reply(res,429,{error:'Too many sign-in attempts. Retry in one minute.'});return;}
   const token=new URLSearchParams(await bounded(req,4096)).get('token')??'';
   if(!/^[\x21-\x7e]{4,2048}$/.test(token)||(!localShortTokens&&token.length<16)||!await identity(token)){reply(res,401,{error:'Sign-in failed. Check your Rori personal access token.'});return;}
   for(const [id,s]of sessions)if(s.until<now)sessions.delete(id);if(sessions.size>=1000)sessions.delete(sessions.keys().next().value);
   const id=randomBytes(32).toString('hex');sessions.set(id,{id,token,until:now+86400000});res.setHeader('Set-Cookie',cookie(id,86400));res.setHeader('Location','/');reply(res,303,'');return;
  }
  const s=session(req);if(!s){if(path.startsWith('/api/'))reply(res,401,{error:'Sign in to continue.'});else{res.setHeader('Location','/login');reply(res,303,'');}return;}
  const who=await identity(s.token);if(!who){sessions.delete(s.id);res.setHeader('Set-Cookie',cookie('',0));reply(res,401,{error:'Your session has expired. Sign in again.'});return;}
  if(path==='/api/session'&&req.method==='GET'){reply(res,200,{id:who.id??who.user?.id,name:who.name??who.display_name??who.user?.name??'',role:who.role??'',version:VERSION});return;}
  const suffix=path.slice('/api/inbox'.length),id='[A-Za-z0-9_-]{1,128}';
  const match=pattern=>new RegExp(pattern).test(suffix);
  const download=req.method==='GET'&&match(`^/exports/${id}$`);
  const allowed=path.startsWith('/api/inbox')&&(
   (req.method==='GET'&&(suffix===''||suffix==='/items'||suffix==='/experiment'||match(`^/items/${id}(/history)?$`)||download))||
   (req.method==='POST'&&(['/connections','/exports','/experiment','/experiment/records','/experiment/participants','/experiment/start'].includes(suffix)||match(`^/connections/${id}/(import|bot|bot/test)$`)))||
   (req.method==='PATCH'&&(match(`^/connections/${id}$`)||match(`^/items/${id}/tags$`)))||
   (req.method==='PUT'&&match(`^/connections/${id}/bot$`)));
  if(allowed){
   const query=new URL(req.url,'http://localhost').searchParams;
   const queryKeys=new Set(['query','tag','source','kind','from','before','limit','version_cursor','event_cursor']);
   if([...query.keys()].some(key=>!queryKeys.has(key))||[...query.values()].some(value=>value.length>300)){reply(res,400,{error:'Unsupported Inbox query.'});return;}
   let body;if(!['GET','HEAD'].includes(req.method)){if(!(req.headers['content-type']??'').startsWith('application/json')){reply(res,415,{error:'JSON body required.'});return;}body=await bounded(req,MAX_BODY);try{JSON.parse(body);}catch{reply(res,400,{error:'Invalid JSON.'});return;}}
   const upstream=await backend(`/v1/projects/${encodeURIComponent(projectID)}/inbox${suffix}${query.size?'?'+query.toString():''}`,s.token,req.method,body,download);
   if(upstream.download){res.setHeader('Content-Disposition',`attachment; filename="telegram-inbox-${suffix.split('/').at(-1)}.md"`);if(/^[a-f0-9]{64}$/.test(upstream.hash??''))res.setHeader('X-Content-SHA256',upstream.hash);reply(res,upstream.status,upstream.data,'text/markdown; charset=utf-8');}else reply(res,upstream.status,upstream.data);return;
  }
  if(['GET','HEAD'].includes(req.method)&&files.has(path)){const file=files.get(path);reply(res,200,req.method==='HEAD'?null:await readFile(resolve(directory,file)),types[file.split('.').at(-1)]);return;}
  reply(res,404,{error:'Not found'});
 }catch(error){reply(res,error.status===413?413:503,{error:error.status===413?'Request exceeds the size limit.':'Inbox service unavailable. Please retry shortly.'});}});
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){
 const host=process.env.HOST??'127.0.0.1',port=Number(process.env.PORT??3300);const server=createServer();server.listen(port,host,()=>console.log(`Telegram Inbox v${VERSION} listening on ${host}:${port}`));
 for(const signal of ['SIGTERM','SIGINT'])process.on(signal,()=>{server.close(()=>process.exit(0));setTimeout(()=>process.exit(1),10000).unref();});
}
