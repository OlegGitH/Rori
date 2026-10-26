import "server-only";
import { cookies } from "next/headers";
import { withAuth } from "@workos-inc/authkit-nextjs";
import { AUTH_COOKIE } from "@/lib/auth";

const baseURL = () => (process.env.JARVIS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export class JarvisAPIError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function jarvisAPIWithToken<T>(token: string, path: string, init?: RequestInit): Promise<T> {
  if (!token) throw new JarvisAPIError(401, "Authentication is required");
  const method = (init?.method ?? "GET").toUpperCase();
  for (let attempt = 0; attempt < 3; attempt += 1) {
    const response = await fetch(`${baseURL()}${path}`, {
      ...init, cache: "no-store", signal: init?.signal ?? AbortSignal.timeout(5000),
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", ...init?.headers },
    });
    if (response.status === 429 && method === "GET" && attempt < 2) {
      const seconds = Number(response.headers.get("Retry-After") ?? "1");
      const delay = Math.min(2000, Math.max(250, Number.isFinite(seconds) ? seconds * 1000 : 1000));
      await new Promise((resolve) => setTimeout(resolve, delay));
      continue;
    }
    if (!response.ok) {
      const body = await response.text();
      throw new JarvisAPIError(response.status, `Rori API ${response.status}: ${body.slice(0, 300)}`);
    }
    if (response.status === 204) return undefined as T;
    return response.json() as Promise<T>;
  }
  throw new JarvisAPIError(429, "Rori API read limit remained exhausted after bounded retry");
}

async function serverAccessToken(): Promise<string> {
  const local = (await cookies()).get(AUTH_COOKIE)?.value ?? "";
  if (local) return local;
  if (!process.env.WORKOS_CLIENT_ID || !process.env.WORKOS_API_KEY || !process.env.WORKOS_COOKIE_PASSWORD) return "";
  const auth = await withAuth();
  return auth.accessToken ?? "";
}

export async function jarvisAPI<T>(path: string, init?: RequestInit): Promise<T> {
  return jarvisAPIWithToken<T>(await serverAccessToken(), path, init);
}

/** Returns the backend response unparsed, for streamed downloads. */
export async function jarvisAPIResponse(path: string, init?: RequestInit): Promise<Response> {
  const token = await serverAccessToken();
  if (!token) throw new JarvisAPIError(401, "Authentication is required");
  return fetch(`${baseURL()}${path}`, { ...init, cache: "no-store", signal: init?.signal ?? AbortSignal.timeout(30_000), headers: { Authorization: `Bearer ${token}`, ...init?.headers } });
}
