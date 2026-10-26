import { cookies } from "next/headers";
export { sameOrigin } from "./origin";
export const INCOME_COOKIE = "income_access";
export function apiOrigin() { return process.env.JARVIS_API_URL ?? "http://127.0.0.1:8080"; }
export function projectID() {
  const id = process.env.INCOME_PROJECT_ID;
  if (!id || !/^[a-zA-Z0-9_-]{1,128}$/.test(id)) throw new Error("Configure INCOME_PROJECT_ID using the saved Rori project ID.");
  return id;
}
export async function backend(path: string, init: RequestInit = {}, timeout = 15000) {
  const token = (await cookies()).get(INCOME_COOKIE)?.value;
  if (!token) return new Response(null, { status: 401 });
  return fetch(apiOrigin() + path, { ...init, cache: "no-store", signal: AbortSignal.timeout(timeout),
    headers: { ...init.headers, Authorization: `Bearer ${token}`, "Content-Type": "application/json" } });
}
