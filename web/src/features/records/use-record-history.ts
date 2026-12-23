"use client";
import { useEffect, useRef, useState } from "react";
import { readRecordHistory, type HistoryFilter, type RecordPage } from "@/services/record-history";
export function useRecordHistory(initial: HistoryFilter) {
  const [filter, setFilter] = useState(initial);
  const [cursors, setCursors] = useState<string[]>([""]);
  const [revision, setRevision] = useState(0);
  const cursor = cursors[cursors.length - 1];
  const key = JSON.stringify([filter, cursor, revision]);
  const generation = useRef(0);
  const firstCursor = useRef("");
  const [state, setState] = useState<{ key: string; page: RecordPage | null; error: string; loading: boolean }>({ key, page: null, error: "", loading: true });
  useEffect(() => {
    const request = ++generation.current;
    const controller = new AbortController();
    readRecordHistory(filter, cursor, controller.signal).then(page => {
      if (generation.current === request && !controller.signal.aborted) { if (!cursor) firstCursor.current = page.start_cursor; setState({ key, page, error: "", loading: false }); }
    }).catch(error => {
      if (generation.current === request && !controller.signal.aborted) setState({ key, page: null, error: error instanceof Error ? error.message : "History unavailable", loading: false });
    });
    return () => { controller.abort(); };
  }, [filter, cursor, key]);
  const current = state.key === key ? state : { key, page: null, error: "", loading: true };
  return {
    ...current, filter, pageNumber: cursors.length,
    apply: (next: HistoryFilter) => { setFilter(next); firstCursor.current = ""; setCursors([""]); setRevision(value => value + 1); },
    refresh: () => { firstCursor.current = ""; setCursors([""]); setRevision(value => value + 1); },
    next: () => {
      const next = current.page?.next_cursor;
      if (current.loading || !current.page?.has_more || !next) return;
      setCursors(values => values[values.length - 1] === next ? values : [...values, next]);
    },
    previous: () => { if (!current.loading) setCursors(values => values.length === 2 ? [firstCursor.current] : values.length > 2 ? values.slice(0, -1) : values); },
  };
}
