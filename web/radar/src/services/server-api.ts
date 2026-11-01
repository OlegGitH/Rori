import "server-only";
import { authenticatedWebsiteAccess, SiteAccessUnavailable } from "../../../shared/project-site-access";
import { cookies } from "next/headers";
import { RADAR_AUTH_COOKIE } from "@radar/lib/auth";

const baseURL = () => (process.env.JARVIS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export class RadarAPIError extends Error {
  constructor(public readonly status: number, message: string, public readonly retryAfter?: string) { super(message); }
}

export async function radarAPIWithToken<T>(token: string, path: string, init?: RequestInit): Promise<T> {
  if (!token) throw new RadarAPIError(401, "Authentication is required");
  const response = await fetch(`${baseURL()}${path}`, {
    ...init,
    cache: "no-store",
    // The synchronous source search has a 25-second backend budget.
    signal: AbortSignal.timeout(init?.method === "POST" && (path === "/v1/radar/refresh" || path.endsWith("/source-check")) ? 30_000 : 5_000),
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", ...init?.headers },
  });
  if (!response.ok) {
    const body = await response.text();
    throw new RadarAPIError(response.status, `Radar API ${response.status}: ${body.slice(0, 300)}`);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export async function radarAPI<T>(path: string, init?: RequestInit): Promise<T> {
  const token = (await cookies()).get(RADAR_AUTH_COOKIE)?.value ?? "";
  if(!token)throw new RadarAPIError(401,"Authentication is required");
  try {
    if(!await authenticatedWebsiteAccess(baseURL(),process.env.RADAR_PROJECT_ID??"",token))throw new RadarAPIError(403,"No access to this project");
  } catch (error) {
    if(error instanceof SiteAccessUnavailable)throw new RadarAPIError(error.status,error.message,error.retryAfter);
    throw error;
  }
  return radarAPIWithToken<T>(token, path, init);
}
