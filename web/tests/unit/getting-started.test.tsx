// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { ConsoleIdentity } from "@/components/shell/console-identity";
import { GettingStarted } from "@/features/dashboard/getting-started";
import { projectIllustration } from "@/features/projects/project-overview-model";
import type { AuthUser } from "@/lib/auth";
import type { Readiness } from "@/types/readiness";

const readiness = (status: "ok" | "blocked"): Readiness => ({ status: "blocked", generated_at: "", checks: [{ key: "providers", label: "Model provider", status, detail: "" }] }) as Readiness;
const current = () => screen.getAllByRole("listitem").find((item) => item.getAttribute("aria-current") === "step")?.textContent;
afterEach(cleanup);

describe("first-run guide", () => {
  it("starts an empty installation at the provider key", () => {
    render(<GettingStarted readiness={readiness("blocked")} runs={0} computers={0} />);
    expect(current()).toContain("Add a model provider key");
    expect(screen.getByRole("link", { name: "Open the credential vault" }).getAttribute("href")).toBe("/settings/vault");
    expect(screen.getByRole("link", { name: "Write your first mission" }).getAttribute("href")).toBe("/missions?launch=1");
    expect(screen.queryByText("Done")).toBeNull();
  });

  it("moves to the mission once a provider test has passed, and leaves when a mission exists", () => {
    const view = render(<GettingStarted readiness={readiness("ok")} runs={0} computers={1} />);
    expect(current()).toContain("Launch a mission");
    expect(screen.getAllByText("Done")).toHaveLength(2);
    view.rerender(<GettingStarted readiness={readiness("ok")} runs={1} computers={0} />);
    expect(screen.queryByText("Get your first result")).toBeNull();
  });

  it("claims nothing before readiness is known and sends members to an administrator", () => {
    const view = render(<GettingStarted readiness={null} runs={0} computers={0} />);
    expect(view.container.childElementCount).toBe(0);
    view.rerender(<ConsoleIdentity.Provider value={{ role: "viewer" } as AuthUser}><GettingStarted readiness={readiness("blocked")} runs={0} computers={0} /></ConsoleIdentity.Provider>);
    expect(screen.getByText(/Ask an administrator/)).toBeDefined();
  });
});

describe("project illustrations", () => {
  it("follow the project type, not its title", () => {
    expect(projectIllustration({ title: "Income radar", project_type: "research" })).toBe("research");
    expect(projectIllustration({ title: "Website", project_type: "general" })).toBe("workspace");
    expect(projectIllustration({ title: "Rori", project_type: "general" })).toBe("control");
  });
});
