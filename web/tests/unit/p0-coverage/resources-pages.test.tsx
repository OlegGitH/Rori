// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { DataPage, MCPPage, NetworkAccessPage, ToolRegistryPage } from "@/features/platform/resources";
import type { MCPServer, MCPTool, ToolEntry } from "@/types/platform";

const platform = vi.hoisted(() => ({ tools: vi.fn(), setToolPolicy: vi.fn(), mcpServers: vi.fn(), addMCPServer: vi.fn(), setMCPServerStatus: vi.fn(), discoverMCP: vi.fn(), pinMCP: vi.fn(), data: vi.fn(), exportURL: vi.fn((k: string) => `/export?category=${k}`), network: vi.fn(), settings: vi.fn(), updateSettings: vi.fn(), addEgressRule: vi.fn(), removeEgressRule: vi.fn() }));
vi.mock("@/services/platform", () => ({ platform }));

const now = "2026-10-25T12:00:00Z";
const tool = (name: string, patch: Partial<ToolEntry> = {}): ToolEntry => ({ name, kind: "specialist", roles: [], description: `${name} description`, risk: "low", effect: "", approvable: true, lockable: true, mode: "auto", note: "kept", granted_to: ["research"], calls_30d: 3, open_findings: 0, last_called: null, ...patch });
const mcpTool = (name: string, state: MCPTool["state"], patch: Partial<MCPTool> = {}): MCPTool => ({ name, description: `${name} tool`, input_schema: {}, schema_hash: "abcdef0123456789", pinned_hash: null, state, first_seen: now, last_seen: now, ...patch });
const server = (patch: Partial<MCPServer> = {}): MCPServer => ({ id: "s1", name: "Docs MCP", url: "https://mcp.example.test/mcp", status: "enabled", server_info: { serverInfo: { name: "docs-server", version: "1.2" } }, last_discovered_at: now, last_error: "", created_by: "owner", created_at: now,
  tools: [mcpTool("search", "pinned", { pinned_hash: "abcdef0123456789" }), mcpTool("fetch", "drifted", { pinned_hash: "0000aaaa1111bbbb" }), mcpTool("write", "new")], ...patch });
const settings = { device_reads: true, device_commands: false, max_specialist_turns: 8, max_jobs: 12, max_manager_rounds: 8, firewall_mode: "flag", egress_enforced: true, updated_by: "owner", updated_at: now };
const loaded = (text: string) => screen.findByText(text, {}, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  platform.exportURL.mockImplementation((k: string) => `/export?category=${k}`);
  platform.tools.mockResolvedValue({ tools: [tool("web.search"), tool("device.shell", { kind: "device", risk: "high", mode: "approval", requires_approval: true, calls_30d: 7 }), tool("report.finish", { lockable: false, approvable: false, granted_to: null, calls_30d: 0 }), tool("files.write", { approvable: false, mode: "disabled" })], mcp_servers: [server()] });
  platform.mcpServers.mockResolvedValue([server()]);
  platform.data.mockResolvedValue([{ key: "runs", label: "Runs", sensitivity: "internal", records: 1200, oldest: "2026-09-01T00:00:00Z", newest: now }, { key: "credentials", label: "Credentials", sensitivity: "secret", records: 3, oldest: "2026-08-01T00:00:00Z", newest: now }, { key: "empty", label: "Empty", sensitivity: "confidential", records: 0, oldest: null, newest: null }]);
  platform.network.mockResolvedValue({ enforced: true, rules: [{ host: "api.openai.com", note: "Models", created_by: "owner", created_at: now }], destinations: [{ host: "api.openai.com", purpose: "Model provider", allowed: true }, { host: "hooks.example.test", purpose: "Webhook", allowed: false }] });
  platform.settings.mockResolvedValue(settings);
  for (const fn of [platform.setToolPolicy, platform.addMCPServer, platform.setMCPServerStatus, platform.discoverMCP, platform.pinMCP, platform.updateSettings, platform.addEgressRule, platform.removeEgressRule]) fn.mockResolvedValue({});
});
afterEach(() => { cleanup(); });

