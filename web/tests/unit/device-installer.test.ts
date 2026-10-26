import { describe, expect, it } from "vitest";
import { createDeviceInstaller } from "@/services/device-installer";
import type { DeviceEnrollment } from "@/types/auth";

const enrollment: DeviceEnrollment = {
  id: "enrollment-1",
  ref: "ENR-001",
  code: "one-time-secret",
  name: "Build PC",
  capabilities: ["system.info", "workspace.read"],
  workspace: "C:\\ProgramData\\JARVIS\\workspace",
  server_url: "https://jarvis.example",
  temporal_address: "",
  temporal_namespace: "",
  status: "pending",
  expires_at: "2030-01-01T00:00:00Z",
  created_at: "2029-12-31T23:45:00Z",
};

describe("device installer generation", () => {
  it("creates an elevated architecture-aware Windows bootstrapper", () => {
    const result = createDeviceInstaller(enrollment, "windows");
    expect(result.fileName).toBe("jarvis-connect-ENR-001.ps1");
    expect(result.content).toContain("-Verb RunAs");
    expect(result.content).toContain("binaries/windows/$arch");
    expect(result.content).toContain("'AMD64'");
    expect(result.content).toContain("'ARM64'");
    expect(result.content).toContain("X-Jarvis-Enrollment-Code");
    expect(result.content).toContain("jarvis-device.exe");
  });

  it("keeps the Unix bootstrapper scoped to macOS and Linux", () => {
    const result = createDeviceInstaller(enrollment, "unix");
    expect(result.fileName).toBe("jarvis-connect-ENR-001.sh");
    expect(result.content).toContain("Darwin-arm64");
    expect(result.content).toContain("Linux-x86_64");
    expect(result.content).not.toContain("binaries/windows");
  });

  it("refuses to create a reusable installer without its one-time code", () => {
    expect(() =>
      createDeviceInstaller({ ...enrollment, code: undefined }, "windows"),
    ).toThrow("one-time installer is unavailable");
  });
});
