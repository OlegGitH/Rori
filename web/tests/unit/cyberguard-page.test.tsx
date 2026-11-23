// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { CyberGuardOverview } from "@/services/cyberguard";

const service = vi.hoisted(() => ({ overview: vi.fn(), authFailures: vi.fn(), createAsset: vi.fn(), updateAsset: vi.fn(), removeAsset: vi.fn(), plantHoneytoken: vi.fn(), revokeHoneytoken: vi.fn(), createHypothesis: vi.fn(), updateHypothesis: vi.fn(), investigations: vi.fn(), assignInvestigation: vi.fn() }));
const role = vi.hoisted(() => ({ value: "admin" }));
vi.mock("@/services/cyberguard", async (importOriginal) => ({ ...await importOriginal<typeof import("@/services/cyberguard")>(), cyberguard: service }));
vi.mock("@/features/platform/shared", async (importOriginal) => ({ ...await importOriginal<typeof import("@/features/platform/shared")>(), loadSignedInRole: async () => role.value }));
import { CyberGuardPage } from "@/features/cyberguard/cyberguard-page";

const overview = (patch: Partial<CyberGuardOverview> = {}): CyberGuardOverview => ({
  assets: [{ id: "a1", ref: "AST-001", name: "Rori API", kind: "application", url: "http://127.0.0.1:8080", version: "0.2.36", exposure: "private", owner: "", telemetry: ["identity"], notes: "", status: "active", created_by: "u", created_at: "2026-11-14T00:00:00Z", updated_at: "2026-11-14T00:00:00Z" }],
  techniques: [{ id: "T1110", name: "Brute force", tactic: "Credential access", rules: ["auth-failure-burst"], covered: true }, { id: "T1190", name: "Exploit public-facing application", tactic: "Initial access", rules: [], covered: false, note: "Needs WAF telemetry" }],
  hypotheses: [{ id: "h1", ref: "THR-001", title: "Token stuffing", horizon_days: 30, status: "proposed", assets: [], fields: { preconditions: "A token leaks" }, owner: "", review_at: "2026-11-29T00:00:00Z", expires_at: "2026-12-14T00:00:00Z", revision: 1, created_by: "u", created_at: "", updated_at: "" }],
  honeytokens: [{ id: "k1", ref: "HNY-001", label: "decoy in CI", placement: "Actions secret", created_by: "u", created_at: "", revoked_at: null, last_tripped_at: "2026-11-14T01:00:00Z", trips: 2 }],
  findings: { identity: { high: 1 }, authority: { medium: 2 }, honeytoken: { critical: 1 } },
  auth_failures_24h: 3, unattributed_24h: 7, firewall_mode: "flag", egress_enforced: false, last_scan: "2026-11-14T01:00:00Z",
  telemetry_kinds: ["application", "identity", "endpoint", "network", "supply_chain"], hypothesis_fields: ["preconditions", "sequence", "support", "contradictions", "impact", "confidence", "indicators", "verification", "prevention"], ...patch,
});

