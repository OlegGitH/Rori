"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { workService } from "@/services/work";
import type { WorkRecord } from "@/types/work";

export function useMobileWork() {
  const [records, setRecords] = useState<WorkRecord[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const mounted = useRef(false);
  const inFlight = useRef(false);
  const refresh = useCallback(async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    try { const next = await workService.list(); if (mounted.current) { setRecords(next); setError(""); } }
    catch (cause) { if (mounted.current) setError(cause instanceof Error ? cause.message : "Saved work is unavailable"); }
    finally { inFlight.current = false; if (mounted.current) setLoading(false); }
  }, []);
  useEffect(() => {
    mounted.current = true;
    const load = () => { if (document.visibilityState === "visible" && navigator.onLine) void refresh(); };
    const initial = window.setTimeout(() => void refresh(), 0);
    const timer = window.setInterval(load, 10_000);
    document.addEventListener("visibilitychange", load);
    window.addEventListener("online", load);
    return () => { mounted.current = false; clearTimeout(initial); clearInterval(timer); document.removeEventListener("visibilitychange", load); window.removeEventListener("online", load); };
  }, [refresh]);
  return { records, error, loading, refresh };
}
