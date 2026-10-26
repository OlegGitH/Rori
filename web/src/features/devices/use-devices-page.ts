"use client";

import { hasFreshHeartbeat } from "@/lib/heartbeat";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useControlPlane } from "@/hooks/use-control-plane";
import { deviceEnrollmentService, type CreateDeviceEnrollment } from "@/services/device-enrollments";
import { createDeviceInstaller, type DeviceInstallerPlatform } from "@/services/device-installer";
import type { DeviceEnrollment } from "@/types/auth";
import type { BackendDeviceJob } from "@/types/control-plane";

const templates: Record<BackendDeviceJob["action"], Record<string, unknown>> = {
  "system.info": {},
  "workspace.list": { path: "" },
  "workspace.read": { path: "README.md", max_bytes: 262144 },
  "command.run": { argv: ["git", "status", "--short"], cwd: "" },
};

export const deviceActions = Object.keys(templates) as BackendDeviceJob["action"][];
export const activeDeviceJob = (status: BackendDeviceJob["status"]) => ["queued", "dispatched", "running", "cancel_requested"].includes(status);
export const deviceEnrollmentExpired = (item: DeviceEnrollment, referenceTime: number) => item.status === "pending" && Date.parse(item.expires_at) <= referenceTime;
export const formatDeviceBytes = (value: number) => value < 1024 ? `${value} B` : value < 1024 * 1024 ? `${(value / 1024).toFixed(1)} KB` : `${(value / 1024 / 1024).toFixed(1)} MB`;

export function useDevicesPage() {
  const { snapshot, dispatchDeviceJob, cancelDeviceJob, updateDevice } = useControlPlane();
  const [deviceID, setDeviceID] = useState("");
  const [action, setAction] = useState<BackendDeviceJob["action"]>("system.info");
  const [input, setInput] = useState(JSON.stringify(templates["system.info"], null, 2));
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [enrollments, setEnrollments] = useState<DeviceEnrollment[]>([]);
  const [provisioning, setProvisioning] = useState(false);
  const [provisionError, setProvisionError] = useState("");
  const [installerPlatform, setInstallerPlatform] = useState<DeviceInstallerPlatform>("unix");
  const [provision, setProvision] = useState<CreateDeviceEnrollment>({ name: "", capabilities: ["system.info", "workspace.list", "workspace.read"], workspace: "~/Projects", server_url: "", expires_minutes: 15 });
  const devices = snapshot.devices;
  const jobs = snapshot.deviceJobs;
  const referenceTime = Date.parse(snapshot.fetchedAt);
  const usableDevices = devices.filter((device) => device.status === "active");
  const selected = usableDevices.some((device) => device.id === deviceID) ? deviceID : usableDevices[0]?.id || "";
  const online = useMemo(() => {
    const fetchedAt = Date.parse(snapshot.fetchedAt);
    return new Set(devices.filter((device) => device.status === "active" && hasFreshHeartbeat(device.last_seen_at, fetchedAt)).map((device) => device.id));
  }, [devices, snapshot.fetchedAt]);

  useEffect(() => {
    const frame = requestAnimationFrame(() => setProvision((current) => ({ ...current, server_url: window.location.origin })));
    deviceEnrollmentService.list().then(setEnrollments).catch(() => undefined);
    return () => cancelAnimationFrame(frame);
  }, []);

  const toggleCapability = (capability: string) => setProvision((current) => ({ ...current, capabilities: current.capabilities.includes(capability) ? current.capabilities.filter((item) => item !== capability) : [...current.capabilities, capability] }));
  const downloadInstaller = (enrollment: DeviceEnrollment) => {
    try {
      const installer = createDeviceInstaller(enrollment, installerPlatform);
      const href = URL.createObjectURL(new Blob([installer.content], { type: installer.mediaType }));
      const anchor = document.createElement("a");
      anchor.href = href; anchor.download = installer.fileName; anchor.click(); URL.revokeObjectURL(href);
    } catch (error) {
      setProvisionError(error instanceof Error ? error.message : "Unable to create the installer.");
    }
  };
  const provisionDevice = async (event: FormEvent) => {
    event.preventDefault(); setProvisioning(true); setProvisionError("");
    try {
      const created = await deviceEnrollmentService.create(provision);
      setEnrollments((current) => [created, ...current]);
      downloadInstaller(created);
      setProvision((current) => ({ ...current, name: "" }));
    } catch (error) {
      setProvisionError(error instanceof Error ? error.message : "Provisioning failed");
    } finally { setProvisioning(false); }
  };
  const chooseAction = (next: BackendDeviceJob["action"]) => { setAction(next); setInput(JSON.stringify(templates[next], null, 2)); };
  const submit = async () => {
    setMessage("");
    let parsed: Record<string, unknown>;
    try { parsed = JSON.parse(input) as Record<string, unknown>; }
    catch { setMessage("Input must be a valid JSON object."); return; }
    setBusy(true);
    try {
      const result = await dispatchDeviceJob({ device_id: selected, action, input: parsed });
      setMessage("proposal_hash" in result ? `Approval ${result.ref || result.id} is pending. The command will become a device job only after explicit approval.` : `Submitted ${result.ref || result.id}. The worker may finish after you leave this page.`);
    } catch (error) { setMessage(error instanceof Error ? error.message : "Submission failed"); }
    finally { setBusy(false); }
  };
  const changeInstallerPlatform = (platform: DeviceInstallerPlatform) => {
    setInstallerPlatform(platform);
    setProvision((current) => ({ ...current, workspace: platform === "windows" ? "C:\\ProgramData\\JARVIS\\workspace" : "~/Projects" }));
  };
  const revokeEnrollment = async (id: string) => {
    setProvisionError("");
    try {
      await deviceEnrollmentService.revoke(id);
      setEnrollments((current) => current.map((entry) => entry.id === id ? { ...entry, status: "revoked" } : entry));
    } catch (error) {
      // The button fires and forgets; without this the failure was silent and the enrollment looked revocable.
      setProvisionError(`Could not revoke the enrollment: ${error instanceof Error ? error.message : "request failed"}`);
    }
  };
  return { snapshot, cancelDeviceJob, updateDevice, setDeviceID, action, input, setInput, busy, message, enrollments, provisioning, provisionError, installerPlatform, provision, setProvision, devices, jobs, referenceTime, usableDevices, selected, online, toggleCapability, provisionDevice, downloadInstaller, chooseAction, submit, changeInstallerPlatform, revokeEnrollment };
}
