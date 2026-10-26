// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { hasFreshHeartbeat } from "@/lib/heartbeat";
import { ModuleStatusBanner } from "@/components/module-status-banner";
import { moduleStatusForPath } from "@/config/module-status";
const state=vi.hoisted(()=>({snapshot:{source:"live",backendStatus:"healthy"}}));
vi.mock("@/hooks/use-control-plane",()=>({useControlPlane:()=>state}));
afterEach(()=>{cleanup();state.snapshot={source:"live",backendStatus:"healthy"};});
describe("signal provenance and capability limits",()=>{
 it.each([[null,false],["invalid",false],["2026-10-25T11:59:59Z",true],["2026-10-25T11:58:30Z",false],["2026-10-25T12:00:01Z",false]])("heartbeat %s is fresh: %s",(value,want)=>{
  expect(hasFreshHeartbeat(value,Date.parse("2026-10-25T12:00:00Z"))).toBe(want);
 });
 it("does not evaluate freshness with an invalid observation clock",()=>expect(hasFreshHeartbeat("2026-10-25T12:00:00Z",NaN)).toBe(false));
 it("explains heuristic scores on derived pages",()=>{render(<ModuleStatusBanner path="/agents"/>);expect(screen.getByText(/not calibrated probabilities/)).toBeTruthy();});
 it("explains the actual scope on operational pages",()=>{render(<ModuleStatusBanner path="/decisions"/>);expect(screen.getByText(/not signed decision certificates/)).toBeTruthy();});
 it("explains a configured budget instead of pretending it is provider credit",()=>{render(<ModuleStatusBanner path="/costs"/>);expect(screen.getByText(/saved spending cap, not prepaid credit/)).toBeTruthy();});
 it("never labels demo snapshots as operational",()=>{state.snapshot.source="demo";render(<ModuleStatusBanner path="/decisions"/>);expect(screen.getByText(/Demonstration data/)).toBeTruthy();expect(screen.queryByText(/Scope and limits/)).toBeNull();});
 it("makes initial connection uncertainty visible",()=>{state.snapshot.backendStatus="connecting";render(<ModuleStatusBanner path="/agents"/>);expect(screen.getByRole("status").textContent).toContain("not been confirmed");});
 it("marks retained records stale on outages",()=>{state.snapshot.backendStatus="unavailable";render(<ModuleStatusBanner path="/agents"/>);expect(screen.getByRole("status").textContent).toContain("may be stale");});
 it.each(["agents","agents/worker","epistemic","evidence","decisions","provenance","security","security/memory","security/supply-chain","activity","missions","reputation","swarm","audit","replay","costs","models","settings/vault"])("publishes operator limits for %s",path=>{expect(moduleStatusForPath(path).limitations).toBeTruthy();});
});
