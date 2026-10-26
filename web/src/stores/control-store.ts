"use client";
import { create } from "zustand";

interface ControlState {
  environment: string; containment: boolean; paused: boolean;
  approvalActions: Record<string, string>; agentActions: Record<string, string>;
  setEnvironment: (environment: string) => void;
  toggleContainment: () => void; togglePaused: () => void;
  actOnApproval: (id: string, action: string) => void;
  controlAgent: (id: string, action: string) => void;
}

export const useControlStore = create<ControlState>((set) => ({
  environment: "Production", containment: false, paused: false, approvalActions: {}, agentActions: {},
  setEnvironment: (environment) => set({ environment }),
  toggleContainment: () => set((state) => ({ containment: !state.containment })),
  togglePaused: () => set((state) => ({ paused: !state.paused })),
  actOnApproval: (id, action) => set((state) => ({ approvalActions: { ...state.approvalActions, [id]: action } })),
  controlAgent: (id, action) => set((state) => ({ agentActions: { ...state.agentActions, [id]: action } })),
}));
