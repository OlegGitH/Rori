import type { AuthUser } from "@/lib/auth";

export type { AuthUser };
export type UserToken = {
  id: string;
  user_id: string;
  name: string;
  expires_at: string | null;
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
};
export type IssuedUserToken = UserToken & { token: string };
export type CreateUser = { name: string; email: string; role: AuthUser["role"] };
export type DeviceEnrollment = {
  id: string; ref: string; name: string; capabilities: string[]; workspace: string;
  server_url: string; temporal_address: string; temporal_namespace: string;
  status: "pending" | "consumed" | "revoked" | "expired"; expires_at: string;
  consumed_at?: string | null; device_id?: string | null; created_at: string; code?: string;
};
