// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { UsersPage } from "@/features/system/users-page";
import type { AuthUser, IssuedUserToken, UserToken } from "@/types/auth";

const users = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), update: vi.fn(), tokens: vi.fn(), issue: vi.fn(), revoke: vi.fn() }));
vi.mock("@/services/users", () => ({ userAccessService: users }));

const now = "2026-10-25T12:00:00Z";
const user = (id: string, patch: Partial<AuthUser> = {}): AuthUser => ({ id, name: `User ${id}`, email: `${id}@example.test`, role: "viewer", status: "active", created_at: now, organization_id: "org", active_organization_id: "org", auth_method: "token", permissions: [], ...patch } as AuthUser);
const token = (id: string, patch: Partial<UserToken> = {}): UserToken => ({ id, user_id: "ana", name: `Token ${id}`, expires_at: null, last_used_at: null, revoked_at: null, created_at: now, ...patch });
const loaded = () => screen.findByText("User ana", {}, { timeout: 5000 });
const panel = (title: string) => screen.getByText(title).closest(".rounded-lg") as HTMLElement;

beforeEach(() => {
  vi.resetAllMocks();
  users.list.mockResolvedValue([user("owner", { name: "Owner", role: "admin" }), user("ana", { role: "operator" })]);
  users.tokens.mockResolvedValue([token("old", { last_used_at: now })]);
  users.revoke.mockResolvedValue(undefined);
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("users and access", () => {
  it("lists identities and protects the owner from role and status changes", async () => {
    render(<UsersPage />);
    await loaded();
    expect(screen.getByText("2 identities")).toBeDefined();
    expect((screen.getByRole("combobox", { name: "Owner role" }) as HTMLSelectElement).disabled).toBe(true);
    expect((screen.getByRole("combobox", { name: "Owner status" }) as HTMLSelectElement).disabled).toBe(true);
    expect((screen.getByRole("combobox", { name: "User ana role" }) as HTMLSelectElement).disabled).toBe(false);
  });

  it("creates an identity when the Create identity button is clicked", async () => {
    users.create.mockResolvedValue(user("ben", { name: "Ben Ops", email: "ben@example.test", role: "operator" }));
    render(<UsersPage />);
    await loaded();
    const form = panel("Add user");
    fireEvent.change(within(form).getByPlaceholderText("Full name"), { target: { value: "Ben Ops" } });
    fireEvent.change(within(form).getByPlaceholderText("name@company.com"), { target: { value: "ben@example.test" } });
    fireEvent.change(within(form).getByRole("combobox"), { target: { value: "operator" } });
    fireEvent.click(within(form).getByRole("button", { name: /Create identity/ }));
    await waitFor(() => expect(users.create).toHaveBeenCalledWith({ name: "Ben Ops", email: "ben@example.test", role: "operator" }));
    expect(await screen.findByText("Ben Ops")).toBeDefined();
    expect(screen.getByText("3 identities")).toBeDefined();
    expect((within(form).getByPlaceholderText("Full name") as HTMLInputElement).value).toBe("");
  });

  it("changes a role and reports a rejected status change", async () => {
    users.update.mockResolvedValueOnce(user("ana", { role: "viewer" })).mockRejectedValueOnce(new Error("Last administrator cannot be suspended"));
    render(<UsersPage />);
    await loaded();
    fireEvent.change(screen.getByRole("combobox", { name: "User ana role" }), { target: { value: "viewer" } });
    await waitFor(() => expect((screen.getByRole("combobox", { name: "User ana role" }) as HTMLSelectElement).value).toBe("viewer"));
    expect(users.update).toHaveBeenCalledWith("ana", { role: "viewer" });
    await waitFor(() => expect((screen.getByRole("combobox", { name: "User ana status" }) as HTMLSelectElement).disabled).toBe(false));
    fireEvent.change(screen.getByRole("combobox", { name: "User ana status" }), { target: { value: "suspended" } });
    expect(await screen.findByText("Last administrator cannot be suspended")).toBeDefined();
    expect((screen.getByRole("combobox", { name: "User ana status" }) as HTMLSelectElement).value).toBe("active");
  });

  it("issues a personal token when Issue is clicked and shows the secret once", async () => {
    const issued: IssuedUserToken = { ...token("new", { name: "CI access" }), token: "jv_pat_secret-value" };
    users.issue.mockResolvedValue(issued);
    render(<UsersPage />);
    await loaded();
    fireEvent.click(within(screen.getByText("User ana").closest("div.flex, div") as HTMLElement).queryByRole("button", { name: /Tokens/ }) ?? screen.getAllByRole("button", { name: /Tokens/ })[1]);
    await screen.findByText("Token old");
    const tokens = panel("Personal tokens");
    fireEvent.change(within(tokens).getByPlaceholderText("Token name"), { target: { value: "CI access" } });
    fireEvent.change(within(tokens).getByRole("combobox"), { target: { value: "30" } });
    const before = Date.now();
    fireEvent.click(within(tokens).getByRole("button", { name: /Issue/ }));
    await waitFor(() => expect(users.issue).toHaveBeenCalledTimes(1));
    const [id, input] = users.issue.mock.calls[0];
    expect(id).toBe("ana");
    expect(input.name).toBe("CI access");
    const days = (Date.parse(input.expires_at) - before) / 86_400_000;
    expect(days).toBeGreaterThan(29.9); expect(days).toBeLessThan(30.1);
    expect(await screen.findByText("jv_pat_secret-value")).toBeDefined();
    expect(screen.getByText("Shown once")).toBeDefined();
    expect(within(panel("Personal tokens")).getByText("2 active")).toBeDefined();
  });

  it("omits the expiry for a no-expiry token and copies the secret", async () => {
    users.issue.mockResolvedValue({ ...token("forever"), token: "jv_pat_forever" });
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    render(<UsersPage />);
    await loaded();
    fireEvent.click(screen.getAllByRole("button", { name: /Tokens/ })[1]);
    await screen.findByText("Token old");
    const tokens = panel("Personal tokens");
    fireEvent.change(within(tokens).getByRole("combobox"), { target: { value: "0" } });
    fireEvent.click(within(tokens).getByRole("button", { name: /Issue/ }));
    await waitFor(() => expect(users.issue).toHaveBeenCalledWith("ana", { name: "Browser access", expires_at: undefined }));
    await screen.findByText("jv_pat_forever");
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Copy/ })); });
    expect(writeText).toHaveBeenCalledWith("jv_pat_forever");
    expect(await screen.findByText("Copied")).toBeDefined();
  });

  it("revokes a token and keeps it listed as revoked", async () => {
    render(<UsersPage />);
    await loaded();
    fireEvent.click(screen.getAllByRole("button", { name: /Tokens/ })[1]);
    await screen.findByText("Token old");
    expect(within(panel("Personal tokens")).getByText("1 active")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Revoke Token old" }));
    await waitFor(() => expect(users.revoke).toHaveBeenCalledWith("old"));
    expect(await screen.findByText("Revoked")).toBeDefined();
    expect(within(panel("Personal tokens")).getByText("0 active")).toBeDefined();
  });

  it("shows load, token and issue failures", async () => {
    users.list.mockRejectedValueOnce(new Error("Admin role required"));
    const view = render(<UsersPage />);
    expect(await screen.findByText("Admin role required")).toBeDefined();
    view.unmount();
    users.tokens.mockRejectedValueOnce(new Error("Token store unavailable"));
    render(<UsersPage />);
    await loaded();
    fireEvent.click(screen.getAllByRole("button", { name: /Tokens/ })[1]);
    expect(await screen.findByText("Token store unavailable")).toBeDefined();
    expect(screen.getByText("No personal tokens issued.")).toBeDefined();
    users.issue.mockRejectedValueOnce(new Error("Token limit reached"));
    fireEvent.click(within(panel("Personal tokens")).getByRole("button", { name: /Issue/ }));
    expect(await screen.findByText("Token limit reached")).toBeDefined();
  });
});
