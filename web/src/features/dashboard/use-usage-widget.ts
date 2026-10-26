"use client";

import { useCallback, useEffect, useState, useSyncExternalStore } from "react";

const preferenceEvent = "rori:usage-widget-changed";
function subscribe(onChange: () => void) {
  window.addEventListener("storage", onChange);
  window.addEventListener(preferenceEvent, onChange);
  return () => { window.removeEventListener("storage", onChange); window.removeEventListener(preferenceEvent, onChange); };
}

/** A browser preference, isolated per signed-in identity and organization. SSR never reads storage. */
export function useUsagePreference(key: string) {
  const read = useCallback(() => {
    try { return localStorage.getItem(key) !== "off"; } catch { return true; }
  }, [key]);
  const enabled = useSyncExternalStore(subscribe, read, () => false);
  const [storageError, setStorageError] = useState("");
  const [override, setOverride] = useState<boolean | null>(null);
  function setEnabled(value: boolean) {
    try { localStorage.setItem(key, value ? "on" : "off"); setOverride(null); setStorageError(""); }
    catch { setOverride(value); setStorageError("Browser storage is unavailable. This preference lasts until you leave this page."); }
    window.dispatchEvent(new Event(preferenceEvent));
  }
  return { enabled: override ?? enabled, setEnabled, storageError };
}

/** Serial polling: a slow response cannot overlap another poll or update an unmounted widget. */
export function useUsageResource<T>(load: (signal: AbortSignal) => Promise<T>) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState("");
  const [checked, setChecked] = useState("");
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    function schedule() {
      timer = setTimeout(() => { if (document.hidden) schedule(); else void poll(); }, 30_000);
    }
    async function poll() {
      try {
        const value = await load(AbortSignal.any([controller.signal, AbortSignal.timeout(15_000)]));
        if (!controller.signal.aborted) { setData(value); setChecked(new Date().toISOString()); setError(""); }
      } catch {
        if (!controller.signal.aborted) setError("Unavailable — retrying. Any displayed values are from the last successful check.");
      } finally {
        if (!controller.signal.aborted) schedule();
      }
    }
    void poll();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [load, revision]);
  return { data, error, checked, refresh: () => setRevision(value => value + 1) };
}
