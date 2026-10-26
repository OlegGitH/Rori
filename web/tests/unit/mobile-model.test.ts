import { describe, expect, it } from "vitest";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import { activeMobileRun, canMobileAdminister, canMobileOperate, deviceHeartbeat, mobileSnapshotFresh, mobileViewModel } from "@/features/mobile/mobile-model";
import { emptyBrief, type WorkRecord } from "@/types/work";
import type { AuthUser } from "@/lib/auth";
import type { BackendDevice, BackendRunRecord } from "@/types/control-plane";
import manifest from "@/app/manifest";

const now = Date.parse("2026-10-04T10:00:00Z");
const timestamp = new Date(now).toISOString();
const user = (role: AuthUser["role"], permissions: string[]): AuthUser => ({ id: "user", name: "Test", email: "", role, permissions, status: "active", created_at: timestamp, organization_id: "org", active_organization_id: "org", auth_method: "test" });
const work = (id: string, project: string, run: string | null): WorkRecord => ({ id, ref: id, kind: "task", title: id, project_id: project, parent_id: null, brief: emptyBrief(), prompt: id, created_by: "user", created_at: timestamp, run_id: run, status: "planned" });
const run = (id: string, project: string, status: string): BackendRunRecord => ({ id, project_id: project, status, session_id: id, objective_id: null, message: id, answer: "", error: "", workflow_id: id, created_at: timestamp });

describe("mobile authority", () => {
  it("requires both current membership and explicit write authority", () => {
    expect(canMobileOperate(null)).toBe(false);
    expect(canMobileOperate(user("viewer", ["write"]))).toBe(false);
    expect(canMobileOperate(user("operator", ["read"]))).toBe(false);
    expect(canMobileOperate(user("operator", ["read", "write"]))).toBe(true);
    expect(canMobileOperate({ ...user("admin", ["admin"]), status: "suspended" })).toBe(false);
  });
  it("keeps device administration separate from operator task authority", () => {
    expect(canMobileAdminister(user("operator", ["write", "admin"]))).toBe(false);
    expect(canMobileAdminister(user("admin", ["read"]))).toBe(false);
    expect(canMobileAdminister(user("admin", ["admin"]))).toBe(true);
  });
});

describe("mobile continuity", () => {
  it("does not authorize actions from offline, stale, demo or unconfirmed snapshots", () => {
    const snapshot = emptyControlPlaneSnapshot(); snapshot.backendStatus = "healthy"; snapshot.fetchedAt = timestamp;
    expect(mobileSnapshotFresh(snapshot, true, now)).toBe(true);
    expect(mobileSnapshotFresh(snapshot, false, now)).toBe(false);
    expect(mobileSnapshotFresh(snapshot, null, now)).toBe(false);
    expect(mobileSnapshotFresh(snapshot, true, null)).toBe(false);
    expect(mobileSnapshotFresh(snapshot, true, now + 15_001)).toBe(false);
    expect(mobileSnapshotFresh({ ...snapshot, backendStatus: "unavailable" }, true, now)).toBe(false);
    expect(mobileSnapshotFresh({ ...snapshot, source: "demo" }, true, now)).toBe(false);
    expect(mobileSnapshotFresh({ ...snapshot, fetchedAt: "invalid" }, true, now)).toBe(false);
  });
  it("tolerates response arrival after a browser tick but rejects future clock drift", () => {
    const snapshot = emptyControlPlaneSnapshot(); snapshot.backendStatus = "healthy"; snapshot.fetchedAt = timestamp;
    expect(mobileSnapshotFresh(snapshot, true, now - 1000)).toBe(true);
    expect(mobileSnapshotFresh(snapshot, true, now - 10_000)).toBe(false);
  });
  it("distinguishes provider waiting, requested cancellation and terminal outcomes", () => {
    expect(activeMobileRun("waiting_provider")).toBe(true);
    expect(activeMobileRun("cancel_requested")).toBe(false);
    expect(activeMobileRun("completed")).toBe(false);
  });
  it("never labels registration alone as a live computer", () => {
    const device = { status: "active", last_seen_at: timestamp } as BackendDevice;
    expect(deviceHeartbeat(device, now)).toBe("Recent heartbeat");
    expect(deviceHeartbeat(device, now + 120_001)).toBe("Stale heartbeat");
    expect(deviceHeartbeat({ ...device, last_seen_at: null }, now)).toBe("Not confirmed");
    expect(deviceHeartbeat({ ...device, last_seen_at: "invalid" }, now)).toBe("Not confirmed");
    expect(deviceHeartbeat({ ...device, status: "suspended" }, now)).toBe("suspended");
  });
});

describe("mobile project board", () => {
  it("uses saved run state for tasks and scopes records, usage and approvals together", () => {
    const snapshot = emptyControlPlaneSnapshot();
    snapshot.records.runs = [run("r1", "a", "completed"), run("r2", "b", "failed"), run("r3", "a", "waiting_provider")];
    snapshot.approvals = [{ id: "approve-a", projectId: "a", status: "pending" }, { id: "approve-b", projectId: "b", status: "pending" }, { id: "decided", projectId: "a", status: "approved" }] as never;
    snapshot.projectUsage = [{ project_id: "a", total_tokens: 100, estimated_cost_usd: .2 }, { project_id: "b", total_tokens: 1000, estimated_cost_usd: 2 }] as never;
    snapshot.records.events = [{ id: 1, run_id: "r1", created_at: timestamp }, { id: 2, run_id: "r2", created_at: timestamp }, { id: 3, run_id: null, created_at: timestamp }] as never;
    const records = [work("done", "a", "r1"), work("plan", "a", null), work("other", "b", "r2"), { ...work("input", "a", null), kind: "input" as const }];
    const view = mobileViewModel(snapshot, records, "a");
    expect(view.completed.map((item) => item.id)).toEqual(["done"]);
    expect(view.planned.map((item) => item.id)).toEqual(["plan"]);
    expect(view.approvals.map((item) => item.id)).toEqual(["approve-a"]);
    expect(view.activeRuns.map((item) => item.id)).toEqual(["r3"]);
    expect(view.events.map((item) => item.id)).toEqual([1]);
    expect(view.tokens).toBe(100); expect(view.cost).toBe(.2);
    expect(records[0].status).toBe("planned");
  });
  it("does not invent records before a successful snapshot", () => {
    const view = mobileViewModel(emptyControlPlaneSnapshot(), [], "");
    expect(view.projects).toEqual([]); expect(view.activeRuns).toEqual([]); expect(view.approvals).toEqual([]); expect(view.cost).toBe(0);
  });
});

describe("mobile installation contract", () => {
  it("opens the authenticated workspace without embedding credentials or locking zoom", () => {
    const value = manifest();
    expect(value.start_url).toBe("/mobile"); expect(value.scope).toBe("/"); expect(value.display).toBe("standalone");
    expect(value.icons?.some((icon) => icon.purpose === "maskable")).toBe(true);
    expect(value.shortcuts?.every((shortcut) => shortcut.url.startsWith("/mobile/"))).toBe(true);
    expect(JSON.stringify(value)).not.toContain("token=");
  });
});
