// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, renderHook, screen, waitFor, within } from "@testing-library/react";
import { EventCenter } from "@/features/notifications/event-center";
import { EventRow } from "@/features/notifications/event-row";
import { NotificationBell } from "@/features/notifications/notification-bell";
import { notificationsUpdated, useEventFeed } from "@/features/notifications/use-event-feed";
import type { EventFeed, FeedEvent } from "@/services/notifications";

const service = vi.hoisted(() => ({ feed: vi.fn(), read: vi.fn(), preferences: vi.fn() }));
vi.mock("@/services/notifications", async (importOriginal) => ({ ...(await importOriginal<typeof import("@/services/notifications")>()), notificationService: service }));

const event = (id: string, patch: Partial<FeedEvent> = {}): FeedEvent => ({ id, run_id: "", sequence: null, type: "run.completed", actor: "jarvis", record_id: `rec-${id}`, outcome: "succeeded", created_at: "2026-10-25T12:00:00Z", category: "tasks", read: false, project_id: "", project_ref: "", project_title: "", work_id: "", work_ref: "", work_title: "", job_id: "", job_ref: "", model: "", credential_ref: "", credential_label: "", input_tokens: null, output_tokens: null, cost_usd: null, cost_estimated: null, reserved_usd: null, ...patch });
const feed = (items: FeedEvent[], patch: Partial<EventFeed> = {}): EventFeed => ({ items, unread_count: items.filter((item) => !item.read).length, preferences: { categories: ["tasks", "approvals"] }, next_before: "cursor-2", has_more: false, as_of: "2026-10-25T12:00:00Z", ...patch });
const article = (id: string) => document.querySelector(`[data-event-id="${id}"]`) as HTMLElement;

beforeEach(() => {
  vi.resetAllMocks();
  service.feed.mockResolvedValue(feed([event("1")]));
  service.read.mockResolvedValue({ read: true });
  service.preferences.mockResolvedValue({ categories: [] });
});
afterEach(() => { cleanup(); vi.useRealTimers(); });

describe("event row", () => {
  it("shows provenance, scope, routing and usage for a provider attempt", () => {
    const onRead = vi.fn();
    render(<EventRow onRead={onRead} event={event("9", { type: "model.completed", category: "providers", run_id: "run/1", sequence: 4, project_id: "p 1", project_ref: "PRJ-1", project_title: "Rori", work_id: "w1", work_ref: "WRK-1", work_title: "Ship", job_id: "j1", job_ref: "JOB-1", model: "openai::alpha", credential_ref: "environment:openai", input_tokens: 1200, output_tokens: 30, cost_usd: 0.012, cost_estimated: true, routing_routes: { research: ["apinex::a", "openai::alpha"] }, alien_task_id: "t1", alien_task_ref: "ALT-1", alien_task_title: "Review" })} />);
    const row = article("9");
    expect(within(row).getByRole("heading").textContent).toBe("Provider usage recorded");
    expect(within(row).getByText("Event #9 · jarvis · model.completed · succeeded · run sequence 4")).toBeDefined();
    expect(within(row).getByRole("link", { name: "PRJ-1 · Rori" }).getAttribute("href")).toBe("/projects/p%201");
    expect(within(row).getByText("Alien task ID: t1")).toBeDefined();
    expect(within(row).getByText("WRK-1 · Ship · Specialist JOB-1")).toBeDefined();
    expect(within(row).getByText("Work ID: w1 Job ID: j1")).toBeDefined();
    expect(row.textContent).toContain("research: apinex::a → openai::alpha");
    expect(within(row).getByText("Environment credential · openai")).toBeDefined();
    expect(within(row).getByText("1,200 input + 30 output tokens · conservative estimate $0.0120")).toBeDefined();
    expect(within(row).getByRole("link", { name: "Inspect models" })).toBeDefined();
    expect(within(row).getByText("Record / step: rec-9")).toBeDefined();
    expect(within(row).getByLabelText("Unread")).toBeDefined();
    fireEvent.click(within(row).getByRole("link", { name: /Run run\/1/ }));
    fireEvent.click(within(row).getByRole("button", { name: /Mark read/ }));
    expect(onRead.mock.calls).toEqual([["9"], ["9"]]);
  });

  it("keeps compact rows short and does not re-mark read events", () => {
    const onRead = vi.fn();
    render(<EventRow compact onRead={onRead} event={event("5", { read: true, type: "approval.requested", category: "approvals", run_id: "r5", model: "gemini::beta" })} />);
    const row = article("5");
    expect(within(row).queryByText(/credential/i)).toBeNull();
    expect(within(row).queryByLabelText("Unread")).toBeNull();
    expect(within(row).queryByRole("button", { name: /Mark read/ })).toBeNull();
    expect(within(row).getByRole("link", { name: "Review approvals" })).toBeDefined();
    fireEvent.click(within(row).getByRole("link", { name: /Run r5/ }));
    expect(onRead).not.toHaveBeenCalled();
  });

  it.each([
    [{ type: "run.failed" }, "text-bad"],
    [{ type: "security.finding", category: "security" }, "text-warn"],
    [{ type: "run.completed" }, "text-ok"],
    [{ type: "alien.task_claimed", category: "alien" }, "text-info"],
  ])("colours %o by tone", (patch, tone) => {
    render(<EventRow event={event("t", patch)} />);
    expect(article("t").querySelector("span.grid")?.className).toContain(tone);
  });

  it("describes usage without a model and records without a run", () => {
    render(<EventRow event={event("u", { type: "model.failed", category: "attention" })} />);
    expect(within(article("u")).getByText("Provider usage unreported. A failed request can still consume quota.")).toBeDefined();
    expect(within(article("u")).getByText("Record: rec-u")).toBeDefined();
    expect(within(article("u")).queryByRole("link")).toBeNull();
  });
});

