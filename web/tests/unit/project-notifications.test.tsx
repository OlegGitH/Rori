// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { AuthUser } from "@/lib/auth";
import type { NotificationChannel, NotificationChannelList } from "@/services/project-notifications";

const context = vi.hoisted(() => ({ user: null as AuthUser | null }));
const service = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), update: vi.fn(), remove: vi.fn(), test: vi.fn() }));
vi.mock("@/components/shell/console-identity", () => ({ useConsoleIdentity: () => context.user }));
vi.mock("@/services/project-notifications", async (importOriginal) => ({ ...await importOriginal<typeof import("@/services/project-notifications")>(), projectNotifications: service }));
import { ProjectNotifications } from "@/features/projects/project-notifications";

const identity = (role: AuthUser["role"], permissions: string[]): AuthUser => ({ id: "u", name: "U", email: "u@example.test", role, permissions, status: "active", created_at: "", organization_id: "org", active_organization_id: "org", auth_method: "test" });
const channel = (over: Partial<NotificationChannel> = {}): NotificationChannel => ({ id: "c1", ref: "NCH-001", project_id: "p1", kind: "webhook", name: "Ops hook", target: "https://hooks.example.com/rori",
  categories: ["approvals", "attention"], status: "active", min_interval_seconds: 0, has_secret: true, consecutive_failures: 0, last_status: "", last_delivery_at: null, next_attempt_at: null, ...over });
const list = (channels: NotificationChannel[], kinds: NotificationChannelList["kinds"] = ["telegram", "webhook", "api_call"]): NotificationChannelList => ({ channels, kinds,
  categories: ["tasks", "providers", "approvals", "security", "attention"], default_categories: ["approvals", "security", "attention"], default_intervals: { email: 300, telegram: 60, webhook: 0, api_call: 0 } });

