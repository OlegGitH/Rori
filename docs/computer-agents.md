# Computer Agent Platform Guide

This guide separates two kinds of registration:

1. **Rori identity registration** gives one computer an Ed25519 identity and a
   bounded capability set. The downloaded installer performs this through a
   single-use enrollment code on every supported operating system.
2. **Operating-system publisher registration** helps the operating system trust
   software distributed to other people. It is unnecessary for private local
   development, but signed releases are expected for public or enterprise-wide
   distribution.

All computer agents connect outbound to the Rori HTTPS origin. They require no
inbound firewall rule and receive no PostgreSQL, Temporal, or model-provider
credentials.

## Support matrix

| Platform | Current state | Architectures | Background service | Administrator required |
|---|---|---|---|---|
| macOS | Supported | Apple Silicon, Intel | Per-user `launchd` LaunchAgent | No |
| Linux | Supported | ARM64, AMD64 | Per-user `systemd` service | No; lingering may require an administrator |
| Windows | Supported (PowerShell bootstrapper) | ARM64, AMD64 | Auto-start Windows Service through SCM | Yes for service installation |

## Common provisioning sequence

1. Open **Control → Computer Agents** from the computer that will run Rori.
2. Enter the target computer name, workspace, and capability grants.
3. Use a public Rori HTTPS URL reachable by the target computer.
4. Create and download the connection installer.
5. Run it on the target before the 15-minute enrollment expires.
6. Compare the fingerprint printed by the installer with the full fingerprint
   shown in Rori.
7. Select **Verify and activate**.
8. Dispatch `system.info` and confirm that the heartbeat, transfer time, byte
   counters, and signed receipt appear in Rori.

## Command approval

Read-only device actions become durable jobs immediately after capability
validation. `command.run` follows an additional authority boundary:

1. Rori stores the exact device, argument array, working directory, timeout,
   and associations as an immutable proposal.
2. PostgreSQL records the proposal hash and `approval.requested` event in one
   transaction. The device receives no job at this point.
3. An authenticated admin or operator approves or denies the request in
   **Governance → Approvals**.
4. Approval creates the device job from the saved proposal in the same
   transaction as the approval decision. Denial creates no job.
5. The computer agent performs its own executable allowlist check before
   starting the process without a shell.

The enforced policy identifier is `POL-DEVICE-COMMAND-01`. The repository
rejects direct `command.run` job creation, which keeps the boundary effective
for HTTP handlers and future internal callers.

## macOS

### Local requirements

- Apple Silicon (`arm64`) or Intel (`x86_64`).
- `curl`, `base64`, and `launchctl`, which are included with macOS.
- A logged-in graphical user session when installing the per-user LaunchAgent.
- Access from the selected workspace to the Rori HTTPS URL.

The installer writes:

| Purpose | Location |
|---|---|
| Executable | `~/.local/bin/jarvis-device` |
| Private identity | `~/.jarvis/device.json` with mode `0600` |
| LaunchAgent | `~/Library/LaunchAgents/com.paro.jarvis-device.plist` |
| Logs | `~/.local/state/jarvis/device.log` and `device-error.log` |

The LaunchAgent starts at login, restarts after failure, and reconnects after
sleep or network changes. Diagnose it with:

```sh
launchctl print "gui/$(id -u)/com.paro.jarvis-device"
tail -f ~/.local/state/jarvis/device.log
tail -f ~/.local/state/jarvis/device-error.log
```

macOS privacy controls may restrict Desktop, Documents, Downloads, removable
volumes, or other protected locations. Prefer a dedicated workspace such as
`~/Projects` and grant additional privacy access only when the agent needs it.

### Apple registration and public distribution

No Apple registration is needed to build and run the agent privately on your
own Mac. Before distributing it broadly, enroll in the Apple Developer Program,
sign the command-line executable with a **Developer ID Application** certificate,
enable the hardened runtime, submit it to Apple's notary service, and distribute
the notarized artifact. A `.pkg` installer additionally uses a **Developer ID
Installer** certificate. See Apple's [Developer ID guide](https://developer.apple.com/developer-id/)
and [notarization requirements](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution).

## Linux

### Local requirements

- AMD64 or ARM64 Linux with `curl`, `base64`, and a user instance of `systemd`.
- Access from the selected workspace to the Rori HTTPS URL.

The installer writes:

| Purpose | Location |
|---|---|
| Executable | `~/.local/bin/jarvis-device` |
| Private identity | `~/.jarvis/device.json` with mode `0600` |
| User service | `~/.config/systemd/user/jarvis-device.service` |
| Logs | systemd journal |

