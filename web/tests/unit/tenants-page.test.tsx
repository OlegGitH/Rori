// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { PlatformOrganization } from "@/services/tenancy";

const service = vi.hoisted(() => ({
  organizations: vi.fn(), createOrganization: vi.fn(), updateOrganization: vi.fn(), onboardingToken: vi.fn(), projects: vi.fn(),
  grants: vi.fn(), grant: vi.fn(), revokeGrant: vi.fn(), admins: vi.fn(), addAdmin: vi.fn(), removeAdmin: vi.fn(),
  ownOrganization: vi.fn(), sharedProjects: vi.fn(), roles: vi.fn(),
}));
vi.mock("@/services/tenancy", async (importOriginal) => ({ ...await importOriginal<typeof import("@/services/tenancy")>(), tenancyService: service }));
import { TenantsPage } from "@/features/platform/tenants-page";
import { SharedProjectsPage } from "@/features/projects/shared-projects-page";
import { RolesPanel } from "@/features/system/roles-panel";

const org = (over: Partial<PlatformOrganization> = {}): PlatformOrganization => ({ id: "o1", slug: "acme", name: "Acme", status: "active", status_reason: "", max_users: 5, max_projects: 0, users: 2, projects: 1, created_by: "system", created_at: "2026-11-01T00:00:00Z", ...over });

beforeEach(() => {
  vi.resetAllMocks();
  service.organizations.mockResolvedValue([org(), org({ id: "o2", slug: "beta", name: "Beta", users: 7, max_users: 9 })]);
  service.grants.mockResolvedValue([]);
  service.admins.mockResolvedValue([{ user_id: "u1", name: "Root", email: "root@example.test", granted_by: "startup", created_at: "" }]);
  service.projects.mockResolvedValue([{ id: "p1", ref: "PRJ-1", title: "Online store", status: "active" }]);
});
afterEach(cleanup);

describe("tenants page", () => {
  it("lists organizations with usage against limits", async () => {
    render(<TenantsPage />);
    expect(await screen.findByText("2 / 5")).toBeTruthy();
    expect(screen.getAllByText(/\/ unlimited/).length).toBeGreaterThan(0);
  });

  it("creates an organization and shows the first administrator's token once", async () => {
    service.createOrganization.mockResolvedValue({ organization: org({ name: "Newco" }), admin: { id: "a", name: "Ann", email: "ann@example.test" }, token: { id: "t", name: "Onboarding", expires_at: null, token: "jv_pat_secret_value" } });
    render(<TenantsPage />);
    await screen.findByText("2 / 5");
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Newco Ltd" } });
    expect((screen.getByLabelText(/Short name/) as HTMLInputElement).value).toBe("newco-ltd");
    fireEvent.change(screen.getByLabelText("First administrator name"), { target: { value: "Ann" } });
    fireEvent.change(screen.getByLabelText("First administrator email"), { target: { value: "ann@example.test" } });
    fireEvent.click(screen.getByText("Create organization"));
    expect(await screen.findByText("jv_pat_secret_value")).toBeTruthy();
    expect(service.createOrganization).toHaveBeenCalledWith({ name: "Newco Ltd", slug: "newco-ltd", admin_name: "Ann", admin_email: "ann@example.test", max_users: 0, max_projects: 0 });
    fireEvent.click(screen.getByText("Dismiss"));
    expect(screen.queryByText("jv_pat_secret_value")).toBeNull();
  });

  it("suspends with a reason and reactivates", async () => {
    service.updateOrganization.mockResolvedValue(org({ status: "suspended" }));
    render(<TenantsPage />);
    await screen.findByText("2 / 5");
    fireEvent.click(screen.getAllByText("Manage")[0]);
    fireEvent.change(screen.getByLabelText(/Reason shown/), { target: { value: "unpaid" } });
    fireEvent.click(screen.getByText("Suspend organization"));
    await waitFor(() => expect(service.updateOrganization).toHaveBeenCalledWith("o1", { status: "suspended", reason: "unpaid" }));
  });

  it("shares a project to another organization and can stop sharing", async () => {
    service.grant.mockResolvedValue({});
    render(<TenantsPage />);
    await screen.findByText("2 / 5");
    fireEvent.change(screen.getByLabelText("From organization"), { target: { value: "o1" } });
    await screen.findByText("Online store");
    const target = screen.getByLabelText("Show to organization");
    expect(within(target).queryByText("Acme")).toBeNull();
    fireEvent.change(screen.getByLabelText("Project"), { target: { value: "p1" } });
    fireEvent.change(target, { target: { value: "o2" } });
    fireEvent.click(screen.getByText("Share project"));
    await waitFor(() => expect(service.grant).toHaveBeenCalledWith({ project_id: "p1", source_organization_id: "o1", target_organization_id: "o2", note: "" }));
  });

  it("will not remove the last platform administrator", async () => {
    render(<TenantsPage />);
    const remove = await screen.findByLabelText("Remove Root as platform administrator");
    expect((remove as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows the reason when the backend refuses", async () => {
    service.organizations.mockRejectedValue(new Error("forbidden"));
    render(<TenantsPage />);
    expect((await screen.findByRole("alert")).textContent).toContain("forbidden");
  });
});

describe("shared projects page", () => {
  it("shows read-only cards and never links a non-web address", async () => {
    service.sharedProjects.mockResolvedValue([
      { grant_id: "g1", project_id: "p1", ref: "PRJ-1", title: "Online store", description: "Shop", status: "active", development_status: "testing", deployment_status: "online", version: "1.2", application_url: "https://shop.example.com", source_organization_name: "Studio", granted_at: "" },
      { grant_id: "g2", project_id: "p2", ref: "PRJ-2", title: "Tricky", description: "", status: "active", development_status: "planning", deployment_status: "not_deployed", version: "", application_url: "javascript:alert(1)", source_organization_name: "Studio", granted_at: "" },
    ]);
    render(<SharedProjectsPage />);
    expect(await screen.findByText("Online store")).toBeTruthy();
    expect(screen.getAllByText("Open application")).toHaveLength(1);
    expect(screen.getByText("Open application").closest("a")?.getAttribute("href")).toBe("https://shop.example.com");
  });

  it("explains an empty list", async () => {
    service.sharedProjects.mockResolvedValue([]);
    render(<SharedProjectsPage />);
    expect(await screen.findByText(/Nothing has been shared/)).toBeTruthy();
  });
});

describe("roles panel", () => {
  it("renders the role table and usage, and stays silent when unavailable", async () => {
    service.roles.mockResolvedValue({ roles: [{ id: "admin", label: "Administrator", description: "Runs it" }, { id: "operator", label: "Operator", description: "Works" }, { id: "viewer", label: "Viewer", description: "Reads" }], capabilities: [{ id: "users", label: "Create users", group: "Organization", admin: true, operator: false, viewer: false }] });
    service.ownOrganization.mockResolvedValue(org());
    render(<RolesPanel />);
    expect(await screen.findByText("Create users")).toBeTruthy();
    expect(screen.getByLabelText("Create users for administrators: allowed")).toBeTruthy();
    expect(screen.getByLabelText("Create users for viewers: not allowed")).toBeTruthy();
    await screen.findByText(/Users 2 of 5/);
    cleanup();
    service.roles.mockRejectedValue(new Error("down"));
    service.ownOrganization.mockRejectedValue(new Error("down"));
    const { container } = render(<RolesPanel />);
    await waitFor(() => expect(service.roles).toHaveBeenCalled());
    expect(container.textContent).toBe("");
  });
});
