import { beforeEach, describe, expect, it, vi } from "vitest";
vi.mock("@workos-inc/authkit-nextjs", () => ({ authkit: vi.fn(), handleAuthkitHeaders: vi.fn() }));
import { NextRequest } from "next/server";
import { proxy } from "@/proxy";
import { useControlStore } from "@/stores/control-store";

describe("console authentication proxy", () => {
  it("redirects unauthenticated pages while preserving the requested path", async () => {
    const response = await proxy(new NextRequest("https://jarvis.test/security/incidents?tab=open"));
    expect(response.status).toBe(307);
    expect(response.headers.get("location")).toBe("https://jarvis.test/login?returnTo=%2Fsecurity%2Fincidents");
  });

  it("redirects the root without creating a return loop", async () => {
    const response = await proxy(new NextRequest("https://jarvis.test/"));
    expect(response.headers.get("location")).toBe("https://jarvis.test/login");
  });

  it("allows requests carrying the HTTP-only session cookie", async () => {
    const response = await proxy(new NextRequest("https://jarvis.test/dashboard", { headers: { Cookie: "jarvis_access=token" } }));
    expect(response.headers.get("x-middleware-next")).toBe("1");
  });
});

describe("global control state", () => {
  beforeEach(() => useControlStore.setState({ environment: "Production", containment: false, paused: false, approvalActions: {}, agentActions: {} }));

  it("tracks environment, containment, pause, approval, and agent controls", () => {
    const state = useControlStore.getState();
    state.setEnvironment("Sandbox");
    state.toggleContainment();
    state.togglePaused();
    state.actOnApproval("approval-1", "sandbox");
    state.controlAgent("agent-1", "quarantined");
    expect(useControlStore.getState()).toMatchObject({ environment: "Sandbox", containment: true, paused: true, approvalActions: { "approval-1": "sandbox" }, agentActions: { "agent-1": "quarantined" } });
    useControlStore.getState().toggleContainment();
    useControlStore.getState().togglePaused();
    expect(useControlStore.getState()).toMatchObject({ containment: false, paused: false });
  });
});
