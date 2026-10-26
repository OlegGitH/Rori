"use client";

import { useEffect, useState } from "react";

export function useMobileConnection() {
  const [connection, setConnection] = useState<{ online: boolean | null; now: number | null }>({ online: null, now: null });
  useEffect(() => {
    const update = () => setConnection({ online: navigator.onLine, now: Date.now() });
    const frame = requestAnimationFrame(update);
    const timer = window.setInterval(update, 5_000);
    window.addEventListener("online", update); window.addEventListener("offline", update);
    return () => { cancelAnimationFrame(frame); clearInterval(timer); window.removeEventListener("online", update); window.removeEventListener("offline", update); };
  }, []);
  return connection;
}
