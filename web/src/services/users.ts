import type { AuthUser, CreateUser, IssuedUserToken, UserToken } from "@/types/auth";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(body.error ?? `Request failed (${response.status})`);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export interface UserAccessService {
  list(): Promise<AuthUser[]>;
  create(input: CreateUser): Promise<AuthUser>;
  update(id: string, input: Partial<Pick<AuthUser, "role" | "status">>): Promise<AuthUser>;
  tokens(userId: string): Promise<UserToken[]>;
  issue(userId: string, input: { name: string; expires_at?: string }): Promise<IssuedUserToken>;
  revoke(tokenId: string): Promise<void>;
}

export const userAccessService: UserAccessService = {
  list: () => request("/api/control-plane/users"),
  create: (input) => request("/api/control-plane/users", { method: "POST", body: JSON.stringify(input) }),
  update: (id, input) => request(`/api/control-plane/users/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(input) }),
  tokens: (id) => request(`/api/control-plane/users/${encodeURIComponent(id)}/tokens`),
  issue: (id, input) => request(`/api/control-plane/users/${encodeURIComponent(id)}/tokens`, { method: "POST", body: JSON.stringify(input) }),
  revoke: (id) => request(`/api/control-plane/user-tokens/${encodeURIComponent(id)}`, { method: "DELETE" }),
};