describe("event feed hook", () => {
  it("polls the newest page every 15 seconds and on update signals, but not history pages", async () => {
    vi.useFakeTimers();
    const { result, rerender } = renderHook(({ before }) => useEventFeed({ limit: 5, before }), { initialProps: { before: "" } });
    expect(result.current.loading).toBe(true);
    await act(async () => { await vi.advanceTimersByTimeAsync(0); });
    expect(result.current.data?.items).toHaveLength(1);
    await act(async () => { await vi.advanceTimersByTimeAsync(15_000); });
    expect(service.feed).toHaveBeenCalledTimes(2);
    await act(async () => { notificationsUpdated(); await vi.advanceTimersByTimeAsync(0); });
    expect(service.feed).toHaveBeenCalledTimes(3);
    rerender({ before: "cursor" });
    expect(result.current.data).toBeUndefined();
    await act(async () => { await vi.advanceTimersByTimeAsync(45_000); });
    expect(service.feed).toHaveBeenCalledTimes(4);
    expect(service.feed).toHaveBeenLastCalledWith({ limit: 5, before: "cursor" });
  });

  it("keeps the last feed and reports errors", async () => {
    service.feed.mockResolvedValueOnce(feed([event("1")])).mockRejectedValueOnce(new Error("Feed timeout"));
    const { result } = renderHook(() => useEventFeed({}));
    await waitFor(() => expect(result.current.data).toBeDefined());
    act(() => result.current.refresh());
    await waitFor(() => expect(result.current.error).toBe("Feed timeout"));
    expect(result.current.data?.items).toHaveLength(1);
    expect(result.current.loading).toBe(false);
  });
});

