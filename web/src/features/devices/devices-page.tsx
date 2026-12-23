"use client";

import Link from "next/link";
import {
  Cpu,
  Download,
  KeyRound,
  Laptop,
  Play,
  Plus,
  ShieldCheck,
  ShieldOff,
  StopCircle,
  Wifi,
  WifiOff,
} from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import type { BackendDeviceJob } from "@/types/control-plane";
import { activeDeviceJob, deviceActions, deviceEnrollmentExpired, formatDeviceBytes, useDevicesPage } from "./use-devices-page";
import { DevicePlatformGuide } from "./device-platform-guide";

/** The only route that grants command.run; the console installer stays read-only. */
const commandEnrollment = `make build
export RORI_API_TOKEN=...
bin/rori-device enroll \\
  -server https://rori.example.com \\
  -workspace "$HOME/Projects/my-project" \\
  -capabilities system.info,workspace.list,workspace.read,command.run \\
  -allow-command git,go
unset RORI_API_TOKEN
bin/rori-device run`;

export function DevicesPage() {
  const { cancelDeviceJob, updateDevice, setDeviceID, action, input, setInput, busy, message, enrollments, provisioning, provisionError, installerPlatform, provision, setProvision, devices, jobs, referenceTime, usableDevices, selected, online, toggleCapability, provisionDevice, downloadInstaller, chooseAction, submit, changeInstallerPlatform, revokeEnrollment } = useDevicesPage();
  return (
    <>
      <PageHeader
        title="Computer Agents"
        description="Install a resident agent, grant explicit capabilities, and dispatch durable work through its outbound signed HTTPS connection. Results are accepted only with a verified device signature."
      />
      <DevicePlatformGuide />
      <div className="grid gap-4 xl:grid-cols-[1.25fr_.75fr]">
        <div className="space-y-4">
          {devices.length === 0 ? (
            <Card>
              <CardContent className="py-10 text-center">
                <Laptop className="mx-auto mb-3 text-faint" size={32} />
                <h2 className="font-semibold text-ink">
                  No computer agents connected
                </h2>
                <p className="mx-auto mt-1 max-w-md text-xs text-muted">
                  Optional: a connected computer lets agents read files in the
                  workspace you choose. Running commands is a separate grant.
                </p>
                <ol className="mx-auto mt-4 max-w-md list-decimal space-y-1 pl-5 text-left text-xs leading-5 text-ink-2">
                  <li>
                    Name it under{" "}
                    <a
                      href="#provision"
                      className="font-semibold text-accent-text hover:underline"
                    >
                      Provision a computer
                    </a>{" "}
                    and download the installer.
                  </li>
                  <li>Run the installer on macOS, Linux, or Windows.</li>
                  <li>
                    Compare the fingerprint, then choose Verify and activate
                    here.
                  </li>
                </ol>
              </CardContent>
            </Card>
          ) : (
            devices.map((device) => {
              const isOnline = online.has(device.id);
              return (
                <Card key={device.id}>
                  <CardHeader>
                    <div className="flex items-center gap-3">
                      <span className="grid size-9 place-items-center rounded-md bg-accent-soft text-accent-text">
                        <Laptop size={17} />
                      </span>
                      <div>
                        <CardTitle>{device.name}</CardTitle>
                        <p className="mt-0.5 font-mono text-[10px] text-faint">
                          {device.ref} · {device.hostname}
                        </p>
                      </div>
                    </div>
                    <div className="flex gap-2">
                      <Badge
                        severity={
                          device.status === "revoked"
                            ? "critical"
                            : device.status === "suspended"
                              ? "warning"
                              : isOnline
                                ? "safe"
                                : "inactive"
                        }
                      >
                        {device.status === "active"
                          ? isOnline
                            ? "online"
                            : "offline"
                          : device.status}
                      </Badge>
                    </div>
                  </CardHeader>
                  <CardContent>
                    <div className="grid gap-3 text-xs sm:grid-cols-3">
                      <div>
                        <span className="block text-[10px] uppercase text-faint">
                          Runtime
                        </span>
                        <b>{device.platform}</b>
                        <span className="block text-faint">
                          resident agent {device.version}
                        </span>
                      </div>
                      <div>
                        <span className="block text-[10px] uppercase text-muted">
                          Identity
                        </span>
                        <b className="break-all font-mono text-[10px]">
                          {device.status === "pending"
                            ? device.key_fingerprint
                            : `${device.key_fingerprint.slice(0, 24)}…`}
                        </b>
                        <span className="block text-faint">
                          Ed25519 signed traffic
                        </span>
                      </div>
                      <div>
                        <span className="block text-[10px] uppercase text-faint">
                          Secure connection
                        </span>
                        <b>
                          {device.last_seen_at
                            ? new Date(device.last_seen_at).toLocaleString("en-US")
                            : "Waiting for activation"}
                        </b>
                        <span className="flex items-center gap-1 text-faint">
                          {isOnline ? (
                            <Wifi size={11} />
                          ) : (
                            <WifiOff size={11} />
                          )}
                          {device.connection_mode === "https_pull"
                            ? "Outbound HTTPS"
                            : "Legacy transport"}
                        </span>
                        <span className="mt-1 block text-[10px] text-faint">
                          ↓ {formatDeviceBytes(device.bytes_to_device || 0)} jobs · ↑{" "}
                          {formatDeviceBytes(device.bytes_from_device || 0)} results
                          {device.last_transfer_at
                            ? ` · ${new Date(device.last_transfer_at).toLocaleTimeString()}`
                            : ""}
                        </span>
                      </div>
                    </div>
                    <div className="mt-4 flex flex-wrap items-center gap-2 border-t pt-4">
                      {device.capabilities.map((capability) => (
                        <Badge
                          key={capability}
                          severity={
                            capability === "command.run" ? "restricted" : "info"
                          }
                        >
                          {capability}
                        </Badge>
                      ))}
                      <span className="ml-auto flex gap-2">
                        {device.status === "pending" ? (
                          <Button
                            onClick={() =>
                              void updateDevice(device.id, "active")
                            }
                          >
                            <ShieldCheck size={13} />
                            Verify and activate
                          </Button>
                        ) : device.status === "active" ? (
                          <Button
                            variant="outline"
                            onClick={() =>
                              void updateDevice(device.id, "suspended")
                            }
                          >
                            <ShieldOff size={13} />
                            Suspend
                          </Button>
                        ) : device.status === "suspended" ? (
                          <Button
                            variant="outline"
                            onClick={() =>
                              void updateDevice(device.id, "active")
                            }
                          >
                            Restore
                          </Button>
                        ) : null}
                        {device.status !== "revoked" && (
                          <Button
                            variant="danger"
                            onClick={() =>
                              void updateDevice(device.id, "revoked")
                            }
                          >
                            Revoke
                          </Button>
                        )}
                      </span>
                    </div>
                  </CardContent>
                </Card>
              );
            })
          )}
          <Card>
            <CardHeader>
              <CardTitle>Durable device jobs</CardTitle>
              <span className="text-[10px] text-faint">
                {jobs.length} recorded
              </span>
            </CardHeader>
            <div className="divide-y">
              {jobs.length === 0 ? (
                <p className="p-5 text-xs text-muted">
                  No device work has been submitted.
                </p>
              ) : (
                jobs.map((job) => (
                  <div key={job.id} className="p-4">
                    <div className="flex flex-wrap items-center gap-2">
                      <b className="font-mono text-xs">{job.ref}</b>
                      <Badge
                        severity={
                          job.status === "completed"
                            ? "safe"
                            : job.status === "failed"
                              ? "critical"
                              : job.status === "canceled"
                                ? "inactive"
                                : "info"
                        }
                      >
                        {job.status}
                      </Badge>
                      <span className="text-xs font-medium">{job.action}</span>
                      <span className="ml-auto text-[10px] text-faint">
                        {new Date(job.created_at).toLocaleString("en-US")}
                      </span>
                    </div>
                    <div className="mt-2 grid gap-2 text-[10px] text-muted md:grid-cols-[1fr_auto]">
                      <code className="overflow-hidden rounded bg-surface-2 p-2">
                        {JSON.stringify(job.output ?? job.input)}
                      </code>
                      {activeDeviceJob(job.status) &&
                        job.status !== "cancel_requested" && (
                          <Button
                            variant="outline"
                            onClick={() => void cancelDeviceJob(job.id)}
                          >
                            <StopCircle size={13} />
                            Cancel
                          </Button>
                        )}
                    </div>
                    {job.error && (
                      <p className="mt-2 text-xs text-bad">{job.error}</p>
                    )}
                    {job.receipt_id && (
                      <p className="mt-2 flex items-center gap-1 text-[10px] text-ok">
                        <KeyRound size={11} />
                        Verified receipt {job.receipt_id}
                      </p>
                    )}
                  </div>
                ))
              )}
            </div>
          </Card>
        </div>
        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>Dispatch work</CardTitle>
              <Cpu size={16} className="text-accent-text" />
            </CardHeader>
            <CardContent className="space-y-4">
              <label className="block text-[10px] font-semibold uppercase text-muted">
                Device
                <select
                  value={selected}
                  onChange={(event) => setDeviceID(event.target.value)}
                  className="mt-1 h-9 w-full rounded-md border bg-surface px-3 text-xs font-normal normal-case"
                >
                  {usableDevices.map((device) => (
                    <option key={device.id} value={device.id}>
                      {device.name} · {device.ref}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block text-[10px] font-semibold uppercase text-muted">
                Capability
                <select
                  value={action}
                  onChange={(event) =>
                    chooseAction(
                      event.target.value as BackendDeviceJob["action"],
                    )
                  }
                  className="mt-1 h-9 w-full rounded-md border bg-surface px-3 text-xs font-normal normal-case"
                >
                  {deviceActions.map((value) => (
                    <option key={value}>{value}</option>
                  ))}
                </select>
              </label>
              <label className="block text-[10px] font-semibold uppercase text-muted">
                Action input
                <textarea
                  value={input}
                  onChange={(event) => setInput(event.target.value)}
                  rows={8}
                  spellCheck={false}
                  className="mt-1 w-full rounded-md border bg-canvas p-3 font-mono text-[11px] font-normal normal-case text-ink outline-none focus:border-accent"
                />
              </label>
              <Button
                className="w-full"
                disabled={!selected || busy}
                onClick={() => void submit()}
              >
                <Play size={13} />
                {busy
                  ? "Submitting…"
                  : action === "command.run"
                    ? "Request command approval"
                    : "Dispatch asynchronous job"}
              </Button>
              {message && (
                <p className="rounded border bg-surface-2 p-3 text-xs text-ink-2">
                  {message}
                </p>
              )}
              <p className="text-[10px] leading-4 text-faint">
                The backend verifies that the selected device possesses the
                requested capability. Every <code>command.run</code> request is
                stored as an immutable proposal and cannot become a job until an
                authenticated user approves that exact payload. The device also
                enforces its local executable allowlist.
              </p>
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <div>
                <CardTitle id="provision" className="scroll-mt-24">Provision a computer</CardTitle>
                <p className="mt-1 text-[10px] text-muted">
                  Install a resident agent with a signed outbound connection.
                </p>
              </div>
              <Plus size={16} className="text-accent-text" />
            </CardHeader>
            <CardContent>
              <form onSubmit={provisionDevice} className="space-y-3">
                <fieldset>
                  <legend className="mb-1 text-[10px] font-semibold uppercase text-muted">
                    Target operating system
                  </legend>
                  <div className="grid grid-cols-2 gap-2">
                    {(
                      [
                        { id: "unix", label: "macOS / Linux" },
                        { id: "windows", label: "Windows" },
                      ] as const
                    ).map((platform) => (
                      <button
                        key={platform.id}
                        type="button"
                        onClick={() => changeInstallerPlatform(platform.id)}
                        className={`rounded-md border px-3 py-2 text-xs font-semibold ${installerPlatform === platform.id ? "border-accent bg-accent-soft text-accent-text" : "bg-surface text-ink-2"}`}
                      >
                        {platform.label}
                      </button>
                    ))}
                  </div>
                </fieldset>
                <input
                  required
                  maxLength={128}
                  placeholder="Computer name"
                  value={provision.name}
                  onChange={(event) =>
                    setProvision({ ...provision, name: event.target.value })
                  }
                  className="h-9 w-full rounded-md border px-3 text-xs"
                />
                <label className="block text-[10px] font-semibold uppercase text-muted">
                  Workspace
                  <input
                    required
                    value={provision.workspace}
                    onChange={(event) =>
                      setProvision({
                        ...provision,
                        workspace: event.target.value,
                      })
                    }
                    className="mt-1 h-9 w-full rounded-md border px-3 text-xs font-normal normal-case"
                  />
                </label>
                <div className="flex flex-wrap gap-2">
                  {["system.info", "workspace.list", "workspace.read"].map(
                    (capability) => (
                      <label
                        key={capability}
                        className="flex items-center gap-1.5 rounded border px-2 py-1.5 text-[10px]"
                      >
                        <input
                          type="checkbox"
                          checked={provision.capabilities.includes(capability)}
                          onChange={() => toggleCapability(capability)}
                        />
                        {capability}
                      </label>
                    ),
                  )}
                </div>
                <div className="rounded-md border border-accent-line bg-accent-soft p-3 text-[10px] leading-4 text-info">
                  {installerPlatform === "windows" ? (
                    <>
                      <b>Windows ready:</b> downloads a PowerShell bootstrapper,
                      requests Administrator approval, detects AMD64 or ARM64,
                      protects the key with DPAPI, and registers the auto-start{" "}
                      <code>JARVISDevice</code> service.
                    </>
                  ) : (
                    <>
                      <b>macOS / Linux ready:</b> detects the architecture and
                      registers a persistent <code>launchd</code> or{" "}
                      <code>systemd</code> user service.
                    </>
                  )}
                </div>
                <details className="rounded-md border bg-surface-2 p-3">
                  <summary className="cursor-pointer text-[10px] font-semibold uppercase text-muted">
                    Advanced connection settings
                  </summary>
                  <div className="mt-3">
                    <label className="block text-[10px] font-semibold uppercase text-muted">
                      Public Rori URL
                      <input
                        required
                        type="url"
                        value={provision.server_url}
                        onChange={(event) =>
                          setProvision({
                            ...provision,
                            server_url: event.target.value,
                          })
                        }
                        className="mt-1 h-9 w-full rounded-md border bg-surface px-3 text-xs font-normal normal-case"
                      />
                    </label>
                    <p className="mt-2 text-[10px] leading-4 text-faint">
                      The agent connects outbound to this HTTPS origin. It does
                      not open a port or connect directly to the database or
                      Temporal.
                    </p>
                  </div>
                </details>
                <Button
                  type="submit"
                  className="w-full"
                  disabled={provisioning || provision.capabilities.length === 0}
                >
                  <Download size={13} />
                  {provisioning ? "Provisioning…" : "Create and download agent"}
                </Button>
                {provisionError && (
                  <p className="rounded border border-bad-line bg-bad-soft p-2 text-[10px] text-bad">
                    {provisionError}
                  </p>
                )}
                <details className="rounded-md border border-line bg-surface-2 p-3 text-xs leading-5 text-ink-2">
                  <summary className="cursor-pointer font-semibold text-ink">
                    This installer grants read access only. Allow commands…
                  </summary>
                  <p className="mt-2">
                    It grants only the read capabilities above. To let agents
                    propose commands on a computer, enroll it there from a
                    terminal with an administrator token and name every
                    executable you allow:
                  </p>
                  <pre className="mt-2 overflow-x-auto rounded-md border border-line bg-canvas p-3 font-mono text-[11px] leading-4 text-ink">
                    <code>{commandEnrollment}</code>
                  </pre>
                  <p className="mt-2">
                    Each command still waits for approval of its exact
                    arguments. An approved command has all the rights of the
                    agent&apos;s account.{" "}
                    <Link
                      href="/docs/computer-agents#commandrun"
                      className="font-semibold text-accent-text hover:underline"
                    >
                      Read this before you allow commands
                    </Link>
                  </p>
                </details>
                <p className="text-[10px] leading-4 text-faint">
                  Run the downloaded file on the selected computer. On Windows,
                  run{" "}
                  <code>
                    powershell.exe -NoProfile -ExecutionPolicy Bypass -File
                    .\jarvis-connect-ENR-….ps1
                  </code>
                  ; the script requests elevation only to install the service.
                  The agent reconnects after restart and appears here for
                  identity verification.
                </p>
              </form>
              {enrollments.length > 0 && (
                <div className="mt-4 space-y-2 border-t pt-4">
                  {enrollments.slice(0, 5).map((item) => (
                    <div
                      key={item.id}
                      className="flex items-center gap-2 rounded border p-2 text-[10px]"
                    >
                      <b>{item.ref}</b>
                      <span className="min-w-0 flex-1 truncate">
                        {item.name}
                      </span>
                      <Badge
                        severity={
                          item.status === "consumed"
                            ? "safe"
                            : !deviceEnrollmentExpired(item, referenceTime) &&
                                item.status === "pending"
                              ? "warning"
                              : "inactive"
                        }
                      >
                        {deviceEnrollmentExpired(item, referenceTime)
                          ? "expired"
                          : item.status}
                      </Badge>
                      {item.code && (
                        <button
                          title="Download agent again"
                          onClick={() => downloadInstaller(item)}
                        >
                          <Download size={13} />
                        </button>
                      )}
                      {item.status === "pending" && (
                        <button
                          title="Revoke enrollment"
                          onClick={() => void revokeEnrollment(item.id)}
                        >
                          <StopCircle size={13} />
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </>
  );
}
