"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Board, Idea } from "@studio/types";
import { editable } from "@studio/lib/model";
import { studioService } from "@studio/services/studio";
export function useStudioController(initial: Board) {
    const [board, setBoard] = useState(initial), [tab, setTab] = useState("Ideas"), [error, setError] = useState(""), [connectionError, setConnectionError] = useState(""), [notice, setNotice] = useState(""), [busy, setBusy] = useState(false), [worker, setWorker] = useState(""), [writeWorker, setWriteWorker] = useState(""), [selected, setSelectedRecord] = useState<Idea | null>(null), [reviewedScan,setReviewedScan] = useState<Board["scans"][number]>(), [adding, setAdding] = useState(false), [synced, setSynced] = useState("");
    const dialog = useRef<HTMLDialogElement>(null), formDialog = useRef<HTMLDialogElement>(null), ideaKey = useRef(""), scanKey = useRef("");
    const refresh = useCallback(async () => {
        try {
            setBoard(await studioService.board());
            setSynced(new Date().toISOString());
            setConnectionError("");
        }
        catch (e) {
            setConnectionError(e instanceof Error ? e.message : "Connection failed; showing the saved snapshot.");
        }
    }, []);
    useEffect(() => { const timer = setInterval(() => void refresh(), 7000); return () => clearInterval(timer); }, [refresh]);
    useEffect(() => {
        if (selected && !dialog.current?.open)
            dialog.current?.showModal();
        if (!selected)
            dialog.current?.close();
    }, [selected]);
    useEffect(() => {
        if (adding && !formDialog.current?.open)
            formDialog.current?.showModal();
        if (!adding)
            formDialog.current?.close();
    }, [adding]);
    const reads = board.workers.filter(w => w.requested_mode === "read-only"), writes = board.workers.filter(editable), latest = board.scans.find(s => s.scan.status === "proposed" && s.scan.result), pending = board.scans.find(s => s.scan.status === "queued"), top = latest?.scan.result?.rankings[0];
    const ranked = (id: string) => latest?.scan.result?.rankings.find(r => r.idea_id === id), current = selected ? board.ideas.find(i => i.id === selected.id) ?? selected : null;
    function setSelected(idea:Idea|null){
        setReviewedScan(idea?.accepted_scan_id?board.scans.find(s=>s.scan.id===idea.accepted_scan_id):latest);
        setSelectedRecord(idea);
    }
    function openIdeaForm() {
        ideaKey.current = "";
        setAdding(true);
    }
    function selectAssessmentWorker(id: string) {
        setWorker(id);
        scanKey.current = "";
    }
    async function mutate(route: string, body: unknown, message: string) {
        setBusy(true);
        setError("");
        try {
            await studioService.action(route, body);
            setNotice(message);
            await refresh();
            return true;
        }
        catch (e) {
            setError(e instanceof Error ? e.message : "Operation failed");
            return false;
        }
        finally {
            setBusy(false);
        }
    }
    async function scan() {
        scanKey.current ||= crypto.randomUUID();
        if (await mutate("scans", { worker_id: worker, operation_key: scanKey.current }, "Assessment queued. It runs when its worker is ready."))
            scanKey.current = "";
    }
    async function decide(i: Idea, decision: string) {
        if (reviewedScan)
            await mutate(`ideas/${i.id}/decision`, { scan_id: reviewedScan.scan.id, result_hash: reviewedScan.result_hash, decision }, `Idea ${decision === "approve" ? "approved" : "rejected"}. Implementation is a separate action.`);
    }
    async function add(e: React.FormEvent<HTMLFormElement>) {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        ideaKey.current ||= crypto.randomUUID();
        const ok = await mutate("ideas", { title: f.get("title"), operation_key: ideaKey.current, content: { problem: f.get("problem"), audience: f.get("audience"), solution: f.get("solution"), platforms: f.getAll("platforms"), budget_pln: Number(f.get("budget") || 0), constraints: f.get("constraints"), sources: String(f.get("sources") || "").split("\n").map(s => s.trim()).filter(Boolean), repository_url: f.get("repository_url"), application_url: f.get("application_url"), origin: "manual" } }, "Idea saved. Request an assessment when ready.");
        if (ok) {
            ideaKey.current = "";
            setAdding(false);
        }
    }
    const currentRanking = reviewedScan?.scan.result?.rankings.find(r=>r.idea_id===current?.id);
    const options = (write = false) => (write ? writes : reads).map(w => <option key={w.id} value={w.id}>{w.name} · {w.model} · {w.observed_state}{w.quota_blocked ? " · quota blocked" : ""}</option>);
    return { connectionError, board, tab, setTab, error, notice, setNotice, busy, worker, selectAssessmentWorker, writeWorker, setWriteWorker, selected, setSelected, adding, setAdding, openIdeaForm, synced, dialog, formDialog, refresh, reads, writes, latest, pending, top, ranked, current, mutate, scan, decide, add, currentRanking, reviewedScan, options };
}
