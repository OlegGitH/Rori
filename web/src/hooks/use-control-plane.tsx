"use client";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { browserControlPlaneService } from "@/services/browser-control-plane";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { ControlPlaneSnapshot } from "@/types/control-plane";
import type { BackendDeviceJob } from "@/types/control-plane";
import type { BackendDeviceJobSubmission } from "@/services/backend-types";
import type { BackendProjectRecord } from "@/types/control-plane";
import type { Readiness } from "@/types/readiness";
import { RequestLane } from "@/lib/request-lane";
import { fetchReadiness } from "@/services/readiness";

// The console starts empty and "connecting". It never substitutes sample
// records: an unreachable backend shows empty views marked unavailable.
const connectingSnapshot = emptyControlPlaneSnapshot();
const activeRunStatuses = new Set(["queued", "running", "waiting_provider"]);

/** Wait before the next snapshot poll. Every open console polls, so an outage
 * backs off (5 s, 5 s, 10 s, 20 s, 40 s, then 60 s) instead of every tab
 * hammering a recovering backend; one success returns to 5 s. */
export function snapshotPollDelay(consecutiveFailures: number) {
  return Math.min(60_000, 5_000 * 2 ** Math.max(0, consecutiveFailures - 1));
}

interface ControlPlaneContextValue {
  snapshot: ControlPlaneSnapshot;
  loading: boolean;
  error: string | null;
  dismissError: () => void;
  selectedProjectID: string;
  selectedProject: BackendProjectRecord | null;
  selectProject: (id: string) => void;
  refresh: () => Promise<void>;
  cancelRun: (id: string) => Promise<void>;
  resumeRun: (id: string) => Promise<void>;
  /** Requests cancellation of active runs in the current saved snapshot. */
  stopAllRuns: () => Promise<number>;
  readiness: Readiness | null;
  readinessError: string | null;
  refreshReadiness: () => Promise<void>;
  decide: (id: string, action: "accept" | "reject" | "supersede") => Promise<void>;
	proposeDecision: (input: { title: string; recommendation: string; rationale: string; project_id?: string; evidence_ids: string[]; result_ids: string[]; supersedes_id?: string }) => Promise<void>;
	actOnApproval: (id: string, action: "approve" | "deny") => Promise<void>;
  launchMission: (input: { title: string; message: string; model?: string; project_id?: string; objective_id?: string }) => Promise<{ id: string; session_id: string; status: string; workflow_id: string }>;
	dispatchDeviceJob: (input: { device_id: string; action: BackendDeviceJob["action"]; input: Record<string, unknown>; timeout_seconds?: number }) => Promise<BackendDeviceJobSubmission>;
	cancelDeviceJob: (id: string) => Promise<void>;
	updateDevice: (id: string, status: "active" | "suspended" | "revoked") => Promise<void>;
}
const ControlPlaneContext = createContext<ControlPlaneContextValue | null>(null);

