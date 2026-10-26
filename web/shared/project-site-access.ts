// Server/proxy use only. This public API projects one access-policy boolean;
// it never provides an organization token or customer records.
export class SiteAccessUnavailable extends Error {
  constructor(public readonly status: 429 | 503 = 503, public readonly retryAfter?: string) { super(status === 429 ? "Website access check rate limited. Try again shortly." : "Website access policy unavailable. Try again shortly."); }
}
function unavailable(response: Response) {
  const value = response.headers.get("Retry-After");
  const retry = value && /^\d{1,5}$/.test(value) ? String(Math.min(3600, Number(value))) : undefined;
  return new SiteAccessUnavailable(response.status === 429 ? 429 : 503, retry);
}
export async function websiteRequiresAuth(origin: string, project: string, fetcher: typeof fetch = fetch): Promise<boolean> {
  if (!/^[A-Za-z0-9_-]{1,128}$/.test(project)) throw new SiteAccessUnavailable();
  try {
    const response = await fetcher(`${origin.replace(/\/$/, "")}/v1/project-sites/${encodeURIComponent(project)}/policy`, {
      cache: "no-store", signal: AbortSignal.timeout(5000), redirect: "error",
    });
    if (!response.ok) throw unavailable(response);
    const body = await response.json();
    if (typeof body.require_auth !== "boolean") throw new SiteAccessUnavailable();
    return body.require_auth;
  } catch (error) { throw error instanceof SiteAccessUnavailable ? error : new SiteAccessUnavailable(); }
}
export async function authenticatedWebsiteAccess(origin:string,project:string,token:string,fetcher:typeof fetch=fetch):Promise<boolean>{
 if(!/^[A-Za-z0-9_-]{1,128}$/.test(project))throw new SiteAccessUnavailable();
 if(!token||token.length>2048||!/^\S+$/.test(token))return false;
 try{
  const response=await fetcher(`${origin.replace(/\/$/,"")}/v1/projects/${encodeURIComponent(project)}/site-access`,{cache:"no-store",redirect:"error",signal:AbortSignal.timeout(5000),headers:{Authorization:`Bearer ${token}`}});
  if([401,403,404].includes(response.status))return false;
  if(!response.ok)throw unavailable(response);
  return true;
 }catch(error){throw error instanceof SiteAccessUnavailable?error:new SiteAccessUnavailable()}
}
