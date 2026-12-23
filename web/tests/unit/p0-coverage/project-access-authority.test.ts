import { beforeEach, describe, expect, it, vi } from "vitest";
import { isValidElement, type ReactNode } from "react";
import type { AuthUser } from "@/lib/auth";
import type { ProjectSiteAccess } from "@/services/project-site-access";

const context = vi.hoisted(() => ({
  user: null as AuthUser | null,
  states: [] as unknown[], cursor: 0,
  get: vi.fn(), set: vi.fn(),
}));
// Exercise event handlers without a browser. State survives explicit renders;
// policy loading is deliberately stubbed so tests never touch the network.
vi.mock("react", async importOriginal => ({
  ...await importOriginal<typeof import("react")>(),
  useCallback: (callback: unknown) => callback,
  useEffect: () => {},
  useState(initial: unknown) {
    const index = context.cursor++;
    if (!(index in context.states)) context.states[index] = initial;
    return [context.states[index], (value: unknown) => { context.states[index] = value; }];
  },
}));
vi.mock("@/components/shell/console-identity", () => ({ useConsoleIdentity: () => context.user }));
vi.mock("@/services/project-site-access", () => ({ projectSiteAccessService: { get: context.get, set: context.set } }));
import { ProjectAccessControl } from "@/features/projects/project-access-control";

type NodeProps = { children?: ReactNode; role?: string; disabled?: boolean; "aria-checked"?: boolean; onClick?: () => unknown };
function elements(node: ReactNode): Array<React.ReactElement<NodeProps>> {
  if (Array.isArray(node)) return node.flatMap(elements);
  if (!isValidElement<NodeProps>(node)) return [];
  return [node, ...elements(node.props.children)];
}
function render() { context.cursor = 0; return elements(ProjectAccessControl({ projectID: "selected-project" })); }
function switchControl() { return render().find(node => node.props.role === "switch")!; }
function button(text: string) { return render().find(node => node.type === "button" && node.props.children === text)!; }
function identity(role: AuthUser["role"], permissions: string[]): AuthUser {
  return { id: "user", name: "User", email: "user@example.test", role, permissions, status: "active", created_at: "", organization_id: "org", active_organization_id: "org", auth_method: "test" };
}
const policy: ProjectSiteAccess = { project_id: "selected-project", require_auth: true, version: 7, updated_at: "2026-10-22T12:00:00Z", updated_by: "owner" };
const settle = async () => { await Promise.resolve(); await Promise.resolve(); await Promise.resolve(); };
beforeEach(() => { vi.resetAllMocks(); context.user = identity("admin", ["admin"]); context.states = []; context.cursor = 0; });

describe("website access authority boundaries", () => {
  it("defaults to sign-in required and disables mutation while policy is unknown", () => {
    expect(switchControl().props).toMatchObject({ "aria-checked": true, disabled: true });
    switchControl().props.onClick?.();
    expect(context.set).not.toHaveBeenCalled();
    expect(button("Make website public")).toBeUndefined();
  });

  it.each([
    ["viewer", ["admin"]], ["operator", ["admin"]], ["admin", []], ["admin", ["projects:read"]],
  ] as const)("requires both administrator role and permission: %s / %j", async (role, permissions) => {
    context.user = identity(role, [...permissions]);
    // Even a forced handler invocation on a public policy must not grant writes.
    context.states = [{ ...policy, require_auth: false }];
    expect(switchControl().props.disabled).toBe(true);
    switchControl().props.onClick?.(); await settle();
    expect(context.set).not.toHaveBeenCalled();
  });

  it("does not allow an absent identity to change an already loaded public policy", async () => {
    context.user = null; context.states = [{ ...policy, require_auth: false }];
    switchControl().props.onClick?.(); await settle();
    expect(switchControl().props.disabled).toBe(true);
    expect(context.set).not.toHaveBeenCalled();
  });

  it("requires a separate confirmation before publishing and binds the write to saved version and project", async () => {
    context.states = [policy]; context.set.mockResolvedValue({ ...policy, require_auth: false, version: 8 });
    expect(switchControl().props.disabled).toBe(false);
    switchControl().props.onClick?.();
    expect(context.set).not.toHaveBeenCalled();
    button("Make website public").props.onClick?.(); await settle();
    expect(context.set).toHaveBeenCalledExactlyOnceWith("selected-project", false, 7, expect.any(String));
    expect(switchControl().props["aria-checked"]).toBe(false);
    expect(button("Make website public")).toBeUndefined();
  });

  it("allows cancellation of publication without making a write", () => {
    context.states = [policy]; switchControl().props.onClick?.();
    button("Keep private").props.onClick?.();
    expect(button("Make website public")).toBeUndefined();
    expect(switchControl().props["aria-checked"]).toBe(true);
    expect(context.set).not.toHaveBeenCalled();
  });

  it("keeps a failed write visible and reloads the saved policy rather than assuming success", async () => {
    context.states = [{ ...policy, require_auth: false }];
    context.set.mockRejectedValue(new Error("Policy version conflict")); context.get.mockResolvedValue(policy);
    switchControl().props.onClick?.(); await settle();
    expect(context.set).toHaveBeenCalledExactlyOnceWith("selected-project", true, 7, expect.any(String));
    expect(context.get).toHaveBeenCalledExactlyOnceWith("selected-project");
    expect(switchControl().props).toMatchObject({ "aria-checked": true, disabled: false });
    const alert = render().find(node => node.props.role === "alert");
    expect(alert?.props.children).toContain("Policy version conflict");
  });

  it("blocks another write while an existing policy change is in flight", () => {
    context.states = [{ ...policy, require_auth: false }]; context.set.mockReturnValue(new Promise(() => {}));
    switchControl().props.onClick?.();
    expect(switchControl().props.disabled).toBe(true);
    switchControl().props.onClick?.();
    expect(context.set).toHaveBeenCalledTimes(1);
  });
});