export function ControlPlaneProvider({ children }: { children: React.ReactNode }) {
  // Polls wait for their current observation. Explicit refresh replaces it;
  // stale responses cannot overwrite newer state, and teardown aborts I/O.
  const mounted = useRef(true);
  const snapshotRequests = useRef(new RequestLane());
  const readinessRequests = useRef(new RequestLane());
  const [snapshot, setSnapshot] = useState<ControlPlaneSnapshot>(connectingSnapshot);
  const [readiness, setReadiness] = useState<Readiness | null>(null);
  const [readinessError, setReadinessError] = useState<string | null>(null);
  const refreshReadiness = useCallback(async () => {
    if (!mounted.current) return;
    const request = readinessRequests.current.begin(20_000);
    try {
      const next = await request.run(fetchReadiness);
      if (!mounted.current || !request.isCurrent()) return;
      setReadiness(next); setReadinessError(null);
    } catch (cause) {
      if (!mounted.current || !request.isCurrent()) return;
      setReadinessError(cause instanceof Error ? cause.message : "Readiness check unavailable");
    } finally { request.finish(); }
  }, []);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [snapshotError, setSnapshotError] = useState<string | null>(null);
  const [selectedProjectID, setSelectedProjectID] = useState("");
  const failures = useRef(0);
  const refresh = useCallback(async () => {
    if (!mounted.current) return;
    const request = snapshotRequests.current.begin(20_000);
    try {
      const next = await request.run(browserControlPlaneService.getSnapshot);
      if (!mounted.current || !request.isCurrent()) return;
      failures.current = 0;
      setSnapshot(next); setSnapshotError(null);
      let saved = "";
      try { saved = window.localStorage.getItem("jarvis:project-scope") ?? ""; } catch { /* Project scope still works without browser storage. */ }
      setSelectedProjectID((current) => {
        if (current && next.records.projects.some((project) => project.id === current)) return current;
        return saved && next.records.projects.some((project) => project.id === saved) ? saved : "";
      });
    } catch (reason) {
      if (!mounted.current || !request.isCurrent()) return;
      failures.current += 1;
      setSnapshotError(reason instanceof Error ? reason.message : "Backend unavailable");
      setSnapshot((current) => ({ ...current, backendStatus: "unavailable" }));
    } finally { if (mounted.current && request.isCurrent()) setLoading(false); request.finish(); }
  }, []);
  const invalidatePendingRequests = useCallback(() => {
    mounted.current = false;
    snapshotRequests.current.cancel();
    readinessRequests.current.cancel();
  }, []);
  useEffect(() => {
    mounted.current = true;
    let stopped = false, timer: number | undefined;
    // A hidden tab stops polling and catches up the moment it is shown again.
    const hidden = () => typeof document !== "undefined" && document.visibilityState === "hidden";
    const schedule = (delay: number) => { window.clearTimeout(timer); if (!stopped) timer = window.setTimeout(() => void poll(), delay); };
    const poll = async () => {
      if (stopped || hidden()) return;
      if (!snapshotRequests.current.pending) await refresh();
      schedule(snapshotPollDelay(failures.current));
    };
    const shown = () => { if (!hidden()) { schedule(0); void refreshReadiness(); } };
    document.addEventListener("visibilitychange", shown);
    const initial = window.setTimeout(() => { void poll(); void refreshReadiness(); }, 0);
    const readinessTimer = window.setInterval(() => { if (!hidden() && !readinessRequests.current.pending) void refreshReadiness(); }, 30_000);
    return () => { stopped = true; invalidatePendingRequests(); document.removeEventListener("visibilitychange", shown); window.clearTimeout(initial); window.clearTimeout(timer); window.clearInterval(readinessTimer); };
  }, [refresh, refreshReadiness, invalidatePendingRequests]);
  const selectProject = useCallback((id: string) => {
    setSelectedProjectID(id);
    try {
      if (id) window.localStorage.setItem("jarvis:project-scope", id);
      else window.localStorage.removeItem("jarvis:project-scope");
    } catch { /* Keep the selection for this visit when storage is unavailable. */ }
  }, []);
  const selectedProject = snapshot.records.projects.find((project) => project.id === selectedProjectID) ?? null;
  const value = useMemo<ControlPlaneContextValue>(() => ({
    snapshot, loading, error: error ?? snapshotError, dismissError: () => { setError(null); setSnapshotError(null); }, refresh, selectedProjectID, selectedProject, selectProject, readiness, readinessError, refreshReadiness,
    stopAllRuns: async () => {
      setError(null);
      const active = snapshot.records.runs.filter((run) => activeRunStatuses.has(run.status));
      const results = await Promise.allSettled(active.map((run) => browserControlPlaneService.cancelRun(run.id)));
      const failed = results.filter((result) => result.status === "rejected").length;
      await refresh();
      if (failed) setError(`${failed} of ${active.length} runs could not be stopped; try again.`);
      return active.length - failed;
    },
    cancelRun: async (id) => { setError(null); try { await browserControlPlaneService.cancelRun(id); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Cancellation failed"); } },
    resumeRun: async (id) => { setError(null); try { await browserControlPlaneService.resumeRun(id); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Resume failed"); } },
    decide: async (id, action) => { setError(null); try { await browserControlPlaneService.decide(id, action); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Decision update failed"); } },
		proposeDecision: async (input) => { setError(null); try { await browserControlPlaneService.proposeDecision(input); await refresh(); } catch (reason) { const message = reason instanceof Error ? reason.message : "Decision proposal failed"; setError(message); throw new Error(message); } },
		actOnApproval: async (id, action) => { setError(null); try { await browserControlPlaneService.actOnApproval(id, action); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Approval update failed"); } },
    launchMission: async (input) => {
      setError(null);
      try { const run = await browserControlPlaneService.launchMission(input); await refresh(); return run; }
      catch (reason) { const message = reason instanceof Error ? reason.message : "Mission submission failed"; setError(message); throw new Error(message); }
    },
		dispatchDeviceJob: async (input) => {
      setError(null);
			try { const job = await browserControlPlaneService.dispatchDeviceJob(input); await refresh(); return job; }
			catch (reason) { const message = reason instanceof Error ? reason.message : "Device job submission failed"; setError(message); throw new Error(message); }
		},
		cancelDeviceJob: async (id) => { setError(null); try { await browserControlPlaneService.cancelDeviceJob(id); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Device cancellation failed"); } },
		updateDevice: async (id, status) => { setError(null); try { await browserControlPlaneService.updateDevice(id, status); await refresh(); } catch (reason) { setError(reason instanceof Error ? reason.message : "Device update failed"); } },
  }), [snapshot, loading, error, snapshotError, refresh, selectedProjectID, selectedProject, selectProject, readiness, readinessError, refreshReadiness]);
  return <ControlPlaneContext.Provider value={value}>{children}</ControlPlaneContext.Provider>;
}

export function useControlPlane() {
  const context = useContext(ControlPlaneContext);
  if (!context) throw new Error("useControlPlane must be used within ControlPlaneProvider");
  return context;
}
