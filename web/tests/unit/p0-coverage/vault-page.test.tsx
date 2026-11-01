// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { VaultPage } from "@/features/system/vault-page";
import type { VaultCredential, VaultCredentialTestResult } from "@/types/vault";
const service = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), rotate: vi.fn(), revoke: vi.fn(), test: vi.fn() }));
vi.mock("@/services/vault", () => ({ vaultService: service }));
// Those independent panels have their own service contracts. This suite mounts
// the actual credential form, table, confirmations and connection-test controls.
vi.mock("@/features/system/provider-advisor-panel", () => ({ ProviderAdvisorPanel: () => null }));
vi.mock("@/features/system/apinex-panel", () => ({ APINexPanel: () => null }));
vi.mock("@/features/system/provider-finder", () => ({ ProviderFinder: () => null }));
const credential = (patch: Partial<VaultCredential> = {}): VaultCredential => ({ id: "credential-one", provider: "openai", label: "Work key", base_url: "", workspace_id: "", last_four: "fake", status: "active", key_version: 1, created_at: "2026-10-24T12:00:00Z", updated_at: "2026-10-24T12:00:00Z", last_used_at: null, last_tested_at: null, last_test_status: null, last_test_model: "", last_test_latency_ms: null, ...patch });
const connected: VaultCredentialTestResult = { status: "connected", provider: "openai", model: "test-model", latency_ms: 12, checked_at: "2026-10-24T12:00:00Z" };
const row = (label = "Work key") => within(screen.getByText(label).closest("tr")!);
const fill = () => {
  fireEvent.change(screen.getByLabelText(/^Label/), { target: { value: "New fake key" } });
  fireEvent.change(screen.getByLabelText(/^API key or token/), { target: { value: "fake-test-secret" } });
};
async function mount(items = [credential()]) { service.list.mockResolvedValueOnce(items); render(<VaultPage />); await waitFor(() => expect(service.list).toHaveBeenCalled()); if (items.length) await screen.findByText(items[0].label); else await screen.findByText("No provider credentials stored"); }
beforeEach(() => { vi.resetAllMocks(); service.create.mockResolvedValue(credential({ id: "new", label: "New fake key" })); service.test.mockResolvedValue(connected); });
afterEach(cleanup);