describe("tool registry", () => {
  it("summarizes policies and offers only the options each tool supports", async () => {
    render(<ToolRegistryPage />);
    await loaded("web.search");
    expect(screen.getByText("1 disabled · 1 gated")).toBeDefined();
    expect(screen.getByText("Calls (30 d)", { selector: "span" }).closest(".rounded-lg")?.textContent).toContain("13");
    expect(within(screen.getByRole("combobox", { name: "Policy for web.search" })).getAllByRole("option").map((o) => o.textContent)).toEqual(["Enabled", "Needs approval", "Disabled"]);
    expect(within(screen.getByRole("combobox", { name: "Policy for files.write" })).getAllByRole("option").map((o) => o.textContent)).toEqual(["Enabled", "Disabled"]);
    expect(screen.getByText("Always on")).toBeDefined();
    expect(screen.getByText("Always requires exact approval")).toBeDefined();
    expect(screen.getAllByText("—").length).toBeGreaterThan(0);
  });

  it("changes a policy keeping its note, filters by kind and shows a rejected change inline", async () => {
    platform.setToolPolicy.mockResolvedValueOnce({}).mockRejectedValueOnce(new Error("Tool is required by an active run"));
    render(<ToolRegistryPage />);
    await loaded("web.search");
    fireEvent.change(screen.getByRole("combobox", { name: "Policy for web.search" }), { target: { value: "approval" } });
    await waitFor(() => expect(platform.setToolPolicy).toHaveBeenCalledWith("web.search", "approval", "kept"));
    await waitFor(() => expect(platform.tools).toHaveBeenCalledTimes(2));
    fireEvent.change(screen.getByRole("combobox", { name: "Policy for device.shell" }), { target: { value: "disabled" } });
    expect(await screen.findByText("Tool is required by an active run")).toBeDefined();
    fireEvent.change(screen.getByRole("combobox", { name: "Filter by kind" }), { target: { value: "device" } });
    expect(screen.queryByText("web.search")).toBeNull();
    expect(screen.getByText("device.shell")).toBeDefined();
  });
});

