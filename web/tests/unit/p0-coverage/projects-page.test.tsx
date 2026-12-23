// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { BackendProject, BackendObjective, BackendRun } from "@/services/backend-types";
import type { ProjectPortfolio } from "@/services/projects";
import { ProjectsPage } from "@/features/projects/projects-page";
const service = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), update: vi.fn(), createObjective: vi.fn(), updateObjective: vi.fn() }));
const scope = vi.hoisted(() => vi.fn());
const intake = vi.hoisted(() => ({ projectID: "structured-project" as string | null }));
vi.mock("@/services/projects", () => ({ projectService: service }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => ({ selectProject: scope }) }));
vi.mock("@/features/work/create-work-dialog", () => ({ CreateWorkButton: ({ label, onSaved }: { label?: string; onSaved?: (record: { project_id: string | null }) => void }) => <button onClick={() => onSaved?.({ project_id: intake.projectID })}>{label ?? "New work"}</button> }));
const now = "2026-10-24T12:00:00Z";
function project(id = "alpha", patch: Partial<BackendProject> = {}): BackendProject {
  return { id, ref: `PRJ-${id}`, owner_id: "owner", title: id === "alpha" ? "Alpha research" : "Beta operations", description: "Saved project purpose", status: "active", project_type: "research", development_status: "testing", deployment_status: "not_deployed", version: "1", repository_url: "", application_url: "", logs_url: "", created_at: now, updated_at: now, ...patch };
}
const objective = (id: string, patch: Partial<BackendObjective> = {}): BackendObjective => ({ id, ref: `OBJ-${id}`, project_id: "alpha", title: `Outcome ${id}`, description: "Measured acceptance", status: "active", created_at: now, updated_at: now, ...patch });
const run = (id: string, patch: Partial<BackendRun> = {}): BackendRun => ({ id, session_id: "session", project_id: "alpha", objective_id: null, status: "queued", message: `Mission ${id}`, answer: "", error: "", workflow_id: "workflow", created_at: now, ...patch });
const portfolio = (patch: Partial<ProjectPortfolio> = {}): ProjectPortfolio => ({ projects: [project(), project("beta", { project_type: "operations", status: "completed" })], objectives: [], runs: [], ...patch });
function deferred<T>() { let resolve!: (value: T) => void, reject!: (reason: unknown) => void; const promise = new Promise<T>((ok, fail) => { resolve = ok; reject = fail; }); return { promise, resolve, reject }; }
const projectButton = (title: string) => screen.getByRole("button", { name: `Select project ${title}` });
async function mount(data = portfolio()) { service.list.mockResolvedValueOnce(data); render(<ProjectsPage />); await screen.findByText(`${data.projects.length} tracked`, { exact: true }); await waitFor(() => expect(service.list).toHaveBeenCalled()); }
function createDraft() {
  fireEvent.click(screen.getByRole("button", { name: "Quick project" }));
  fireEvent.change(screen.getByLabelText("Name", { exact: true }), { target: { value: "New workspace" } });
  fireEvent.change(screen.getByLabelText("Purpose", { exact: true }), { target: { value: "Verify durable delivery" } });
  fireEvent.change(screen.getByLabelText("Dashboard type", { exact: true }), { target: { value: "software_delivery" } });
}