describe("notification bell", () => {
  it("counts unread events, opens the tray and marks one read", async () => {
    service.feed.mockResolvedValue(feed([event("1", { type: "approval.requested", category: "approvals" })], { unread_count: 120 }));
    render(<NotificationBell />);
    const bell = await screen.findByRole("button", { name: "Notifications · 120 unread" });
    expect(bell.textContent).toBe("99+");
    fireEvent.click(bell);
    const tray = screen.getByRole("dialog", { name: "Notifications" });
    expect(within(tray).getByText("120 unread · organization-wide events · your read state")).toBeDefined();
    fireEvent.click(within(tray).getByRole("button", { name: /Mark read/ }));
    await waitFor(() => expect(service.read).toHaveBeenCalledWith(["1"]));
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("announces newly arrived events and lets the notice open or dismiss", async () => {
    service.feed.mockResolvedValueOnce(feed([event("1")], { as_of: "2026-10-25T12:00:00Z" }))
      .mockResolvedValueOnce(feed([event("2", { type: "run.failed", created_at: "2026-10-25T12:00:05Z" }), event("1")], { as_of: "2026-10-25T12:00:10Z" }))
      .mockResolvedValueOnce(feed([event("4", { created_at: "2026-10-25T12:00:20Z" }), event("3", { created_at: "2026-10-25T12:00:20Z" }), event("2"), event("1")], { as_of: "2026-10-25T12:00:30Z" }));
    render(<NotificationBell />);
    await screen.findByRole("button", { name: "Notifications · 1 unread" });
    act(() => notificationsUpdated());
    const notice = await screen.findByText("1 new event · Task failed");
    fireEvent.click(notice);
    expect(screen.getByRole("dialog", { name: "Notifications" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Close notifications" }));
    act(() => notificationsUpdated());
    expect(await screen.findByText("2 new events · Task completed")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Dismiss notification notice" }));
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("shows feed errors, failed reads and an empty tray", async () => {
    service.feed.mockRejectedValueOnce(new Error("Feed offline"));
    render(<NotificationBell />);
    const bell = await screen.findByRole("button", { name: "Notifications unavailable" });
    expect(bell.textContent).toBe("!");
    fireEvent.click(bell);
    expect(screen.getByRole("alert").textContent).toBe("Feed offline Previous counts may be stale.");
    cleanup();
    service.read.mockRejectedValueOnce(new Error("nope"));
    render(<NotificationBell />);
    fireEvent.click(screen.getByRole("button", { name: "Notifications" }));
    expect(screen.getByText("Loading important events…")).toBeDefined();
    fireEvent.click(await screen.findByRole("button", { name: /Mark read/ }));
    await waitFor(() => expect(service.read).toHaveBeenCalled());
    fireEvent.click(screen.getByRole("button", { name: "Close notifications" }));
    expect(await screen.findByText("Could not mark this event read. Open the notification center to retry.")).toBeDefined();
    cleanup();
    service.feed.mockResolvedValue(feed([]));
    render(<NotificationBell />);
    fireEvent.click(await screen.findByRole("button", { name: "Notifications · 0 unread" }));
    expect(screen.getByText("You’re caught up for your enabled event categories.")).toBeDefined();
  });
});

describe("event center", () => {
  it("switches between the timeline and important events and filters the feed", async () => {
    render(<EventCenter initialRunID="run-7" />);
    await screen.findByText(/1 loaded/);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Event Timeline");
    expect(service.feed).toHaveBeenLastCalledWith({ project_id: "", run_id: "run-7", type: "", notifications: false, unread: false, before: "", limit: 50 });
    fireEvent.click(screen.getByRole("button", { name: /Important events/ }));
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Notification Center");
    expect(screen.getByRole("heading", { name: "Important event inbox" })).toBeDefined();
    fireEvent.change(screen.getByLabelText("Event project"), { target: { value: "PRJ-3" } });
    fireEvent.change(screen.getByLabelText("Event run"), { target: { value: "" } });
    fireEvent.change(screen.getByLabelText("Event type"), { target: { value: "model.completed" } });
    fireEvent.click(screen.getByRole("button", { name: /Apply filters/ }));
    fireEvent.click(screen.getByRole("checkbox", { name: "Unread only" }));
    await waitFor(() => expect(service.feed).toHaveBeenLastCalledWith({ project_id: "PRJ-3", run_id: "", type: "model.completed", notifications: true, unread: true, before: "", limit: 50 }));
    fireEvent.click(screen.getByRole("button", { name: /All recorded events/ }));
    expect(screen.getByRole("heading", { name: "Recorded event history" })).toBeDefined();
  });

  it("pages through history and returns to the newest events", async () => {
    service.feed.mockResolvedValue(feed([event("1")], { has_more: true }));
    render(<EventCenter notificationsOnly />);
    await screen.findByText(/1 loaded/);
    fireEvent.click(screen.getByRole("button", { name: "Older events" }));
    await waitFor(() => expect(service.feed).toHaveBeenLastCalledWith(expect.objectContaining({ before: "cursor-2", notifications: true })));
    expect(await screen.findByText("History page · select Newest to resume polling")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Newest" }));
    expect(await screen.findByText("Newest events · refreshes every 15 seconds")).toBeDefined();
  });

  it("marks events read and saves category preferences", async () => {
    service.feed.mockResolvedValue(feed([event("1"), event("2"), event("3", { read: true })]));
    render(<EventCenter />);
    await screen.findByText(/3 loaded/);
    fireEvent.click(screen.getByRole("button", { name: /Mark loaded events read/ }));
    await waitFor(() => expect(service.read).toHaveBeenCalledWith(["1", "2"]));
    await waitFor(() => expect((within(article("1")).getByRole("button", { name: /Mark read/ }) as HTMLButtonElement)).toBeDefined());
    fireEvent.click(within(article("2")).getByRole("button", { name: /Mark read/ }));
    await waitFor(() => expect(service.read).toHaveBeenLastCalledWith(["2"]));
    fireEvent.click(screen.getByRole("button", { name: /Notification preferences/ }));
    const security = screen.getByRole("checkbox", { name: "Security and containment" }) as HTMLInputElement;
    expect(security.checked).toBe(false);
    expect((screen.getByRole("checkbox", { name: "Human approvals" }) as HTMLInputElement).checked).toBe(true);
    fireEvent.click(security);
    await waitFor(() => expect(service.preferences).toHaveBeenCalledWith(["tasks", "approvals", "security"]));
    await waitFor(() => expect((screen.getByRole("checkbox", { name: "Human approvals" }) as HTMLInputElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("checkbox", { name: "Human approvals" }));
    await waitFor(() => expect(service.preferences).toHaveBeenLastCalledWith(["tasks"]));
  });

  it("shows update failures, feed errors and an empty result", async () => {
    service.preferences.mockRejectedValueOnce(new Error("Preferences locked"));
    render(<EventCenter />);
    await screen.findByText(/1 loaded/);
    fireEvent.click(screen.getByRole("button", { name: /Notification preferences/ }));
    fireEvent.click(screen.getByRole("checkbox", { name: "Human approvals" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Preferences locked Retained records may be stale.");
    cleanup();
    service.feed.mockRejectedValue(new Error("Feed offline"));
    render(<EventCenter />);
    expect((await screen.findByRole("alert")).textContent).toBe("Feed offline Retained records may be stale.");
    expect(screen.getByText("Loading durable events…")).toBeDefined();
    cleanup();
    service.feed.mockResolvedValue(feed([]));
    render(<EventCenter />);
    expect(await screen.findByText("No recorded events match these filters.")).toBeDefined();
    expect((screen.getByRole("button", { name: /Mark loaded events read/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
