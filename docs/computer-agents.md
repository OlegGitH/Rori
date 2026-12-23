# Computer agents

A computer agent lets Rori read files or run approved commands on one of your
computers. The program is `rori-device`. It connects **outward** over HTTPS, so the
computer opens no port. It never receives database, Temporal, provider or user
credentials.

## Supported platforms

| Platform | Architectures | Runs as | Administrator needed |
| --- | --- | --- | --- |
| macOS | Apple Silicon, Intel | Per-user LaunchAgent | No |
| Linux | AMD64, ARM64 | Per-user systemd service | Only to keep it running after logout |
| Windows 10/11, Server | AMD64, ARM64 | Windows Service as `LocalService` | Yes, to install |

The binaries are not code-signed or notarized. macOS and Windows may warn you.

## Connect a computer

1. In the console, open **Agents → Computers → Provision a computer**.
2. Enter a name, a workspace directory and the capabilities you want to grant.
3. Under **Advanced connection settings**, use a Rori URL the computer can reach.
   For another machine this must be HTTPS; see [remote access](operator-guide.md#remote-access).
4. Download the installer and run it on the computer within 15 minutes. It works
   once.

   ```sh
   # macOS and Linux
   chmod 700 ~/Downloads/jarvis-connect-ENR-001.sh
   ~/Downloads/jarvis-connect-ENR-001.sh
   ```

   ```powershell
   # Windows; approve the administrator prompt
   powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\jarvis-connect-ENR-001.ps1
   ```

5. Compare the fingerprint printed by the installer with the full one in the
   console. If they match, choose **Verify and activate**.
6. Send a `system.info` job to test the connection.

The computer creates its own Ed25519 key. The private key never leaves it.

## Capabilities

| Capability | What it allows | Approval |
| --- | --- | --- |
| `system.info` | Hostname, operating system, architecture, CPU count | No |
| `workspace.list` | List files in the workspace | No |
| `workspace.read` | Read files in the workspace, up to 1 MiB each | No |
| `command.run` | Start an allowed executable | Always |

File reads cannot leave the workspace, also not through symbolic links. They refuse
`.git`, `.ssh`, `.aws`, `.gnupg`, `.paro`, `.env` files, SSH private keys, `*.pem`
and `*.key`. This is a list of known names, not a secret scanner: **do not point the
workspace at a directory with other secrets.** What an agent reads is sent to your
model provider.

## command.run

Three things must agree before a command runs:

1. the computer has the `command.run` capability;
2. a person approved the exact arguments, directory and timeout;
3. the computer's own allowlist contains the executable.

The console installer cannot grant this capability. Enroll from the command line
with an administrator token:

```sh
make build
export RORI_API_TOKEN=...
bin/rori-device enroll \
  -server https://rori.example.com \
  -workspace "$HOME/Projects/my-project" \
  -capabilities system.info,workspace.list,workspace.read,command.run \
  -allow-command git,go
unset RORI_API_TOKEN
bin/rori-device run
```

A computer enrolled this way is active at once. `run` stays in the foreground. To
keep it running, start it from your own service manager.

### Allowlist

The list is `allowed_commands` in the device configuration on that computer. The
server cannot change it. An entry is one of:

- a **bare name**, such as `git`. The agent finds it through its trusted `PATH`;
- an **exact absolute path**, such as `/usr/local/bin/deploy-check`. A request may
  use the path or its file name, and both mean that file only.

Relative paths and executables inside the workspace are refused, because a job could
replace them. A program that only has the same file name as an allowed one is refused
too. Restart the agent after you change the list.

### Execution

- There is no shell, so pipes, redirects and `&&` have no effect.
- The process gets only `HOME`, `LANG`, `LC_ALL`, `PATH`, `TMPDIR` and `USER`.
- Output is cut at 1 MiB for each of stdout and stderr.
- The timeout is 300 seconds by default and at most 3600. When it expires, the
  whole process group is killed. A program that starts its own session, for example
  with `setsid`, can outlive it.

### What approval does not do

An approved command runs with all the rights of the agent's account. The workspace
sets its starting directory, but does not confine it. Allowing `sh`, `python`,
`make`, `npm` or `go` means that whoever controls the arguments or the workspace
files can run anything. Use a dedicated account, container or virtual machine, and
keep the list short.

## Offline computers

Work waits while a computer is offline and starts when it reconnects. A finished
result is saved on the computer first, so a lost connection does not lose it: the
agent sends the same receipt again before it takes new work. The console calls a
computer online if it was heard from in the last 90 seconds.

## Files and logs

The names keep the project's former name so that existing installations upgrade in
place.

| | macOS and Linux | Windows |
| --- | --- | --- |
| Program | `~/.local/bin/jarvis-device` | `%ProgramFiles%\JARVIS\jarvis-device.exe` |
| Identity | `~/.jarvis/device.json`, mode `0600` | `%ProgramData%\JARVIS\device.json`, key protected with DPAPI |
| Service | `com.paro.jarvis-device` (macOS), `jarvis-device.service` (Linux) | `JARVISDevice` |

```sh
# macOS
launchctl print "gui/$(id -u)/com.paro.jarvis-device"
tail -f ~/.local/state/jarvis/device.log

# Linux
systemctl --user status jarvis-device.service
journalctl --user -u jarvis-device.service -f
sudo loginctl enable-linger "$USER"     # keep it running after logout
```

```powershell
Get-Service JARVISDevice
Get-Content "$env:ProgramData\JARVIS\logs\device.log" -Wait
```

On macOS, avoid a workspace inside Desktop, Documents or Downloads, because the
system restricts access to them.

## Suspend, revoke and remove

**Suspend** blocks new work and can be undone. **Revoke** is permanent: enroll the
computer again if you need it. Revoke first, then remove the local files.

```sh
# macOS
launchctl bootout "gui/$(id -u)/com.paro.jarvis-device"
rm ~/Library/LaunchAgents/com.paro.jarvis-device.plist

# Linux
systemctl --user disable --now jarvis-device.service
rm ~/.config/systemd/user/jarvis-device.service && systemctl --user daemon-reload

# both
rm ~/.local/bin/jarvis-device ~/.jarvis/device.json
```

```powershell
# Windows, elevated
Stop-Service JARVISDevice -ErrorAction SilentlyContinue
sc.exe delete JARVISDevice
Remove-Item -Recurse -Force "$env:ProgramFiles\JARVIS"
Remove-Item -Recurse -Force "$env:ProgramData\JARVIS"
```