beforeEach(() => { vi.resetAllMocks(); window.history.replaceState({}, "", "/projects"); service.list.mockResolvedValue(portfolio()); intake.projectID = "structured-project"; });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("project portfolio user operations", () => {
  it("starts empty while loading, then displays only the returned records", async () => {
    const pending = deferred<ProjectPortfolio>(); service.list.mockReturnValueOnce(pending.promise); render(<ProjectsPage />);
    expect(screen.queryByText("Alpha research")).toBeNull();
    expect(screen.getByText("Loading", { exact: true })).toBeDefined();
    await act(async () => { pending.resolve(portfolio()); });
    await screen.findByRole("button", { name: "Select project Alpha research" });
    expect(projectButton("Beta operations")).toBeDefined();
    expect(screen.getByText("2 tracked", { exact: true })).toBeDefined();
  });

  it("opens a saved project requested by URL without changing global scope", async () => {
    window.history.replaceState({}, "", "/projects?selected=beta"); await mount();
    expect(screen.getByRole("heading", { name: "Beta operations" })).toBeDefined();
    expect(screen.getByRole("link", { name: "Open board" }).getAttribute("href")).toBe("/projects/beta");
    expect(scope).not.toHaveBeenCalled();
  });

  it("never invents a record for a missing requested ID", async () => {
    window.history.replaceState({}, "", "/projects?selected=foreign"); await mount();
    expect(screen.getByRole("link", { name: "Open board" }).getAttribute("href")).toBe("/projects/alpha");
    expect(screen.queryByText("foreign")).toBeNull();
  });

  it("keeps objectives and missions associated with their selected project", async () => {
    await mount(portfolio({ objectives: [objective("one"), objective("two", { project_id: "beta" })], runs: [run("one"), run("two", { project_id: "beta" })] }));
    expect(screen.getByText("Outcome one")).toBeDefined(); expect(screen.queryByText("Outcome two")).toBeNull();
    expect(screen.getByText("Mission one")).toBeDefined(); expect(screen.queryByText("Mission two")).toBeNull();
    fireEvent.click(projectButton("Beta operations"));
    expect(screen.getByText("Outcome two")).toBeDefined(); expect(screen.queryByText("Outcome one")).toBeNull();
    expect(screen.getByText("Mission two")).toBeDefined(); expect(screen.queryByText("Mission one")).toBeNull();
  });

  it("filters the portfolio by reference, purpose, project type and durable state", async () => {
    await mount(); const search = screen.getByPlaceholderText("Search projects…");
    fireEvent.change(search, { target: { value: "PRJ-beta" } });
    expect(screen.queryByRole("button", { name: "Select project Alpha research" })).toBeNull(); expect(projectButton("Beta operations")).toBeDefined();
    fireEvent.change(search, { target: { value: "saved project purpose" } });
    expect(projectButton("Alpha research")).toBeDefined();
    const selects = screen.getAllByRole("combobox");
    fireEvent.change(selects[0], { target: { value: "operations" } });
    expect(screen.queryByRole("button", { name: "Select project Alpha research" })).toBeNull();
    fireEvent.change(selects[1], { target: { value: "active" } });
    expect(screen.getByText("No projects match this view.")).toBeDefined();
    fireEvent.change(selects[0], { target: { value: "all" } }); expect(projectButton("Alpha research")).toBeDefined();
    fireEvent.change(search, { target: { value: "no matching project" } }); expect(screen.getByText("No projects match this view.")).toBeDefined();
  });

  it("switches global scope only when the operator opens that project's dashboard", async () => {
    await mount(); fireEvent.click(projectButton("Beta operations"));
    const dashboard = screen.getByRole("link", { name: "Open project dashboard" });
    expect(dashboard.getAttribute("href")).toBe("/dashboard");
    dashboard.addEventListener("click", event => event.preventDefault()); fireEvent.click(dashboard);
    expect(scope).toHaveBeenCalledWith("beta");
  });

  it("creates a project from an explicit button click and selects its saved ID", async () => {
    await mount(); const saved = project("new", { title: "New workspace", project_type: "software_delivery" }); service.create.mockResolvedValueOnce(saved);
    createDraft(); expect(service.create).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Create project" }));
    await waitFor(() => expect(service.create).toHaveBeenCalledWith({ title: "New workspace", description: "Verify durable delivery", project_type: "software_delivery" }));
    await screen.findByRole("heading", { name: "New workspace" });
    expect(screen.queryByRole("heading", { name: "Create project workspace" })).toBeNull();
    expect(screen.getByRole("link", { name: "Open board" }).getAttribute("href")).toBe("/projects/new");
    fireEvent.click(screen.getByRole("button", { name: "Quick project" }));
    expect((screen.getByLabelText("Name", { exact: true }) as HTMLInputElement).value).toBe("");
  });

  it("does not permit blank project names", async () => {
    await mount(); fireEvent.click(screen.getByRole("button", { name: "Quick project" }));
    expect((screen.getByRole("button", { name: "Create project" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Name", { exact: true }), { target: { value: "  " } });
    expect((screen.getByRole("button", { name: "Create project" }) as HTMLButtonElement).disabled).toBe(true);
    expect(service.create).not.toHaveBeenCalled();
  });

  it.each([new Error("Project denied"), null])("retains the project draft after a rejected save (%s)", async cause => {
    await mount(); service.create.mockRejectedValueOnce(cause); createDraft();
    fireEvent.click(screen.getByRole("button", { name: "Create project" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not create project");
    expect((screen.getByLabelText("Name", { exact: true }) as HTMLInputElement).value).toBe("New workspace");
    expect(screen.queryByRole("heading", { name: "New workspace" })).toBeNull();
  });

  it("disables duplicate saves while project creation is pending", async () => {
    await mount(); const pending = deferred<BackendProject>(); service.create.mockReturnValueOnce(pending.promise); createDraft();
    fireEvent.click(screen.getByRole("button", { name: "Create project" }));
    expect((screen.getByRole("button", { name: "Create project" }) as HTMLButtonElement).disabled).toBe(true);
    await act(async () => { pending.resolve(project("new", { title: "New workspace" })); });
    expect(service.create).toHaveBeenCalledTimes(1);
  });

  it("saves edited fields without changing operations URLs or another project", async () => {
    await mount(); service.update.mockResolvedValueOnce(project("alpha", { title: "Reviewed research", description: "Updated purpose", project_type: "security_operations", status: "completed" }));
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    fireEvent.change(screen.getByLabelText("Name", { exact: true }), { target: { value: "Reviewed research" } });
    fireEvent.change(screen.getByLabelText("Purpose", { exact: true }), { target: { value: "Updated purpose" } });
    fireEvent.change(screen.getByLabelText("Dashboard type", { exact: true }), { target: { value: "security_operations" } });
    fireEvent.change(screen.getByLabelText("Status", { exact: true }), { target: { value: "completed" } });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(service.update).toHaveBeenCalledWith("alpha", { title: "Reviewed research", description: "Updated purpose", status: "completed", project_type: "security_operations" }));
    await screen.findByRole("heading", { name: "Reviewed research" }); expect(projectButton("Beta operations")).toBeDefined();
  });

  it("canceling an edit leaves the saved project untouched", async () => {
    await mount(); fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    fireEvent.change(screen.getByLabelText("Name", { exact: true }), { target: { value: "Unsaved draft" } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(service.update).not.toHaveBeenCalled(); expect(screen.getByRole("heading", { name: "Alpha research" })).toBeDefined();
  });

  it.each([new Error("Edit forbidden"), null])("keeps editing open when the backend rejects the change (%s)", async cause => {
    await mount(); service.update.mockRejectedValueOnce(cause); fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not update project");
    expect(screen.getByRole("heading", { name: "Edit project" })).toBeDefined();
  });

  it.each(["Complete", "Archive"] as const)("persists %s status before changing the view", async action => {
    await mount(); service.update.mockResolvedValueOnce(project("alpha", { status: action === "Complete" ? "completed" : "archived" }));
    fireEvent.click(screen.getByRole("button", { name: action }));
    await waitFor(() => expect(service.update).toHaveBeenCalledWith("alpha", { status: action === "Complete" ? "completed" : "archived" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Complete" })).toBeNull());
  });

  it.each([new Error("State denied"), null])("does not mark a project complete when status persistence fails (%s)", async cause => {
    await mount(); service.update.mockRejectedValueOnce(cause); fireEvent.click(screen.getByRole("button", { name: "Complete" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not update project");
    expect(screen.getByRole("button", { name: "Complete" })).toBeDefined();
  });

  it("adds an objective to the selected project using an explicit click", async () => {
    await mount(); fireEvent.click(projectButton("Beta operations")); service.createObjective.mockResolvedValueOnce(objective("new", { project_id: "beta", title: "Validated release" }));
    fireEvent.change(screen.getByPlaceholderText("Objective title"), { target: { value: "Validated release" } });
    fireEvent.change(screen.getByPlaceholderText("Definition of done"), { target: { value: "Independent verification" } });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    await waitFor(() => expect(service.createObjective).toHaveBeenCalledWith({ project_id: "beta", title: "Validated release", description: "Independent verification" }));
    await screen.findByText("Validated release"); expect((screen.getByPlaceholderText("Objective title") as HTMLInputElement).value).toBe("");
  });

  it.each([new Error("Objective denied"), null])("retains objective input after rejection (%s)", async cause => {
    await mount(); service.createObjective.mockRejectedValueOnce(cause); fireEvent.change(screen.getByPlaceholderText("Objective title"), { target: { value: "Saved outcome" } });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not create objective");
    expect((screen.getByPlaceholderText("Objective title") as HTMLInputElement).value).toBe("Saved outcome");
  });

  it("persists objective completion and updates measurable progress", async () => {
    await mount(portfolio({ objectives: [objective("one"), objective("two", { status: "completed" })] }));
    service.updateObjective.mockResolvedValueOnce(objective("one", { status: "completed" }));
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(service.updateObjective).toHaveBeenCalledWith("one", { status: "completed" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Done" })).toBeNull());
    expect(screen.getAllByText("100%", { exact: true }).length).toBeGreaterThan(0);
  });

  it.each([new Error("Completion denied"), null])("keeps an objective active after failed completion (%s)", async cause => {
    await mount(portfolio({ objectives: [objective("one")] })); service.updateObjective.mockRejectedValueOnce(cause);
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not update objective");
    expect(screen.getByRole("button", { name: "Done" })).toBeDefined();
  });

  it.each([new Error("Projects offline"), null])("loads again after an initial failure without sample records (%s)", async cause => {
    service.list.mockRejectedValueOnce(cause); render(<ProjectsPage />);
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not load projects");
    expect(screen.queryByText("Alpha research")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    await screen.findByRole("heading", { name: "Alpha research" }); expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows at most five recent missions and keeps failed/canceled statuses", async () => {
    await mount(portfolio({ runs: [run("0", { status: "failed" }), run("1", { status: "canceled" }), run("2", { status: "completed" }), run("3"), run("4"), run("5"), run("foreign", { project_id: "beta" })] }));
    expect(screen.getByText("Mission 0")).toBeDefined(); expect(screen.getByText("Mission 4")).toBeDefined();
    expect(screen.queryByText("Mission 5")).toBeNull(); expect(screen.queryByText("Mission foreign")).toBeNull();
    expect(screen.getByText("failed", { exact: true })).toBeDefined(); expect(screen.getByText("canceled", { exact: true })).toBeDefined();
  });

  it("does not let a slow initial list erase a newly saved project", async () => {
    const old = deferred<ProjectPortfolio>(); service.list.mockReturnValueOnce(old.promise); service.create.mockResolvedValueOnce(project("new", { title: "New workspace" }));
    render(<ProjectsPage />); await waitFor(() => expect(service.list).toHaveBeenCalledTimes(1));
    createDraft(); fireEvent.click(screen.getByRole("button", { name: "Create project" }));
    await screen.findByRole("heading", { name: "New workspace" });
    await act(async () => { old.resolve(portfolio()); });
    expect(screen.getByRole("heading", { name: "New workspace" })).toBeDefined();
  });

  it("does not schedule an initial read over a save completed before the first frame", async () => {
    let frame!: FrameRequestCallback;
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => { frame = callback; return 1; });
    vi.stubGlobal("cancelAnimationFrame", vi.fn());
    service.create.mockResolvedValueOnce(project("new", { title: "New workspace" }));
    render(<ProjectsPage />); createDraft(); fireEvent.click(screen.getByRole("button", { name: "Create project" }));
    await screen.findByRole("heading", { name: "New workspace" });
    await act(async () => { frame(0); });
    expect(service.list).not.toHaveBeenCalled();
    expect(screen.getByRole("heading", { name: "New workspace" })).toBeDefined();
  });

  it("ignores an older refresh arriving after a more recent observation", async () => {
    await mount(); const old = deferred<ProjectPortfolio>(); service.list.mockReturnValueOnce(old.promise).mockResolvedValueOnce(portfolio({ projects: [project("new", { title: "New observation" })] }));
    fireEvent.click(screen.getByRole("button", { name: "Refresh" })); fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    await screen.findByRole("heading", { name: "New observation" });
    await act(async () => { old.resolve(portfolio()); });
    expect(screen.getByRole("heading", { name: "New observation" })).toBeDefined();
  });
  it("refreshes and selects the saved project returned by structured work intake", async () => {
    await mount(); service.list.mockResolvedValueOnce(portfolio({ projects: [project(), project("structured-project", { title: "Structured delivery" })] }));
    fireEvent.click(screen.getByRole("button", { name: "New project" }));
    await screen.findByRole("heading", { name: "Structured delivery" });
    expect(service.list).toHaveBeenCalledTimes(2);
  });

  it("uses a valid portfolio fallback when intake returns no project association", async () => {
    await mount(); intake.projectID = null; fireEvent.click(screen.getByRole("button", { name: "New project" }));
    await waitFor(() => expect(service.list).toHaveBeenCalledTimes(2));
    expect(screen.getByRole("link", { name: "Open board" }).getAttribute("href")).toBe("/projects/alpha");
  });

  it("shows an empty durable portfolio without inventing a selectable project", async () => {
    await mount(portfolio({ projects: [] })); expect(screen.getByText("Create your first project")).toBeDefined();
    expect(screen.getByText("No projects yet.")).toBeDefined(); expect(screen.getByRole("button", { name: "Create a project" })).toBeDefined(); expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
  });

  it("shows missing purpose and objective reference fallbacks from the saved record", async () => {
    await mount(portfolio({ projects: [project("alpha", { description: "", status: "archived" })], objectives: [objective("one", { description: "" })] }));
    expect(screen.getByText("No project purpose recorded yet.")).toBeDefined(); expect(screen.getByText("OBJ-one")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Archive" })).toBeNull(); expect(screen.queryByRole("button", { name: "Complete" })).toBeNull();
  });

  it("retains the local quick-project draft when the operator closes and reopens it", async () => {
    await mount(); createDraft(); fireEvent.click(screen.getByRole("button", { name: "Close new project" }));
    expect(service.create).not.toHaveBeenCalled(); fireEvent.click(screen.getByRole("button", { name: "Quick project" }));
    expect((screen.getByLabelText("Name", { exact: true }) as HTMLInputElement).value).toBe("New workspace");
  });

  it("closes editing with the labeled close control without saving", async () => {
    await mount(); fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    fireEvent.click(screen.getByRole("button", { name: "Close edit project" }));
    expect(screen.queryByRole("heading", { name: "Edit project" })).toBeNull(); expect(service.update).not.toHaveBeenCalled();
  });

  it("does not erase a saved status change with an older list response", async () => {
    await mount(); const old = deferred<ProjectPortfolio>(); service.list.mockReturnValueOnce(old.promise);
    fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    service.update.mockResolvedValueOnce(project("alpha", { status: "completed" })); fireEvent.click(screen.getByRole("button", { name: "Complete" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Complete" })).toBeNull());
    await act(async () => { old.resolve(portfolio()); }); expect(screen.queryByRole("button", { name: "Complete" })).toBeNull();
    expect(screen.queryByText("Loading", { exact: true })).toBeNull();
  });

  it("does not remove a newly saved objective when an earlier refresh arrives", async () => {
    await mount(); const old = deferred<ProjectPortfolio>(); service.list.mockReturnValueOnce(old.promise);
    fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    service.createObjective.mockResolvedValueOnce(objective("new", { title: "New saved outcome" }));
    fireEvent.change(screen.getByPlaceholderText("Objective title"), { target: { value: "New saved outcome" } });
    fireEvent.click(screen.getByRole("button", { name: "Add" })); await screen.findByText("New saved outcome");
    await act(async () => { old.resolve(portfolio()); }); expect(screen.getByText("New saved outcome")).toBeDefined();
  });

  it("does not surface a stale refresh failure after a newer successful refresh", async () => {
    await mount(); const old = deferred<ProjectPortfolio>(); service.list.mockReturnValueOnce(old.promise).mockResolvedValueOnce(portfolio());
    fireEvent.click(screen.getByRole("button", { name: "Refresh" })); fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    await waitFor(() => expect(service.list).toHaveBeenCalledTimes(3)); await act(async () => { old.reject(new Error("Old failure")); });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the saved portfolio when a refresh fails and permits another attempt", async () => {
    await mount(); service.list.mockRejectedValueOnce(new Error("Temporary outage")); fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    await screen.findByRole("alert"); expect(projectButton("Alpha research")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Refresh" })); await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  });

});
