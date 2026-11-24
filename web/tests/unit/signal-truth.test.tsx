// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { hasFreshHeartbeat } from "@/lib/heartbeat";
import { AboutThisData } from "@/components/about-this-data";
import { BackendNotice } from "@/components/backend-notice";
import { moduleStatusForPath } from "@/config/module-status";
const state=vi.hoisted(()=>({snapshot:{backendStatus:"healthy"}}));
vi.mock("@/hooks/use-control-plane",()=>({useControlPlane:()=>state}));
afterEach(()=>{cleanup();state.snapshot={backendStatus:"healthy"};});
describe("signal provenance and capability limits",()=>{
 it.each([[null,false],["invalid",false],["2026-10-25T11:59:59Z",true],["2026-10-25T11:58:30Z",false],["2026-10-25T12:00:01Z",false]])("heartbeat %s is fresh: %s",(value,want)=>{
  expect(hasFreshHeartbeat(value,Date.parse("2026-10-25T12:00:00Z"))).toBe(want);
 });
 it("does not evaluate freshness with an invalid observation clock",()=>expect(hasFreshHeartbeat("2026-10-25T12:00:00Z",NaN)).toBe(false));
 it("explains heuristic scores on derived pages",()=>{render(<AboutThisData path="/agents"/>);expect(screen.getByText(/not calibrated probabilities/)).toBeTruthy();});
 it("explains the actual scope on operational pages",()=>{render(<AboutThisData path="/decisions"/>);expect(screen.getByText(/not signed decision certificates/)).toBeTruthy();});
 it("explains a configured budget instead of pretending it is provider credit",()=>{render(<AboutThisData path="/costs"/>);expect(screen.getByText(/saved spending cap, not prepaid credit/)).toBeTruthy();});
 it("makes initial connection uncertainty visible",()=>{state.snapshot.backendStatus="connecting";render(<BackendNotice path="/agents"/>);expect(screen.getByRole("status").textContent).toContain("not been confirmed");});
 it("marks retained records stale on outages",()=>{state.snapshot.backendStatus="unavailable";render(<BackendNotice path="/agents"/>);expect(screen.getByRole("status").textContent).toContain("may be stale");});
 it("marks derived pages read-only and links recent views to their full history",()=>{render(<AboutThisData path="/projects/PRJ-7"/>);expect(screen.getByText("Browse the complete history").getAttribute("href")).toBe("/records?resource=work_items&project_id=PRJ-7");cleanup();render(<AboutThisData path="/agents"/>);expect(screen.getByText(/read-only view/)).toBeTruthy();});
 it("stays quiet when the backend is healthy and never hides a planned module",()=>{const {container}=render(<BackendNotice path="/agents"/>);expect(container.textContent).toBe("");cleanup();render(<AboutThisData path="/not-built"/>);expect(screen.getByRole("note").textContent).toContain("Planned module");});
 it.each(["agents","agents/worker","evidence","decisions","provenance","security","security/memory","security/supply-chain","activity","missions","swarm","audit","replay","costs","models","settings/vault"])("publishes operator limits for %s",path=>{expect(moduleStatusForPath(path).limitations).toBeTruthy();});
});
