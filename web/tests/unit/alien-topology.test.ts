import { describe, expect, it } from "vitest";
import { alienTopologyMembers } from "@/features/alien-agents/alien-topology";
import type { AlienAgent, AlienTask } from "@/types/alien-agents";

const guest = { id: "guest", name: "Codex", status: "active", project_ids: ["atlas"] } as AlienAgent;
const task = { id: "saved-task", agent_id: "guest", project_id: "atlas", status: "running", lease_active: true, collaborators: ["jarvis", "research", "research"] } as AlienTask;

describe("Alien Agent topology truth", () => {
  it("uses saved leases and deduplicates collaboration roles", () => {
    const [member] = alienTopologyMembers([guest], [task], "atlas");
    expect(member.leaseActive).toBe(true);
    expect(member.roles).toEqual(["jarvis", "research"]);
    expect(member.href).toBe("/alien-agents#task=saved-task");
    expect(member.label).toBe("active task lease");
  });
  it("does not treat registration, expired or absent leases as online work", () => {
    expect(alienTopologyMembers([guest], [])[0].label).toBe("registered · no active lease");
    const [expired] = alienTopologyMembers([guest], [{ ...task, lease_active: false }]);
    expect(expired.leaseActive).toBe(false);
    expect(expired.interrupted).toBe(true);
    expect(expired.label).toBe("awaiting resume");
    expect(alienTopologyMembers([guest], [{ ...task, lease_active: undefined }])[0].leaseActive).toBe(false);
  });
  it("never marks suspended or revoked identities as active", () => {
    for (const status of ["suspended", "revoked"] as const) {
      const [member] = alienTopologyMembers([{ ...guest, status }], [task]);
      expect(member.leaseActive).toBe(false);
      expect(member.label).toBe(status);
    }
  });
  it("filters both identities and tasks by the selected project", () => {
    expect(alienTopologyMembers([guest], [task], "notes")).toEqual([]);
    const [member] = alienTopologyMembers([{ ...guest, project_ids: ["atlas", "notes"] }], [task], "notes");
    expect(member.tasks).toEqual([]);
    expect(member.roles).toEqual([]);
    expect(member.href).toBe("/alien-agents");
  });
  it("keeps reviewed history inspectable without a current collaboration edge", () => {
    const [member] = alienTopologyMembers([guest], [{ ...task, status: "accepted" }]);
    expect(member.roles).toEqual([]);
    expect(member.leaseActive).toBe(false);
    expect(member.href).toContain("saved-task");
  });
});
