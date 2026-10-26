"use client";

import { useEffect, useState } from "react";
import { radarRead } from "@radar/services/browser-api";

export interface RadarRequestState<T> {
  path: string;
  data: T | null;
  error: string;
  loading: boolean;
  refreshing: boolean;
  refreshedAt: number | null;
}
const initial = <T,>(path: string): RadarRequestState<T> => ({ path, data: null, error: "", loading: true, refreshing: false, refreshedAt: null });

// One owner per path; slow polls never overlap or publish after disposal.
export function radarRequest<T>(path: string, read: (path: string) => Promise<T>, publish: (state: RadarRequestState<T>) => void) {
  let active = true;
  let pending = false;
  let state = initial<T>(path);
  return {
    async load() {
      if (!active || pending) return;
      pending = true;
      state = { ...state, loading: state.data === null, refreshing: state.data !== null };
      publish(state);
      try {
        const data = await read(path);
        if (active) state = { ...state, data, error: "", refreshedAt: Date.now() };
      } catch (error) {
        if (active) state = { ...state, error: error instanceof Error ? error.message : "Radar service unavailable" };
      } finally {
        pending = false;
        if (active) {
          state = { ...state, loading: false, refreshing: false };
          publish(state);
        }
      }
    },
    dispose() { active = false; },
  };
}

export function useRadarData<T>(path: string, refreshMs = 0) {
  const [state, setState] = useState<RadarRequestState<T>>(() => initial(path));
  useEffect(() => {
    const request = radarRequest<T>(path, radarRead<T>, setState);
    const frame = requestAnimationFrame(() => void request.load());
    const interval = refreshMs > 0 ? window.setInterval(() => void request.load(), refreshMs) : undefined;
    return () => { request.dispose(); cancelAnimationFrame(frame); if (interval) window.clearInterval(interval); };
  }, [path, refreshMs]);
  // A new path must never render another filter or record's saved response.
  return state.path === path ? state : initial<T>(path);
}