Diagnose it with:

```sh
systemctl --user status jarvis-device.service
journalctl --user -u jarvis-device.service -f
```

A user service normally follows the user's login session. On an unattended
Linux computer, an administrator can keep that user's service manager running
after logout:

```sh
sudo loginctl enable-linger "$USER"
```

The systemd documentation explains that
[`enable-linger`](https://www.freedesktop.org/software/systemd/man/latest/loginctl.html)
starts the user manager at boot and retains it after logout.

### Linux registration and public distribution

Linux has no universal publisher registration. Private installation needs no
vendor account. For broad distribution, publish signed `.deb` and `.rpm`
packages, sign repository metadata, document supported distributions, and run
the agent through a dedicated unprivileged account where practical.

## Windows

### Local requirements and installation

- Windows 10/11 or Windows Server on AMD64 or ARM64.
- Windows PowerShell 5.1 or newer.
- Administrator approval to copy the executable into Program Files and create
  the Windows Service.
- Outbound HTTPS access to the public Rori URL.

Select **Windows** before creating the connection. Mission Control downloads a
one-time `.ps1` bootstrapper instead of the Unix shell script. Start it from
PowerShell and approve the UAC prompt:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\jarvis-connect-ENR-001.ps1
```

The bootstrapper:

1. detects AMD64 or ARM64;
2. downloads the matching native binary using the single-use enrollment grant;
3. creates an Ed25519 device identity;
4. protects the private key with machine-scoped Windows DPAPI;
5. restricts the configuration and binary with Windows ACLs;
6. registers `JARVISDevice` as an automatic Windows Service;
7. runs the service as the built-in, low-privilege `LocalService` identity; and
8. configures bounded restart-on-failure recovery.

The installer writes:

| Purpose | Location |
|---|---|
| Executable | `%ProgramFiles%\JARVIS\jarvis-device.exe` |
| Private identity | `%ProgramData%\JARVIS\device.json` (DPAPI-protected key and restricted ACL) |
| Default workspace | `%ProgramData%\JARVIS\workspace` |
| Service | `JARVISDevice` |
| JSONL log | `%ProgramData%\JARVIS\logs\device.log` |

Inspect it from an elevated PowerShell window:

```powershell
Get-Service JARVISDevice
Get-Content "$env:ProgramData\JARVIS\logs\device.log" -Wait
sc.exe qc JARVISDevice
```

The service does not open an inbound port and does not receive database,
Temporal, provider, or user credentials. It authenticates outbound requests with
the enrolled Ed25519 key. The selected workspace ACL controls the files the
`LocalService` account can access. Network shares that require the interactive
user's identity are unavailable by default.

The PowerShell bootstrapper is suitable for controlled private machines. A
signed MSI/MSIX with managed upgrade, rollback, and repair remains the expected
enterprise distribution package. Validate proxy policy, Windows Defender,
SmartScreen, and application-control policy before a fleet rollout. Microsoft
documents the [Service Control Manager](https://learn.microsoft.com/en-us/windows/win32/services/about-services)
and [service user accounts](https://learn.microsoft.com/en-us/windows/win32/services/service-user-accounts).

### Microsoft registration and code signing

Private development can use an unsigned build on a controlled machine, though
Windows security controls may warn or block it. For distribution, sign every
executable and installer with a trusted RSA code-signing identity. Current
options include Microsoft Store signing for MSIX or Azure Artifact Signing / a
trusted CA for direct distribution. Microsoft describes the choices in its
[Windows code-signing guide](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options).

## Removal and revocation

Revoke the computer in Rori first so its key can no longer authenticate.
Then remove its local service and files.

macOS:

```sh
launchctl bootout "gui/$(id -u)/com.paro.jarvis-device"
rm ~/Library/LaunchAgents/com.paro.jarvis-device.plist
rm ~/.local/bin/jarvis-device
rm ~/.jarvis/device.json
```

Linux:

```sh
systemctl --user disable --now jarvis-device.service
rm ~/.config/systemd/user/jarvis-device.service
systemctl --user daemon-reload
rm ~/.local/bin/jarvis-device
rm ~/.jarvis/device.json
```

Windows (elevated PowerShell):

```powershell
Stop-Service JARVISDevice -ErrorAction SilentlyContinue
sc.exe delete JARVISDevice
Remove-Item -Recurse -Force "$env:ProgramFiles\JARVIS"
Remove-Item -Recurse -Force "$env:ProgramData\JARVIS"
```

Revocation is permanent. Provision a new identity if the computer is connected
again.
