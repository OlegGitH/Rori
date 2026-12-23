// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { Approval } from "@/types/control-plane";

const control = vi.hoisted(() => ({ snapshot: { approvals: [] as Approval[] }, actOnApproval: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
import { ApprovalsPage } from "@/features/governance/governance-pages";

function approval(id: string, patch: Partial<Approval> = {}): Approval {
  return {
    id, agent: "Rori executive", mission: `Mission ${id}`, action: `Run command ${id}`, reason: "Needs a package install",
    target: "build-host-1", risk: 72, blastRadius: "One device", sensitivity: "Internal", impact: "Installs a package",
    reversible: false, confidence: null, evidence: 3, status: "pending",
    proposal: { action: "command.run", input: { argv: ["git", "status"], cwd: "." } }, proposalHash: "ab".repeat(32), ...patch,
  };
}
const card = (id: string) => screen.getByText(`Run command ${id}`).closest("div.grid")!.parentElement!.parentElement! as HTMLElement;

beforeEach(() => { vi.resetAllMocks(); control.snapshot = { approvals: [] }; control.actOnApproval.mockResolvedValue(undefined); });
afterEach(cleanup);

describe("human approval center", () => {
  it("shows an honest empty state and no decision controls when nothing is pending", () => {
    render(<ApprovalsPage />);
    expect(screen.getByText("No pending approval requests")).toBeTruthy();
    expect(screen.getByText("0 pending")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Approve once|Deny/ })).toBeNull();
  });

  it("shows the exact command, target and full proposal hash so a person approves what will really run", () => {
    control.snapshot.approvals = [approval("a1", { proposalHash: "0123456789abcdef0123456789abcdef", policy: "POL-DEVICE-COMMAND-01" })];
    render(<ApprovalsPage />);
    expect(screen.getByText("1 pending")).toBeTruthy();
    expect(screen.getByText("Run command a1")).toBeTruthy();
    expect(screen.getByText("build-host-1")).toBeTruthy();
    expect(screen.getByText("POL-DEVICE-COMMAND-01")).toBeTruthy();
    expect(screen.getByLabelText("Exact command").textContent).toBe("git status");
    expect(screen.getByText("SHA-256 0123456789abcdef0123456789abcdef")).toBeTruthy();
    expect(screen.getByText("3 records")).toBeTruthy();
    expect(screen.getByText("No")).toBeTruthy(); // Reversible: an irreversible action must say so.
  });

  it("never invents a hash or policy that the record does not have", () => {
    control.snapshot.approvals = [approval("a1", { proposalHash: undefined })];
    render(<ApprovalsPage />);
    expect(screen.getAllByText("—").length).toBe(1); // policy
    expect(screen.queryByText(/^SHA-256 /)).toBeNull();
  });

  it("refuses approval but still allows denial when the exact request is missing", () => {
    control.snapshot.approvals = [approval("a1", { proposal: undefined })];
    render(<ApprovalsPage />);
    expect(screen.getByRole("alert").textContent).toContain("cannot be approved");
    expect((screen.getByRole("button", { name: "Approve once" }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Deny" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("makes argument boundaries and hidden characters visible", () => {
    control.snapshot.approvals = [approval("a1", { proposal: { action: "command.run", input: { argv: ["git", "commit", "-m", "a b", "", "x\u202ey"], cwd: "sub dir" } } })];
    render(<ApprovalsPage />);
    expect(screen.getByLabelText("Exact command").textContent).toBe('git commit -m "a b" "" "x\\u202ey"');
    expect(screen.getByText('"sub dir"')).toBeTruthy();
  });

  it("shows the whole request for actions that are not commands", () => {
    control.snapshot.approvals = [approval("a1", { proposal: { kind: "mcp", target: "srv/create_issue", request: { title: "Hi" } } })];
    render(<ApprovalsPage />);
    expect(screen.getByLabelText("Exact proposed payload").textContent).toContain("create_issue");
  });

  it("decides on the saved record id when there is one, otherwise on the display id", async () => {
    control.snapshot.approvals = [approval("with-record", { recordId: "rec-77" }), approval("display-only")];
    render(<ApprovalsPage />);
    await act(async () => { fireEvent.click(within(card("with-record")).getByRole("button", { name: "Approve once" })); });
    await act(async () => { fireEvent.click(within(card("with-record")).getByRole("button", { name: "Deny" })); });
    await act(async () => { fireEvent.click(within(card("display-only")).getByRole("button", { name: "Approve once" })); });
    expect(control.actOnApproval.mock.calls).toEqual([["rec-77", "approve"], ["rec-77", "deny"], ["display-only", "approve"]]);
  });

  it("locks only the request being decided, so a second click cannot decide it twice, then releases it", async () => {
    let finish!: () => void;
    control.actOnApproval.mockReturnValueOnce(new Promise<void>((resolve) => { finish = resolve; }));
    control.snapshot.approvals = [approval("a1"), approval("a2")];
    render(<ApprovalsPage />);
    await act(async () => { fireEvent.click(within(card("a1")).getByRole("button", { name: "Approve once" })); });
    const first = within(card("a1"));
    expect(first.getByRole("button", { name: "Applying…" }).hasAttribute("disabled")).toBe(true);
    expect(first.getByRole("button", { name: "Deny" }).hasAttribute("disabled")).toBe(true);
    fireEvent.click(first.getByRole("button", { name: "Applying…" }));
    expect(control.actOnApproval).toHaveBeenCalledTimes(1);
    const second = within(card("a2"));
    expect(second.getByRole("button", { name: "Approve once" }).hasAttribute("disabled")).toBe(false);
    await act(async () => { finish(); });
    expect(within(card("a1")).getByRole("button", { name: "Approve once" }).hasAttribute("disabled")).toBe(false);
  });
});