describe("MCP security", () => {
  it("shows drift, pins unaccepted contracts and controls a server", async () => {
    render(<MCPPage />);
    await loaded("Docs MCP");
    expect(screen.getByText("1 drifted")).toBeDefined();
    expect(screen.getByText(/docs-server 1\.2 · discovered/)).toBeDefined();
    expect(screen.getByText("pinned 0000aaaa1111")).toBeDefined();
    expect(screen.getByText("2 tools have a contract you have not accepted.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Review done — pin all" }));
    await waitFor(() => expect(platform.pinMCP).toHaveBeenCalledWith("s1", ["fetch", "write"]));
    await waitFor(() => expect((screen.getAllByRole("button", { name: "Pin" })[0] as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getAllByRole("button", { name: "Pin" })[0]);
    await waitFor(() => expect(platform.pinMCP).toHaveBeenCalledWith("s1", ["fetch"]));
    await waitFor(() => expect((screen.getByRole("button", { name: /Rediscover/ }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: /Rediscover/ }));
    await waitFor(() => expect(platform.discoverMCP).toHaveBeenCalledWith("s1"));
    await waitFor(() => expect((screen.getByRole("button", { name: "Disable" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: "Disable" }));
    await waitFor(() => expect(platform.setMCPServerStatus).toHaveBeenCalledWith("s1", "disabled"));
  });

  it("registers a server with trimmed values and reports discovery errors", async () => {
    platform.mcpServers.mockResolvedValue([server({ id: "s2", name: "Broken MCP", status: "disabled", tools: [], last_error: "TLS handshake failed", server_info: null })]);
    render(<MCPPage />);
    await loaded("Broken MCP");
    expect(screen.getByText("no drift")).toBeDefined();
    expect(screen.getByText("TLS handshake failed")).toBeDefined();
    expect(screen.getByText("No tools discovered.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Enable" })).toBeDefined();
    fireEvent.change(screen.getByRole("textbox", { name: "Name" }), { target: { value: "  Tickets  " } });
    fireEvent.change(screen.getByRole("textbox", { name: "Streamable HTTP endpoint" }), { target: { value: " https://tickets.example.test/mcp " } });
    fireEvent.click(screen.getByRole("button", { name: /Register/ }));
    await loaded("Server registered and discovered.");
    expect(platform.addMCPServer).toHaveBeenCalledWith("Tickets", "https://tickets.example.test/mcp");
    expect((screen.getByRole("textbox", { name: "Name" }) as HTMLInputElement).value).toBe("");
  });

  it("shows an empty registry", async () => {
    platform.mcpServers.mockResolvedValue([]);
    render(<MCPPage />);
    expect(await loaded("No MCP servers registered")).toBeDefined();
  });
});

describe("data inventory", () => {
  it("totals records by sensitivity and exports only non-empty categories", async () => {
    render(<DataPage />);
    await loaded("Credentials");
    expect(screen.getByText("Records", { selector: "span" }).closest(".rounded-lg")?.textContent).toContain("1,203");
    expect(screen.getByText("Confidential records").closest(".rounded-lg")?.textContent).toContain("3");
    expect(screen.getByText("secret")).toBeDefined();
    const links = screen.getAllByRole("link", { name: /Export/ });
    expect(links.map((a) => a.getAttribute("href"))).toEqual(["/export?category=runs", "/export?category=credentials"]);
  });
});

describe("network access", () => {
  it("allows a host, allows a blocked destination and removes a rule", async () => {
    render(<NetworkAccessPage />);
    await loaded("Destinations in use");
    expect(screen.getByText("enforced")).toBeDefined();
    expect(screen.getByText("blocked")).toBeDefined();
    fireEvent.change(screen.getByRole("textbox", { name: "Host" }), { target: { value: " *.example.test " } });
    fireEvent.change(screen.getByRole("textbox", { name: "Note" }), { target: { value: " Webhooks " } });
    // The form button comes before the per-destination one.
    fireEvent.click(screen.getAllByRole("button", { name: "Allow" })[0]);
    await waitFor(() => expect(platform.addEgressRule).toHaveBeenCalledWith("*.example.test", "Webhooks"));
    await waitFor(() => expect((screen.getAllByRole("button", { name: "Allow" })[1] as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getAllByRole("button", { name: "Allow" })[1]);
    await waitFor(() => expect(platform.addEgressRule).toHaveBeenCalledWith("hooks.example.test", "Webhook"));
    await waitFor(() => expect((screen.getByRole("button", { name: "Remove api.openai.com" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: "Remove api.openai.com" }));
    await waitFor(() => expect(platform.removeEgressRule).toHaveBeenCalledWith("api.openai.com"));
  });

  it("surfaces the backend's refusal to remove the last host while enforced", async () => {
    platform.removeEgressRule.mockRejectedValueOnce(new Error("turn off egress enforcement before removing the last allowed host"));
    render(<NetworkAccessPage />);
    await loaded("Destinations in use");
    fireEvent.click(screen.getByRole("button", { name: "Remove api.openai.com" }));
    expect(await screen.findByText("turn off egress enforcement before removing the last allowed host")).toBeDefined();
  });

  it("switches enforcement, and cannot enforce an empty allowlist", async () => {
    render(<NetworkAccessPage />);
    await loaded("Destinations in use");
    fireEvent.click(screen.getByRole("switch", { name: /Enforce the allowlist/ }));
    await loaded("Egress allowlist off.");
    expect(platform.updateSettings).toHaveBeenCalledWith({ ...settings, egress_enforced: false });
    cleanup();
    platform.network.mockResolvedValue({ enforced: false, rules: [], destinations: [] });
    render(<NetworkAccessPage />);
    await loaded("No hosts allowed yet.");
    expect(screen.getByText("not enforced")).toBeDefined();
    expect((screen.getByRole("switch", { name: /Enforce the allowlist/ }) as HTMLInputElement).disabled).toBe(true);
    expect(screen.getByText("Add at least one host first.")).toBeDefined();
  });
});
