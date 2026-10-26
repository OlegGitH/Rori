import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { platform } from "@/services/platform";

type Call = { url: string; method: string; body: unknown; cache?: string; contentType?: string };
let calls: Call[] = [];
let respond: () => Response = () => new Response(JSON.stringify({ ok: true }), { status: 200 });

beforeEach(() => {
  calls = [];
  respond = () => new Response(JSON.stringify({ ok: true }), { status: 200 });
  vi.stubGlobal("fetch", vi.fn(async (url: string, init: RequestInit = {}) => {
    calls.push({ url, method: init.method ?? "GET", body: init.body === undefined ? undefined : JSON.parse(String(init.body)), cache: init.cache, contentType: (init.headers as Record<string, string>)["Content-Type"] });
    return respond();
  }));
});
afterEach(() => { vi.unstubAllGlobals(); });

const base = "/api/control-plane/platform/";
const settings = { device_reads: true, device_commands: false, max_specialist_turns: 8, max_jobs: 12, max_manager_rounds: 8, firewall_mode: "flag" as const, egress_enforced: true, updated_by: "", updated_at: "" };

describe("platform service contract", () => {
  // Each operation maps to exactly one documented route, method and body.
  const cases: [string, () => Promise<unknown>, string, string, unknown][] = [
    ["authority", () => platform.authority(), "authority", "GET", undefined],
    ["authority for a subject", () => platform.authority("device:mac/1"), "authority?subject=device%3Amac%2F1", "GET", undefined],
    ["delegations", () => platform.delegations(), "delegations?limit=20", "GET", undefined],
    ["settings", () => platform.settings(), "settings", "GET", undefined],
    ["update settings", () => platform.updateSettings(settings), "settings", "PUT", settings],
    ["working rules", () => platform.workingRules(), "settings/working-rules", "GET", undefined],
    ["save working rules", () => platform.saveWorkingRules({ rules: "r", bump_version: true, verify_deployment: false, base_version: 2, operation_key: "k" }), "settings/working-rules", "PUT", { rules: "r", bump_version: true, verify_deployment: false, base_version: 2, operation_key: "k" }],
    ["court", () => platform.court(), "court?limit=50", "GET", undefined],
    ["rule", () => platform.rule("job/1", "overturned", 7, "n"), "court/job%2F1/ruling", "POST", { ruling: "overturned", score: 7, note: "n" }],
    ["trust", () => platform.trust(), "trust", "GET", undefined],
    ["security overview", () => platform.securityOverview(), "security/overview", "GET", undefined],
    ["findings filtered", () => platform.findings("threat", "open"), "findings?kind=threat&status=open", "GET", undefined],
    ["findings unfiltered", () => platform.findings(), "findings?", "GET", undefined],
    ["finding status", () => platform.setFindingStatus("f 1", "resolved"), "findings/f%201", "PATCH", { status: "resolved" }],
    ["scan", () => platform.scan(), "sentinel/scan", "POST", undefined],
    ["incidents", () => platform.incidents(), "incidents", "GET", undefined],
    ["incident", () => platform.incident("i1"), "incidents/i1", "GET", undefined],
    ["open incident", () => platform.openIncident("T", "high", "S", ["f1"]), "incidents", "POST", { title: "T", severity: "high", summary: "S", finding_ids: ["f1"] }],
    ["update incident", () => platform.updateIncident("i1", "resolved", "S"), "incidents/i1", "PATCH", { status: "resolved", summary: "S" }],
    ["quarantines", () => platform.quarantines(), "quarantines", "GET", undefined],
    ["quarantine", () => platform.quarantine("run", "r1", "why"), "quarantines", "POST", { subject_type: "run", subject_id: "r1", reason: "why", incident_id: "" }],
    ["release", () => platform.release("q1"), "quarantines/q1/release", "POST", undefined],
    ["firewall test", () => platform.testFirewall("text"), "firewall/test", "POST", { text: "text" }],
    ["supply chain", () => platform.supplyChain(), "supply-chain", "GET", undefined],
    ["supply chain scan", () => platform.scanSupplyChain(), "supply-chain/scan", "POST", undefined],
    ["tools", () => platform.tools(), "tools", "GET", undefined],
    ["tool policy", () => platform.setToolPolicy("device.shell", "approval", "n"), "tools/device.shell/policy", "PUT", { mode: "approval", note: "n" }],
    ["mcp servers", () => platform.mcpServers(), "mcp/servers", "GET", undefined],
    ["add mcp", () => platform.addMCPServer("n", "https://x"), "mcp/servers", "POST", { name: "n", url: "https://x" }],
    ["mcp status", () => platform.setMCPServerStatus("s1", "disabled"), "mcp/servers/s1", "PATCH", { status: "disabled" }],
    ["mcp discover", () => platform.discoverMCP("s1"), "mcp/servers/s1/discover", "POST", undefined],
    ["mcp pin", () => platform.pinMCP("s1", ["a"]), "mcp/servers/s1/pin", "POST", { tools: ["a"] }],
    ["data", () => platform.data(), "data", "GET", undefined],
    ["network", () => platform.network(), "network", "GET", undefined],
    ["add egress", () => platform.addEgressRule("*.x.test", "n"), "network/rules", "POST", { host: "*.x.test", note: "n" }],
    ["remove egress", () => platform.removeEgressRule("*.x.test"), "network/rules/*.x.test", "DELETE", undefined],
    ["topology", () => platform.topology(), "topology", "GET", undefined],
    ["graph default", () => platform.graph(), "graph?days=30", "GET", undefined],
    ["graph window", () => platform.graph(7), "graph?days=7", "GET", undefined],
    ["fabric", () => platform.fabric(), "fabric", "GET", undefined],
    ["swarm", () => platform.swarm(), "swarm", "GET", undefined],
    ["drills", () => platform.drills(), "chaos/drills", "GET", undefined],
    ["start drill", () => platform.startDrill("route_outage", "a::b", "h", 5), "chaos/drills", "POST", { kind: "route_outage", target: "a::b", hypothesis: "h", minutes: 5 }],
    ["abort drill", () => platform.abortDrill("d1"), "chaos/drills/d1/abort", "POST", undefined],
    ["twin", () => platform.twin(), "twin", "GET", undefined],
    ["simulate", () => platform.simulate({ disabled_routes: [], preferred_route: "", runs_per_day: 1 }), "simulations", "POST", { disabled_routes: [], preferred_route: "", runs_per_day: 1 }],
    ["red team", () => platform.redTeam(), "red-team", "GET", undefined],
    ["start red team", () => platform.startRedTeam(2, ["a"]), "red-team", "POST", { budget_usd: 2, cases: ["a"] }],
    ["integrations", () => platform.integrations(), "integrations", "GET", undefined],
    ["create webhook", () => platform.createWebhook("https://h", ["run.completed"]), "integrations/webhooks", "POST", { url: "https://h", event_types: ["run.completed"] }],
    ["webhook status", () => platform.setWebhookStatus("w1", "paused"), "integrations/webhooks/w1", "PATCH", { status: "paused" }],
    ["test webhook", () => platform.testWebhook("w1"), "integrations/webhooks/w1/test", "POST", undefined],
  ];
  it.each(cases)("%s", async (_name, call, path, method, body) => {
    await call();
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({ url: base + path, method, body, cache: "no-store", contentType: "application/json" });
  });

  it("builds export links without a request", () => {
    expect(platform.exportURL("model io")).toBe(base + "data?category=model%20io");
    expect(calls).toHaveLength(0);
  });

  it("returns undefined for 204 responses", async () => {
    respond = () => new Response(null, { status: 204 });
    await expect(platform.release("q1")).resolves.toBeUndefined();
  });

  it("surfaces the server's error message, or the status when there is none", async () => {
    respond = () => new Response(JSON.stringify({ error: "Quarantine already released" }), { status: 409 });
    await expect(platform.release("q1")).rejects.toThrow("Quarantine already released");
    respond = () => new Response("<html>gateway</html>", { status: 502 });
    await expect(platform.settings()).rejects.toThrow("Request failed (502)");
    respond = () => new Response(JSON.stringify({ error: "" }), { status: 500 });
    await expect(platform.settings()).rejects.toThrow("Request failed (500)");
  });
});
