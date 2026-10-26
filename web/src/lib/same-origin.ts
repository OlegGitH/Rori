export function sameOrigin(request: Request): boolean {
 const origin=request.headers.get("origin");if(!origin)return false;
 try {
  const parsed=new URL(origin);
  // Next may construct request.url with an internal localhost hostname.
  // Host is the browser-facing authority; never trust forwarded-host headers.
  return (parsed.protocol==="http:"||parsed.protocol==="https:")&&parsed.origin===origin&&parsed.host===(request.headers.get("host")??new URL(request.url).host);
 }catch{return false}
}
