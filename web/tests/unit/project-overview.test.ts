import { describe, expect, it } from "vitest";
import { objectiveProgress, projectWebsiteLabel, safeProjectURL } from "../../src/features/projects/project-overview-model";
import { sampleProject } from "../e2e/fixtures/project";

describe("project overview truth and links", () => {
  it("distinguishes missing progress from zero and excludes foreign/archived objectives", () => {
    const objective = { id: "one", ref: "OBJ-1", title: "Goal", description: "", created_at: "", updated_at: "", project_id: sampleProject.id, status: "active" as const };
    expect(objectiveProgress(sampleProject.id, [])).toEqual({ total: 0, completed: 0, percent: null });
    expect(objectiveProgress(sampleProject.id, [objective])).toEqual({ total: 1, completed: 0, percent: 0 });
    expect(objectiveProgress(sampleProject.id, [objective, { ...objective, id: "two", status: "completed" }, { ...objective, id: "foreign", project_id: "other", status: "completed" }, { ...objective, id: "archived", status: "archived" }])).toEqual({ total: 2, completed: 1, percent: 50 });
  });
  it("does not treat a URL as proof of deployment or uptime", () => {
    expect(projectWebsiteLabel(sampleProject)).toBe("online · recorded");
    expect(projectWebsiteLabel({ ...sampleProject, deployment_status: "not_deployed" })).toBe("Link saved · not deployed");
    expect(projectWebsiteLabel({ ...sampleProject, application_url: "" })).toBe("No website link");
  });
  it("rejects executable schemes, embedded credentials and invalid links", () => {
    for (const link of ["javascript:alert(1)", "data:text/html,unsafe", "https://user:secret@example.com", "/relative", "invalid"]) expect(safeProjectURL(link)).toBeNull();
    expect(safeProjectURL("http://127.0.0.1:3100/atlas")).toBe("http://127.0.0.1:3100/atlas");
    expect(safeProjectURL("https://example.com/research#latest")).toBe("https://example.com/research#latest");
  });
});