beforeEach(() => {
  vi.resetAllMocks(); role.value = "admin";
  service.overview.mockResolvedValue(overview());
  service.investigations.mockResolvedValue({ tasks: [{ id: "t9", ref: "ALT-000099", agent_id: "ag1", project_id: "p-cg", title: "CyberGuard investigation abc", status: "awaiting_review", created_at: "2026-11-14T02:00:00Z", updated_at: "" }], agents: [{ id: "ag1", ref: "ALN-000054", name: "Claude Code session", runtime: "manual", status: "active", project_ids: ["p-cg"] }] });
  service.assignInvestigation.mockResolvedValue({ id: "t10", ref: "ALT-000100", agent_id: "ag1", project_id: "p-cg", title: "CyberGuard investigation def", status: "queued", created_at: "", updated_at: "" });
  service.authFailures.mockResolvedValue([{ id: 1, method: "honeytoken", token_hint: "abc123def456", remote_ip: "203.0.113.9", user_agent: "curl", path: "/v1/projects", reason: "honeytoken", created_at: "2026-11-14T01:00:00Z" }]);
  vi.stubGlobal("fetch", vi.fn(async (url: string) => Response.json(String(url).includes("/projects") ? [{ id: "p-cg", title: "Rori CyberGuard" }] : { id: "run-1" }, { status: String(url).includes("/missions") ? 202 : 200 })));
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("CyberGuard page", () => {
  it("shows coverage, blind techniques, honeytoken use and the unattributed count for an administrator", async () => {
    render(<CyberGuardPage />);
    expect(await screen.findByText("1 of 2 rule mappings available")).toBeTruthy();
    expect(screen.getByText("auth-failure-burst")).toBeTruthy();
    expect(screen.getByText(/Needs WAF telemetry/)).toBeTruthy();
    expect(screen.getByText(/2 uses recorded: someone copied a decoy/)).toBeTruthy();
    expect(screen.getByText(/7 more not attributable/)).toBeTruthy();
    expect(screen.getByText("Egress allowlist not enforced")).toBeTruthy();
    expect(screen.getByText("abc123def456")).toBeTruthy();
  });

  it("plants a honeytoken, shows the value once, and hides planting from non-administrators", async () => {
    service.plantHoneytoken.mockResolvedValue({ id: "k2", ref: "HNY-002", label: "x", placement: "", created_by: "u", created_at: "", revoked_at: null, last_tripped_at: null, trips: 0, token: "jv_pat_decoyvalue" });
    render(<CyberGuardPage />);
    await screen.findByText("decoy in CI");
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "decoy in vault" } });
    fireEvent.change(screen.getByLabelText("Where you will plant it"), { target: { value: "vault entry" } });
    fireEvent.click(screen.getByText("Plant decoy"));
    expect(await screen.findByText("jv_pat_decoyvalue")).toBeTruthy();
    expect(service.plantHoneytoken).toHaveBeenCalledWith("decoy in vault", "vault entry");
    fireEvent.click(screen.getByText("Done"));
    expect(screen.queryByText("jv_pat_decoyvalue")).toBeNull();
    cleanup();
    role.value = "operator";
    render(<CyberGuardPage />);
    await screen.findByText("decoy in CI");
    await waitFor(() => expect(screen.queryByText("Plant decoy")).toBeNull());
    expect(screen.queryByText("Revoke")).toBeNull();
  });

  it("enrolls an asset with its telemetry and records a hypothesis", async () => {
    service.createAsset.mockResolvedValue({}); service.createHypothesis.mockResolvedValue({});
    render(<CyberGuardPage />);
    await screen.findByText("Rori API");
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Radar" } });
    fireEvent.change(screen.getByLabelText("Address (http or https)"), { target: { value: "http://127.0.0.1:3100" } });
    fireEvent.click(screen.getByLabelText("identity"));
    fireEvent.click(screen.getByText("Enroll asset"));
    await waitFor(() => expect(service.createAsset).toHaveBeenCalledWith(expect.objectContaining({ name: "Radar", url: "http://127.0.0.1:3100", telemetry: ["identity"] })));
    fireEvent.click(screen.getByText("Record hypothesis"));
    fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Leaked CI token reused" } });
    fireEvent.change(screen.getByLabelText("Horizon"), { target: { value: "7" } });
    fireEvent.change(screen.getByLabelText("indicators"), { target: { value: "token-new-origin on the CI token" } });
    fireEvent.click(screen.getByText("Save hypothesis"));
    await waitFor(() => expect(service.createHypothesis).toHaveBeenCalledWith({ title: "Leaked CI token reused", horizon_days: 7, fields: { indicators: "token-new-origin on the CI token" } }));
  });

  it("moves a hypothesis through review and assigns an investigation to an Alien agent of the CyberGuard project", async () => {
    service.updateHypothesis.mockResolvedValue({});
    render(<CyberGuardPage />);
    const row = (await screen.findByText("Token stuffing")).closest("article")!;
    fireEvent.click(within(row).getByText("Mark under review"));
    await waitFor(() => expect(service.updateHypothesis).toHaveBeenCalledWith("h1", { status: "under_review",expected_revision:1 }));
    await waitFor(() => expect(service.investigations).toHaveBeenCalledWith("p-cg"));
    expect(await screen.findByText("ALT-000099")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Alien agent"), { target: { value: "ag1" } });
    fireEvent.change(screen.getByLabelText("Focus (optional)"), { target: { value: "the burst" } });
    fireEvent.click(screen.getByText("Assign investigation"));
    await waitFor(() => expect(service.assignInvestigation).toHaveBeenCalledWith("p-cg", "ag1", "the burst"));
    expect((await screen.findByText(/Assigned ALT-000100/)).textContent).toContain("claim it");
    expect(screen.getByRole("link", { name: "Alien Agents" }).getAttribute("href")).toBe("/alien-agents#task=t10");
    const fetchMock = fetch as unknown as ReturnType<typeof vi.fn>;
    expect(fetchMock.mock.calls.some((c) => String(c[0]).includes("/missions"))).toBe(false);
  });

  it("explains an unavailable backend without inventing records", async () => {
    service.overview.mockRejectedValue(new Error("forbidden"));
    render(<CyberGuardPage />);
    expect((await screen.findByText("forbidden"))).toBeTruthy();
    expect(screen.queryByText("Rori API")).toBeNull();
  });
});
