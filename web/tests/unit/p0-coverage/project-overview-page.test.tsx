// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { BackendObjective, BackendProject } from "@/services/backend-types";
import type { ProjectPortfolio } from "@/services/projects";

const service = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock("@/services/projects", () => ({ projectService: service }));
vi.mock("next/image", () => ({ default: () => null }));
vi.mock("@/features/projects/project-access-control", () => ({ ProjectAccessControl: () => null }));
vi.mock("@/features/work/create-work-dialog", () => ({
  CreateWorkButton: ({ label, onSaved }: { label?: string; onSaved?: () => void }) => <button type="button" onClick={() => onSaved?.()}>{label ?? "Create work"}</button>,
}));
import { ProjectOverviewPage } from "@/features/projects/project-overview-page";

const now = "2026-11-01T12:00:00Z";
function project(id: string, patch: Partial<BackendProject> = {}): BackendProject {
  return { id, ref: `PRJ-${id}`, owner_id: "owner", title: `Project ${id}`, description: `About ${id}`, status: "active", project_type: "software_delivery", development_status: "planning", deployment_status: "not_deployed", version: "", repository_url: "", application_url: "", logs_url: "", created_at: now, updated_at: now, ...patch };
}
const objective = (id: string, projectID: string, status: BackendObjective["status"]): BackendObjective => ({ id, ref: `OBJ-${id}`, project_id: projectID, title: `Outcome ${id}`, description: "", status, created_at: now, updated_at: now });
const portfolio = (projects: BackendProject[], objectives: BackendObjective[] = []): ProjectPortfolio => ({ projects, objectives, runs: [] });
const stat = (label: string) => screen.getByText(label).parentElement!.querySelector("b")!.textContent;

beforeEach(() => { vi.resetAllMocks(); });
afterEach(cleanup);

describe("project overview", () => {
  it("shows a loading state first and then only the records the backend returned", async () => {
    let resolve!: (value: ProjectPortfolio) => void;
    service.list.mockReturnValueOnce(new Promise<ProjectPortfolio>((ok) => { resolve = ok; }));
    render(<ProjectOverviewPage />);
    expect(screen.getByRole("status").textContent).toContain("Loading your project overview");
    expect(screen.queryByRole("article")).toBeNull();
    expect(stat("Projects")).toBe("—");
    await act(async () => { resolve(portfolio([project("a"), project("b")])); });
    expect(await screen.findAllByRole("article")).toHaveLength(2);
    expect(stat("Projects")).toBe("2");
  });

  it("counts a website link only when it is a plain web address, never a script or credentialed URL", async () => {
    service.list.mockResolvedValue(portfolio([
      project("safe", { application_url: "https://app.example.com/home", deployment_status: "online" }),
      project("script", { application_url: "javascript:alert(1)" }),
      project("creds", { application_url: "https://user:pass@app.example.com" }),
      project("none"),
    ]));
    render(<ProjectOverviewPage />);
    await screen.findAllByRole("article");
    expect(stat("Website links")).toBe("1");
    const safe = within(screen.getByRole("article", { name: "Project safe project card" }));
    expect(safe.getByRole("link", { name: /Open website/, hidden: true }).getAttribute("href")).toBe("https://app.example.com/home");
    for (const id of ["script", "creds", "none"]) {
      const unsafe = within(screen.getByRole("article", { name: `Project ${id} project card` }));
      expect(unsafe.queryByRole("link", { name: /Open website/, hidden: true })).toBeNull();
      expect(unsafe.getByText("Website link not configured")).toBeTruthy();
      expect(unsafe.getByText("No website link")).toBeTruthy();
    }
  });

  it("filters by status and by reference or description without changing the underlying counts", async () => {
    service.list.mockResolvedValue(portfolio([
      project("live", { status: "active", description: "Customer portal" }),
      project("done", { status: "completed", development_status: "review" }),
      project("old", { status: "archived", title: "Retired experiment" }),
    ]));
    render(<ProjectOverviewPage />);
    await screen.findAllByRole("article");
    expect(screen.getAllByRole("article")).toHaveLength(3);
    fireEvent.change(screen.getByLabelText("Project status filter"), { target: { value: "archived" } });
    expect(screen.getAllByRole("article").map((a) => a.getAttribute("aria-label"))).toEqual(["Retired experiment project card"]);
    fireEvent.change(screen.getByLabelText("Project status filter"), { target: { value: "all" } });
    fireEvent.change(screen.getByLabelText("Search project overview"), { target: { value: "  CUSTOMER portal " } });
    expect(screen.getAllByRole("article")).toHaveLength(1);
    fireEvent.change(screen.getByLabelText("Search project overview"), { target: { value: "PRJ-done" } });
    expect(screen.getAllByRole("article")).toHaveLength(1);
    expect(stat("Projects")).toBe("3");
    expect(stat("In review")).toBe("1");
    expect(stat("Completed projects")).toBe("1");
    fireEvent.change(screen.getByLabelText("Search project overview"), { target: { value: "no such thing" } });
    expect(screen.getByText("No matching projects")).toBeTruthy();
  });

  it("says plainly when no project exists at all, which differs from a filter with no match", async () => {
    service.list.mockResolvedValue(portfolio([]));
    render(<ProjectOverviewPage />);
    expect(await screen.findByText("No projects saved yet")).toBeTruthy();
    expect(screen.queryByText("No matching projects")).toBeNull();
  });

  it("reports objective progress only from tracked, non-archived objectives", async () => {
    service.list.mockResolvedValue(portfolio([project("p"), project("q")], [
      objective("1", "p", "completed"), objective("2", "p", "active"), objective("3", "p", "archived"), objective("4", "other", "completed"),
    ]));
    render(<ProjectOverviewPage />);
    await screen.findAllByRole("article");
    const tracked = within(screen.getByRole("article", { name: "Project p project card" }));
    expect(tracked.getByText("50%")).toBeTruthy();
    expect(tracked.getByText("1 of 2 objectives completed")).toBeTruthy();
    const untracked = within(screen.getByRole("article", { name: "Project q project card" }));
    expect(untracked.getByText("Not tracked")).toBeTruthy();
    expect(untracked.getByText("No active or completed objectives saved")).toBeTruthy();
  });

  it("offers New project and reloads the list after one is saved", async () => {
    service.list.mockResolvedValue(portfolio([project("a")]));
    render(<ProjectOverviewPage />);
    await screen.findAllByRole("article");
    expect(service.list).toHaveBeenCalledTimes(1);
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "New project" })); });
    await waitFor(() => expect(service.list).toHaveBeenCalledTimes(2));
  });

  it("keeps the last good records and says so when a refresh fails, and recovers on the next success", async () => {
    service.list.mockResolvedValueOnce(portfolio([project("a")])).mockRejectedValueOnce(new Error("backend down")).mockResolvedValueOnce(portfolio([project("a"), project("b")]));
    render(<ProjectOverviewPage />);
    await screen.findAllByRole("article");
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "Refresh projects" })); });
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("backend down");
    expect(alert.textContent).toContain("Showing the last loaded records");
    expect(screen.getAllByRole("article")).toHaveLength(1);
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "Refresh projects" })); });
    await waitFor(() => expect(screen.getAllByRole("article")).toHaveLength(2));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("explains a first-load failure without showing any invented records", async () => {
    service.list.mockRejectedValue(new Error("unauthorized"));
    render(<ProjectOverviewPage />);
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Projects could not be loaded");
    expect(screen.queryByRole("article")).toBeNull();
  });
});
