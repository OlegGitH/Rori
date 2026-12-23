"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { projectService, type ProjectPortfolio } from "@/services/projects";
import { workService } from "@/services/work";
import { emptyBrief, type CreateWork, type WorkBrief, type WorkKind, type WorkRecord } from "@/types/work";

interface WorkIntakeOptions {
  initialKind: WorkKind;
  projectID: string;
  parent?: WorkRecord;
  onClose: () => void;
  onSaved: (record: WorkRecord) => void;
}

export function useWorkIntake({ initialKind, projectID, parent, onClose, onSaved }: WorkIntakeOptions) {
  const dialog = useRef<HTMLDialogElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const attempt = useRef<{ body: string; key: string } | null>(null);
  const [step, setStep] = useState(0);
  const [input, setInput] = useState<CreateWork>({ kind: initialKind, title: "", project_id: parent?.project_id ?? projectID, parent_id: parent?.id ?? "", brief: emptyBrief() });
  const [criteria, setCriteria] = useState("");
  const [portfolio, setPortfolio] = useState<ProjectPortfolio>({ projects: [], objectives: [], runs: [] });
  const [records, setRecords] = useState<WorkRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [discard, setDiscard] = useState(false);
  const dirty = !!(input.title || criteria || Object.entries(input.brief).some(([key, value]) => !["priority", "uncertainty", "sensitivity", "criteria"].includes(key) && (Array.isArray(value) ? value.length : value)));
  // The review step and the saved brief use the same normalized list.
  const criteriaList = criteria.split("\n").map((line) => line.trim()).filter(Boolean);
  const close = () => { if (saving) return; if (dirty) setDiscard(true); else onClose(); };

  useEffect(() => { const node = dialog.current; node?.showModal(); return () => node?.close(); }, []);
  useEffect(() => {
    let active = true;
    Promise.all([projectService.list(), workService.list()]).then(([projects, work]) => {
      if (active) { setPortfolio(projects); setRecords(parent && !work.some((record) => record.id === parent.id) ? [parent, ...work] : work); setLoading(false); }
    }).catch((cause) => { if (active) { setError(cause instanceof Error ? cause.message : "Could not load work"); setLoading(false); } });
    return () => { active = false; };
  }, [parent]);
  useEffect(() => {
    if (!dirty) return;
    const prevent = (event: BeforeUnloadEvent) => { event.preventDefault(); };
    window.addEventListener("beforeunload", prevent);
    return () => window.removeEventListener("beforeunload", prevent);
  }, [dirty]);

  const brief = <K extends keyof WorkBrief>(key: K, value: WorkBrief[K]) => setInput((old) => ({ ...old, brief: { ...old.brief, [key]: value } }));
  const selectKind = (kind: WorkKind) => { setInput((old) => ({ ...old, kind, parent_id: "", project_id: kind === "project" ? "" : old.project_id, brief: { ...old.brief, input_ids: [] } })); setError(""); };
  const changeStep = (next: number) => { setStep(next); setError(""); requestAnimationFrame(() => heading.current?.focus()); };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (step < 2) {
      if (step === 0 && input.kind !== "input" && !criteriaList.length) { setError("Add at least one measurable success criterion."); return; }
      if (!input.title.trim()) { setError("Enter a work title."); return; }
      changeStep(step + 1); return;
    }
    const payload = { ...input, title: input.title.trim(), brief: { ...input.brief, criteria: input.kind === "input" ? [] : criteriaList } };
    const body = JSON.stringify(payload);
    if (new TextEncoder().encode(JSON.stringify(payload.brief)).length > 16000) { setError("The brief is larger than 16 KB. Shorten the text before saving."); return; }
    if (!attempt.current || attempt.current.body !== body) attempt.current = { body, key: crypto.randomUUID() };
    setSaving(true); setError("");
    try { onSaved(await workService.create(payload, attempt.current.key)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save work"); setSaving(false); }
  };
  const availableInputs = records.filter((record) => record.kind === "input" && (record.project_id ?? "") === input.project_id);
  const selectedParent = records.find((record) => record.id === input.parent_id);
  return { dialog, form, heading, step, input, setInput, criteria, setCriteria, criteriaList, portfolio, records, loading, error, saving, discard, setDiscard, close, brief, selectKind, changeStep, submit, availableInputs, selectedParent };
}
