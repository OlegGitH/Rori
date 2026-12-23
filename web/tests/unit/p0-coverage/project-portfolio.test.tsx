// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { ProjectPortfolioPage } from "@/features/projects/project-portfolio-page";
import type { BackendObjective, BackendProject, BackendRun } from "@/services/backend-types";
import type { ProjectPortfolio } from "@/services/projects";

const control = vi.hoisted(() => ({ selectProject: vi.fn() }));
const projects = vi.hoisted(() => ({ list: vi.fn(), update: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("@/services/projects", () => ({ projectService: projects }));
// Boundaries with their own tests.
vi.mock("@/features/projects/project-access-control", () => ({ ProjectAccessControl: () => null }));
vi.mock("@/features/projects/project-notifications", () => ({ ProjectNotifications: () => null }));
vi.mock("@/features/work/create-work-dialog", () => ({ CreateWorkButton: ({ label }: { label?: string }) => <button type="button">{label ?? "Create work"}</button> }));

const now = "2026-10-25T12:00:00Z";
const project = (id: string, patch: Partial<BackendProject> = {}): BackendProject => ({
  id, ref: `PRJ-${id}`, owner_id: "owner", title: `Project ${id}`, description: `Purpose of ${id}`, status: "active", project_type: "software_delivery",
  development_status: "development", deployment_status: "online", version: "1.2.0", repository_url: "", application_url: "", logs_url: "", created_at: now, updated_at: now, ...patch,
} as BackendProject);
const objective = (id: string, projectID: string, status: BackendObjective["status"]): BackendObjective => ({ id, ref: `OBJ-${id}`, project_id: projectID, title: `Objective ${id}`, description: "", status, created_at: now, updated_at: now });
const run = (id: string, projectID: string, status: BackendRun["status"], updated: string): BackendRun => ({ id, session_id: "s", project_id: projectID, objective_id: null, status, message: `Mission ${id}`, answer: "", error: "", workflow_id: id, created_at: updated, updated_at: updated });
const portfolio = (): ProjectPortfolio => ({
  projects: [project("alpha", { title: "Alpha delivery", application_url: "https://alpha.example.test" }), project("beta", { title: "Beta research", project_type: "research", deployment_status: "failed", development_status: "paused", version: "" })],
  objectives: [objective("1", "alpha", "completed"), objective("2", "alpha", "active"), objective("3", "beta", "active")],
  runs: [run("old", "alpha", "completed", "2026-10-24T10:00:00Z"), run("new", "alpha", "running", "2026-10-25T11:00:00Z"), run("other", "beta", "failed", now)],
});
const metric = (label: string) => screen.getAllByText(label, { exact: true })[0].closest("div.rounded-lg")?.textContent ?? "";
const loaded = () => screen.findByText("Alpha delivery", { selector: "h2" }, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  projects.list.mockResolvedValue(portfolio());
  projects.update.mockImplementation(async (id: string, input: Partial<BackendProject>) => ({ ...portfolio().projects.find((p) => p.id === id)!, ...input }));
  window.history.replaceState(null, "", "/portfolio");
});
afterEach(() => { cleanup(); });

describe("project portfolio", () => {
  it("selects the first persisted project and shows its recorded delivery state", async () => {
    render(<ProjectPortfolioPage />);
    await loaded();
    expect(screen.getByText("2 persisted projects")).toBeDefined();
    expect(metric("Development")).toContain("development");
    expect(metric("Deployment")).toContain("online");
    expect(metric("Version")).toContain("v1.2.0");
    // One of two objectives is completed.
    expect(metric("Objective progress")).toContain("50%");
    const overview = screen.getByText("Delivery overview").closest(".rounded-lg") as HTMLElement;
    expect(within(overview).getByText("Missions").parentElement?.textContent).toContain("2");
    expect(within(overview).getByText("Active").parentElement?.textContent).toContain("1");
  });

  it("honours a project link and keeps the URL in step with selection", async () => {
    window.history.replaceState(null, "", "/portfolio?project=PRJ-beta");
    render(<ProjectPortfolioPage />);
    await screen.findByText("Beta research", { selector: "h2" }, { timeout: 5000 });
    expect(metric("Version")).toContain("Not set");
    expect(metric("Objective progress")).toContain("0%");
    const rail = screen.getByRole("complementary", { name: "Project switcher" });
    fireEvent.click(within(rail).getByText("Alpha delivery").closest("button")!);
    await loaded();
    expect(control.selectProject).toHaveBeenCalledWith("alpha");
    expect(new URL(window.location.href).searchParams.get("project")).toBe("alpha");
  });

  it("filters the project rail by reference, title and purpose", async () => {
    render(<ProjectPortfolioPage />);
    await loaded();
    const rail = screen.getByRole("complementary", { name: "Project switcher" });
    fireEvent.change(screen.getByRole("textbox", { name: "Search projects" }), { target: { value: "purpose of beta" } });
    expect(within(rail).queryByText("Alpha delivery")).toBeNull();
    expect(within(rail).getByText("Beta research")).toBeDefined();
    fireEvent.change(screen.getByRole("textbox", { name: "Search projects" }), { target: { value: "nothing like this" } });
    expect(within(rail).getByText("No matching projects.")).toBeDefined();
  });

  it("shows configured and missing resource links", async () => {
    render(<ProjectPortfolioPage />);
    await loaded();
    fireEvent.click(screen.getByRole("button", { name: /Resources/ }));
    const resources = screen.getByRole("region", { name: "Project resources" });
    expect(within(resources).getByText("Website").closest("a")?.getAttribute("href")).toBe("https://alpha.example.test");
    expect(within(resources).getByText("Repository not configured")).toBeDefined();
    expect(within(resources).getByText("Logs not configured")).toBeDefined();
  });

  it("lists linked missions newest first", async () => {
    render(<ProjectPortfolioPage />);
    await loaded();
    fireEvent.click(screen.getByRole("button", { name: /Activity/ }));
    const missions = screen.getByText("Recent missions").closest(".rounded-lg") as HTMLElement;
    const text = missions.textContent ?? "";
    expect(text.indexOf("Mission new")).toBeLessThan(text.indexOf("Mission old"));
    expect(text).not.toContain("Mission other");
  });

  it("saves edited operations through the form and shows the stored values", async () => {
    render(<ProjectPortfolioPage />);
    await loaded();
    fireEvent.click(screen.getByRole("button", { name: /Edit operations/ }));
    fireEvent.change(screen.getByRole("combobox", { name: "Deployment status" }), { target: { value: "degraded" } });
    fireEvent.change(screen.getByRole("textbox", { name: "Version" }), { target: { value: " 1.3.0 " } });
    fireEvent.change(screen.getByRole("textbox", { name: "Logs URL" }), { target: { value: " https://logs.example.test/alpha " } });
    fireEvent.click(screen.getByRole("button", { name: "Save operations" }));
    await waitFor(() => expect(projects.update).toHaveBeenCalledTimes(1));
    expect(projects.update).toHaveBeenCalledWith("alpha", { development_status: "development", deployment_status: "degraded", version: "1.3.0", repository_url: "", application_url: "https://alpha.example.test", logs_url: "https://logs.example.test/alpha" });
    await waitFor(() => expect(screen.queryByText("Edit project operations")).toBeNull());
    expect(metric("Deployment")).toContain("degraded");
    expect(metric("Version")).toContain("v1.3.0");
  });

  it("keeps the editor open with the error when saving fails", async () => {
    projects.update.mockRejectedValueOnce(new Error("Version conflict"));
    render(<ProjectPortfolioPage />);
    await loaded();
    fireEvent.click(screen.getByRole("button", { name: /Edit operations/ }));
    fireEvent.click(screen.getByRole("button", { name: "Save operations" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Version conflict");
    expect(screen.getByText("Edit project operations")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Close project editor" }));
    expect(screen.queryByText("Edit project operations")).toBeNull();
  });

  it("reports a load failure and offers to create the first project when none exist", async () => {
    projects.list.mockRejectedValueOnce(new Error("Projects unavailable"));
    const view = render(<ProjectPortfolioPage />);
    expect((await screen.findByRole("alert")).textContent).toBe("Projects unavailable");
    view.unmount();
    projects.list.mockResolvedValue({ projects: [], objectives: [], runs: [] });
    render(<ProjectPortfolioPage />);
    expect(await screen.findByText("Create the first project")).toBeDefined();
  });
});