beforeEach(() => { vi.resetAllMocks(); context.user = identity("admin", ["admin"]); service.list.mockResolvedValue(list([channel()])); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("project notification channels", () => {
  it("shows channels to everyone but lets only an administrator change them", async () => {
    context.user = identity("operator", ["read", "write"]);
    render(<ProjectNotifications projectID="p1" />);
    expect(await screen.findByText("Ops hook")).toBeTruthy();
    expect(screen.queryByText("Add channel")).toBeNull();
    expect(screen.queryByText("Send test")).toBeNull();
    expect(screen.getByText(/Only an administrator can change channels/)).toBeTruthy();
  });

  it("offers email only when the installation can send it", async () => {
    render(<ProjectNotifications projectID="p1" />);
    fireEvent.click(await screen.findByText("Add channel"));
    expect(screen.queryByRole("radio", { name: "Email" })).toBeNull();
    expect(screen.getByText(/Email is unavailable until an administrator configures a mail server/)).toBeTruthy();
    cleanup();
    service.list.mockResolvedValue(list([], ["email", "telegram", "webhook", "api_call"]));
    render(<ProjectNotifications projectID="p1" />);
    fireEvent.click(await screen.findByText("Add channel"));
    expect(screen.getByRole("radio", { name: "Email" })).toBeTruthy();
  });

  it("creates a webhook with the chosen categories and shows its signing secret once", async () => {
    service.list.mockResolvedValue(list([]));
    service.create.mockResolvedValue({ channel: channel({ name: "Billing" }), secret: "whsec_abc123" });
    render(<ProjectNotifications projectID="p1" />);
    fireEvent.click(await screen.findByText("Add channel"));
    fireEvent.click(screen.getByRole("radio", { name: "Webhook" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: " Billing " } });
    fireEvent.change(screen.getByLabelText("Endpoint (HTTPS)"), { target: { value: "https://hooks.example.com/rori" } });
    fireEvent.click(screen.getByLabelText("Task and run progress"));
    fireEvent.click(screen.getByLabelText("Security events"));
    fireEvent.click(screen.getAllByText("Add channel").at(-1)!);
    await waitFor(() => expect(service.create).toHaveBeenCalledTimes(1));
    expect(service.create).toHaveBeenCalledWith("p1", { kind: "webhook", name: "Billing", config: { url: "https://hooks.example.com/rori" }, categories: ["approvals", "attention", "tasks"], min_interval_seconds: 0 });
    expect(await screen.findByText("whsec_abc123")).toBeTruthy();
    fireEvent.click(screen.getByText("I have stored it"));
    expect(screen.queryByText("whsec_abc123")).toBeNull();
  });

  it("sends a Telegram bot token only as the secret and recipients as a list", async () => {
    service.list.mockResolvedValue(list([], ["email", "telegram", "webhook", "api_call"]));
    service.create.mockResolvedValue({ channel: channel({ kind: "telegram", name: "Chat" }) });
    render(<ProjectNotifications projectID="p1" />);
    fireEvent.click(await screen.findByText("Add channel"));
    fireEvent.click(screen.getByRole("radio", { name: "Telegram" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Chat" } });
    fireEvent.change(screen.getByLabelText("Chat ID or @channel"), { target: { value: "-100123" } });
    fireEvent.change(screen.getByLabelText("Bot token"), { target: { value: "123456789:" + "A".repeat(35) } });
    fireEvent.click(screen.getAllByText("Add channel").at(-1)!);
    await waitFor(() => expect(service.create).toHaveBeenCalled());
    expect(service.create.mock.calls[0][1]).toMatchObject({ kind: "telegram", config: { chat_id: "-100123" }, secret: "123456789:" + "A".repeat(35), min_interval_seconds: 60 });
    expect(JSON.stringify(service.create.mock.calls[0][1].config)).not.toContain("123456789:");
  });

  it("reports a failed test and a failing channel", async () => {
    service.list.mockResolvedValue(list([channel({ consecutive_failures: 3, last_status: "HTTP 502" })]));
    service.test.mockResolvedValue({ ok: false, status: "HTTP 502" });
    render(<ProjectNotifications projectID="p1" />);
    expect(await screen.findByText(/Failing — HTTP 502; retrying/)).toBeTruthy();
    fireEvent.click(screen.getByText("Send test"));
    expect(await screen.findByRole("alert")).toHaveProperty("textContent", expect.stringContaining("Test failed: HTTP 502"));
  });

  it("pauses a channel and asks twice before removing one", async () => {
    service.update.mockResolvedValue({ channel: channel({ status: "paused" }) });
    service.remove.mockResolvedValue({ id: "c1" });
    render(<ProjectNotifications projectID="p1" />);
    fireEvent.click(await screen.findByText("Pause"));
    await waitFor(() => expect(service.update).toHaveBeenCalledWith("p1", "c1", { status: "paused" }));
    fireEvent.click(await screen.findByText("Remove"));
    expect(service.remove).not.toHaveBeenCalled();
    fireEvent.click(screen.getByText("Confirm remove"));
    await waitFor(() => expect(service.remove).toHaveBeenCalledWith("p1", "c1"));
  });

  it("surfaces the reason the backend refused a channel", async () => {
    service.list.mockResolvedValue(list([]));
    service.create.mockRejectedValue(new Error("invalid input: url must use https"));
    render(<ProjectNotifications projectID="p1" />);
    fireEvent.click(await screen.findByText("Add channel"));
    fireEvent.click(screen.getByRole("radio", { name: "Webhook" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Hook" } });
    fireEvent.change(screen.getByLabelText("Endpoint (HTTPS)"), { target: { value: "https://example.com" } });
    fireEvent.click(screen.getAllByText("Add channel").at(-1)!);
    expect(await screen.findByText(/url must use https/)).toBeTruthy();
  });
});

describe("notification channel service", () => {
  it("uses the project-scoped routes and surfaces backend errors", async () => {
    const { projectNotifications: realService } = await vi.importActual<typeof import("@/services/project-notifications")>("@/services/project-notifications");
    const fetchMock = vi.fn().mockImplementation(async () => Response.json({ channel: {} }));
    vi.stubGlobal("fetch", fetchMock);
    await realService.update("p 1", "c/1", { status: "paused" });
    expect(fetchMock.mock.calls[0][0]).toBe("/api/control-plane/projects/p%201/notification-channels/c%2F1");
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: "PATCH", body: JSON.stringify({ status: "paused" }) });
    await realService.test("p1", "c1");
    expect(fetchMock.mock.calls[1][0]).toBe("/api/control-plane/projects/p1/notification-channels/c1/test");
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ error: "Forbidden by role" }, { status: 403 })));
    await expect(realService.remove("p1", "c1")).rejects.toThrow("Forbidden by role");
  });
});
