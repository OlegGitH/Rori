export type PlatformOrganization = {
  id: string; slug: string; name: string; status: "active" | "suspended"; status_reason: string;
  max_users: number; max_projects: number; users: number; projects: number; created_by: string; created_at: string;
};
export type IssuedOnboardingToken = { id: string; name: string; expires_at: string | null; token: string };
export type CreatedOrganization = { organization: PlatformOrganization; admin: { id: string; name: string; email: string }; token?: IssuedOnboardingToken; token_error?: string };
export type NewOrganization = { name: string; slug: string; admin_name: string; admin_email: string; max_users: number; max_projects: number };
export type OrganizationChange = Partial<{ name: string; status: "active" | "suspended"; reason: string; max_users: number; max_projects: number }>;
export type ProjectChoice = { id: string; ref: string; title: string; status: string };
export type ProjectGrant = {
  id: string; project_id: string; project_title: string; source_organization_id: string; source_organization_name: string;
  target_organization_id: string; target_organization_name: string; note: string; granted_by: string; created_at: string; revoked_at: string | null;
};
export type NewGrant = { project_id: string; source_organization_id: string; target_organization_id: string; note: string };
export type PlatformAdmin = { user_id: string; name: string; email: string; granted_by: string; created_at: string };
export type SharedProject = {
  grant_id: string; project_id: string; ref: string; title: string; description: string; status: string;
  development_status: string; deployment_status: string; version: string; application_url: string;
  source_organization_name: string; granted_at: string;
};
export type RoleSummary = { id: string; label: string; description: string };
export type RoleCapability = { id: string; label: string; group: string; admin: boolean; operator: boolean; viewer: boolean };
export type RoleTable = { roles: RoleSummary[]; capabilities: RoleCapability[] };

const base = "/api/control-plane/tenancy";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${base}/${path}`, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  const body = await response.json().catch(() => ({})) as { error?: string };
  if (!response.ok) throw new Error(body.error ?? `Request failed (${response.status})`);
  return body as T;
}

const send = (method: string, path: string, body?: unknown) => request<never>(path, { method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });

export const tenancyService = {
  organizations: () => request<PlatformOrganization[]>("platform/organizations"),
  createOrganization: (input: NewOrganization) => send("POST", "platform/organizations", input) as Promise<CreatedOrganization>,
  updateOrganization: (id: string, input: OrganizationChange) => send("PATCH", `platform/organizations/${encodeURIComponent(id)}`, input) as Promise<PlatformOrganization>,
  onboardingToken: (id: string, email: string) => send("POST", `platform/organizations/${encodeURIComponent(id)}/onboarding-token`, { email }) as Promise<IssuedOnboardingToken>,
  projects: (id: string) => request<ProjectChoice[]>(`platform/organizations/${encodeURIComponent(id)}/projects`),
  grants: () => request<ProjectGrant[]>("platform/grants"),
  grant: (input: NewGrant) => send("POST", "platform/grants", input) as Promise<ProjectGrant>,
  revokeGrant: (id: string) => send("DELETE", `platform/grants/${encodeURIComponent(id)}`),
  admins: () => request<PlatformAdmin[]>("platform/admins"),
  addAdmin: (email: string) => send("POST", "platform/admins", { email }) as Promise<PlatformAdmin>,
  removeAdmin: (userId: string) => send("DELETE", `platform/admins/${encodeURIComponent(userId)}`),
  ownOrganization: () => request<PlatformOrganization>("organization"),
  sharedProjects: () => request<SharedProject[]>("shared-projects"),
  roles: () => request<RoleTable>("roles"),
};