describe("credential vault user authority and secret lifecycle", () => {
  it("loads masked metadata without testing or returning a secret automatically", async () => {
    await mount(); expect(row().getByText(/fake/)).toBeDefined();
    expect(service.test).not.toHaveBeenCalled(); expect(service.create).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^API key or token/).getAttribute("type")).toBe("password");
  });
  it("saves only on explicit submission, clears the secret, and requires a separate test", async () => {
    await mount([]); fill(); expect(service.create).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Encrypt and store" }));
    await screen.findByText(/New fake key was encrypted/);
    expect(service.create).toHaveBeenCalledWith({ provider: "openai", label: "New fake key", secret: "fake-test-secret", base_url: "", workspace_id: "" });
    expect((screen.getByLabelText(/^API key or token/) as HTMLInputElement).value).toBe("");
    expect(screen.queryByText("fake-test-secret")).toBeNull(); expect(service.test).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Run test" })).toBeDefined();
  });
  it.each([new Error("Encryption unavailable"), null])("retains the draft after a save failure and permits retry (%s)", async cause => {
    await mount([]); fill(); service.create.mockRejectedValueOnce(cause);
    fireEvent.click(screen.getByRole("button", { name: "Encrypt and store" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not store credential");
    expect((screen.getByLabelText(/^API key or token/) as HTMLInputElement).value).toBe("fake-test-secret");
    fireEvent.click(screen.getByRole("button", { name: "Encrypt and store" })); await screen.findByText(/New fake key was encrypted/);
    expect(service.create).toHaveBeenCalledTimes(2);
  });
  it("disables resubmission while storage is pending", async () => {
    await mount([]); fill(); let resolve!: (item: VaultCredential) => void;
    service.create.mockReturnValueOnce(new Promise<VaultCredential>(ok => { resolve = ok; }));
    fireEvent.click(screen.getByRole("button", { name: "Encrypt and store" }));
    expect((screen.getByRole("button", { name: "Encrypting…" }) as HTMLButtonElement).disabled).toBe(true);
    await act(async () => { resolve(credential({ label: "New fake key" })); });
    expect(service.create).toHaveBeenCalledTimes(1);
  });
  it("takes the user to market-data verification instead of spending LLM quota", async () => {
    await mount([]); fireEvent.change(screen.getByLabelText(/^Provider/), { target: { value: "twelvedata" } }); fill();
    service.create.mockResolvedValueOnce(credential({ provider: "twelvedata", label: "New fake key" }));
    fireEvent.click(screen.getByRole("button", { name: "Encrypt and store" }));
    await screen.findByText(/Select it in Investment Idea Lab/);
    expect((screen.getByRole("button", { name: "Test in Investment Lab" }) as HTMLButtonElement).disabled).toBe(true);
    expect(service.test).not.toHaveBeenCalled();
  });
  it("keeps merchant connections outside model testing and generic rotation", async () => {
    await mount([credential({ provider: "stripe-store" })]);
    expect((screen.getByRole("button", { name: "Verify in IncomeManager" }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Rotate" }) as HTMLButtonElement).disabled).toBe(true);
    expect(service.test).not.toHaveBeenCalled();
    expect(service.rotate).not.toHaveBeenCalled();
  });

  it("does not test broker credentials using a model endpoint", async () => {
    await mount([credential({ provider: "broker-alpaca" })]);
    expect((screen.getByRole("button", { name: "Verify in Investment Lab" }) as HTMLButtonElement).disabled).toBe(true);
    expect(service.test).not.toHaveBeenCalled();
  });
  it("requires explicit model-test confirmation and passes the chosen model and workspace", async () => {
    await mount([credential({ provider: "anthropic", workspace_id: "wrkspc_old" })]);
    fireEvent.click(row().getByRole("button", { name: "Test" })); expect(service.test).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText("Test model for Work key"), { target: { value: " selected-model " } });
    fireEvent.change(screen.getByLabelText("Workspace ID for Work key"), { target: { value: " wrkspc_selected " } });
    fireEvent.click(screen.getByRole("button", { name: "Run test" })); await screen.findByText("Connected");
    expect(service.test).toHaveBeenCalledWith("credential-one", "selected-model", "wrkspc_selected");
    expect(row().getByText("wrkspc_selected")).toBeDefined();
  });
  it("disables model tests when the model is blank", async () => {
    await mount([credential({ provider: "custom" })]); fireEvent.click(row().getByRole("button", { name: "Test" }));
    expect((screen.getByRole("button", { name: "Run test" }) as HTMLButtonElement).disabled).toBe(true);
  });
  it("shows a failed model result without claiming the credential is connected", async () => {
    await mount(); service.test.mockResolvedValueOnce({ ...connected, status: "failed", error: "Credits exhausted" });
    fireEvent.click(row().getByRole("button", { name: "Test" })); fireEvent.click(screen.getByRole("button", { name: "Run test" }));
    await screen.findByText("Credits exhausted"); expect(screen.queryByText("Connected")).toBeNull(); expect(row().queryByText("connected")).toBeNull();
  });
  it.each([new Error("Forbidden"), null])("surfaces test errors instead of claiming connection (%s)", async cause => {
    await mount(); service.test.mockRejectedValueOnce(cause);
    fireEvent.click(row().getByRole("button", { name: "Test" })); fireEvent.click(screen.getByRole("button", { name: "Run test" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Credential test failed");
    expect(screen.queryByText("Connected")).toBeNull();
  });
  it("requires a second confirmation to revoke, and keeps the record as audit metadata", async () => {
    await mount(); fireEvent.click(row().getByRole("button", { name: "Revoke" })); expect(service.revoke).not.toHaveBeenCalled();
    fireEvent.click(row().getByRole("button", { name: "Cancel" })); expect(service.revoke).not.toHaveBeenCalled();
    fireEvent.click(row().getByRole("button", { name: "Revoke" })); service.revoke.mockResolvedValueOnce(credential({ status: "revoked" }));
    fireEvent.click(row().getByRole("button", { name: "Confirm revoke" })); await screen.findByText(/encrypted payload was removed/);
    expect(service.revoke).toHaveBeenCalledWith("credential-one"); expect(row().getByText("revoked")).toBeDefined(); expect(row().queryByRole("button", { name: "Test" })).toBeNull();
  });
  it.each([new Error("Not authorized"), null])("retains revocation confirmation on failure (%s)", async cause => {
    await mount(); service.revoke.mockRejectedValueOnce(cause); fireEvent.click(row().getByRole("button", { name: "Revoke" })); fireEvent.click(row().getByRole("button", { name: "Confirm revoke" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not revoke credential");
    expect(row().getByRole("button", { name: "Confirm revoke" })).toBeDefined();
  });
  it("does not carry a typed rotation secret into a different credential", async () => {
    await mount([credential(), credential({ id: "two", label: "Other key" })]);
    fireEvent.click(row().getByRole("button", { name: "Rotate" })); fireEvent.change(screen.getByPlaceholderText("New secret"), { target: { value: "fake-rotation-one" } });
    fireEvent.click(row("Other key").getByRole("button", { name: "Rotate" }));
    expect((screen.getByPlaceholderText("New secret") as HTMLInputElement).value).toBe(""); expect(service.rotate).not.toHaveBeenCalled();
  });
  it("clears a canceled rotation secret", async () => {
    await mount(); fireEvent.click(row().getByRole("button", { name: "Rotate" })); fireEvent.change(screen.getByPlaceholderText("New secret"), { target: { value: "fake-rotation" } });
    fireEvent.click(row().getByRole("button", { name: "Cancel" })); fireEvent.click(row().getByRole("button", { name: "Rotate" }));
    expect((screen.getByPlaceholderText("New secret") as HTMLInputElement).value).toBe("");
  });
  it("requires retesting after rotation instead of displaying an old successful test", async () => {
    await mount(); fireEvent.click(row().getByRole("button", { name: "Test" })); fireEvent.click(screen.getByRole("button", { name: "Run test" })); await screen.findByText("Connected");
    fireEvent.click(screen.getByRole("button", { name: "Close" })); fireEvent.click(row().getByRole("button", { name: "Rotate" }));
    fireEvent.change(screen.getByPlaceholderText("New secret"), { target: { value: "fake-new-secret" } }); service.rotate.mockResolvedValueOnce(credential({ last_four: "next" }));
    fireEvent.click(screen.getByRole("button", { name: "Replace key" })); await screen.findByText(/previous encrypted value was replaced/);
    expect(service.rotate).toHaveBeenCalledWith("credential-one", "fake-new-secret", "", "");
    fireEvent.click(row().getByRole("button", { name: "Test" })); expect(screen.queryByText("Connected")).toBeNull();
    expect(service.test).toHaveBeenCalledTimes(1);
  });
  it.each([new Error("Vault unavailable"), null])("retains a failed rotation for explicit retry (%s)", async cause => {
    await mount(); service.rotate.mockRejectedValueOnce(cause); fireEvent.click(row().getByRole("button", { name: "Rotate" })); fireEvent.change(screen.getByPlaceholderText("New secret"), { target: { value: "fake-new-secret" } });
    fireEvent.click(screen.getByRole("button", { name: "Replace key" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not rotate credential");
    expect((screen.getByPlaceholderText("New secret") as HTMLInputElement).value).toBe("fake-new-secret");
  });
  it.each([new Error("Not authorized"), null])("allows refresh after initial loading failure (%s)", async cause => {
    service.list.mockRejectedValueOnce(cause).mockResolvedValueOnce([credential()]); render(<VaultPage />);
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Could not load credentials");
    fireEvent.click(screen.getByRole("button", { name: "Refresh" })); await screen.findByText("Work key"); expect(screen.queryByRole("alert")).toBeNull();
  });
  it("shows a refresh error while preserving prior masked metadata", async () => {
    await mount(); service.list.mockRejectedValueOnce(new Error("Temporarily unavailable")); fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    await screen.findByRole("alert"); expect(row().getByText("Work key")).toBeDefined();
  });
});
