import { describe, expect, it, vi } from "vitest";
import { radarRequest, type RadarRequestState } from "@radar/features/radar/use-radar-data";
const deferred = <T,>() => { let resolve!: (value: T) => void; let reject!: (reason: Error) => void; const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; }); return { promise, resolve, reject }; };

describe("Radar request lifecycle", () => {
  it("discards a late response after changing paths", async () => {
    const old = deferred<string>(); const states: RadarRequestState<string>[] = [];
    const previous = radarRequest("/articles?discipline=physics", () => old.promise, s => states.push(s));
    const loading = previous.load(); previous.dispose();
    const next = radarRequest("/articles?discipline=space", async () => "space", s => states.push(s));
    await next.load(); old.resolve("physics"); await loading;
    expect(states.at(-1)).toMatchObject({ path: "/articles?discipline=space", data: "space", loading: false });
    expect(states.some(s => s.data === "physics")).toBe(false);
  });
  it("serializes slow polls and preserves saved data after a failed poll", async () => {
    const slow = deferred<string>(); const read = vi.fn().mockReturnValueOnce(slow.promise).mockRejectedValueOnce(new Error("offline"));
    const states: RadarRequestState<string>[] = []; const request = radarRequest<string>("/refresh", read, s => states.push(s));
    const first = request.load(); await request.load(); expect(read).toHaveBeenCalledTimes(1);
    slow.resolve("saved"); await first; const checked = states.at(-1)?.refreshedAt;
    await request.load(); expect(states.at(-1)).toMatchObject({ data: "saved", error: "offline", loading: false, refreshing: false, refreshedAt: checked });
  });
  it("starts a new path without another path's data or error", async () => {
    const states: RadarRequestState<string>[] = []; const request = radarRequest<string>("/events/new", async () => { throw new Error("missing"); }, s => states.push(s));
    await request.load(); expect(states[0]).toMatchObject({ path: "/events/new", data: null, error: "", loading: true });
    expect(states.at(-1)).toMatchObject({ data: null, error: "missing", loading: false, refreshedAt: null });
  });
});

import { interruptedRefresh } from "@radar/features/radar/refresh-state";
import type { RadarRefreshState } from "@radar/types/radar";
it("offers an explicit retry only after the server's recovery grace period", () => {
  const state = { generated_at: "2026-10-19T12:03:00Z", latest_refresh: { status: "running", started_at: "2026-10-19T12:00:00Z" } } as RadarRefreshState;
  expect(interruptedRefresh(state)).toBe(true);
  expect(interruptedRefresh({ ...state, generated_at: "2026-10-19T12:01:59Z" })).toBe(false);
  expect(interruptedRefresh({ ...state, latest_refresh: { ...state.latest_refresh!, status: "completed" } })).toBe(false);
  expect(interruptedRefresh(null)).toBe(false);
});
