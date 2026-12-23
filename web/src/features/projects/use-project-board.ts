"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useControlPlane } from "@/hooks/use-control-plane";
import { loadProjectBoard, type ProjectBoardSnapshot } from "@/services/project-board";
import { boardColumns, projectBoardItems, type ColumnID } from "./project-board-model";

export function useProjectBoard(id: string) {
  const [savedBoard, setBoard] = useState<ProjectBoardSnapshot | null>(null);
  const [requestState, setRequestState] = useState({ id, loading: true, error: "" });
  const lifetime = useRef({ id, mounted: true, request: 0 });
  const [query, setQuery] = useState("");
  const { selectProject } = useControlPlane();
  const load = useCallback(async () => {
    const current = lifetime.current;
    // Consumers can retain a callback from an earlier project. Such a callback
    // must not cancel the current project's request or publish its old records.
    if (!current.mounted || current.id !== id) return;
    const request = ++current.request;
    setRequestState((old) => ({ id, loading: true, error: old.id === id ? old.error : "" }));
    try {
      const next = await loadProjectBoard(id);
      if (!current.mounted || current.id !== id || current.request !== request) return;
      if (next.project.id !== id) throw new Error("Project board response does not match the requested project");
      setBoard(next);
      setRequestState({ id, loading: false, error: "" });
    } catch (cause) {
      if (!current.mounted || current.id !== id || current.request !== request) return;
      setRequestState({ id, loading: false, error: cause instanceof Error ? cause.message : "Could not load project board" });
    }
  }, [id]);
  useEffect(() => {
    const current = lifetime.current;
    current.id = id;
    current.mounted = true;
    const frame = requestAnimationFrame(() => void load());
    const timer = window.setInterval(() => void load(), 5000);
    return () => { current.mounted = false; ++current.request; cancelAnimationFrame(frame); window.clearInterval(timer); };
  }, [id, load]);
  // Hide a previous project's data in the first render after navigation, before
  // the effect schedules the new request. Never present it under the new URL.
  const board = savedBoard?.project.id === id ? savedBoard : null;
  const loading = requestState.id !== id || requestState.loading;
  const error = requestState.id === id ? requestState.error : "";
  const allItems = useMemo(() => board ? projectBoardItems(board) : [], [board]);
  const items = useMemo(() => {
    const value = query.trim().toLowerCase();
    return value ? allItems.filter((item) => `${item.ref} ${item.title} ${item.detail} ${item.kind} ${item.status}`.toLowerCase().includes(value)) : allItems;
  }, [allItems, query]);
  const counts = Object.fromEntries(boardColumns.map((column) => [column.id, items.filter((item) => item.column === column.id).length])) as Record<ColumnID, number>;
  const runUsage = new Map(board?.usage.runs.map((usage) => [usage.run_id, usage]) ?? []);
  const finished = counts.done + counts.blocked;
  const completion = allItems.length ? Math.round((counts.done / allItems.length) * 100) : 0;
  const unpriced = board ? board.usage.totals.unpriced_input_tokens + board.usage.totals.unpriced_output_tokens : 0;
  return { board, loading, error, query, setQuery, selectProject, load, allItems, items, counts, runUsage, finished, completion, unpriced };
}
