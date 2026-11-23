export const AUTH_COOKIE = "jarvis_access";

export type AuthUser = {
  id: string;
  name: string;
  email: string;
  role: "admin" | "operator" | "viewer";
  status: "active" | "suspended";
  created_at: string;
  organization_id: string;
  active_organization_id: string;
  auth_method: string;
  permissions: string[];
  /** True only for a platform administrator, who may manage every tenant. */
  platform?: boolean;
  // Older bootstrap-token API responses predate organization switching and omit this field.
  memberships?: Array<{
    organization_id: string;
    role: "admin" | "operator" | "viewer";
    organization: { id: string; external_id?: string; name: string; slug: string; status: string };
  }>;
};
