import type { DeviceEnrollment } from "@/types/auth";

export type DeviceInstallerPlatform = "unix" | "windows";
export type DeviceInstaller = {
  content: string;
  fileName: string;
  mediaType: string;
};

const enrollmentPayload = (enrollment: DeviceEnrollment) => {
  const document = JSON.stringify({
    enrollment_id: enrollment.id,
    code: enrollment.code,
    name: enrollment.name,
    server_url: enrollment.server_url,
    workspace: enrollment.workspace,
    capabilities: enrollment.capabilities,
    expires_at: enrollment.expires_at,
  });
  const bytes = new TextEncoder().encode(document);
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
};

const shellQuote = (value: string) => `'${value.replaceAll("'", `'\\''`)}'`;
const powershellQuote = (value: string) => `'${value.replaceAll("'", "''")}'`;

export function createDeviceInstaller(
  enrollment: DeviceEnrollment,
  platform: DeviceInstallerPlatform,
): DeviceInstaller {
  if (!enrollment.code)
    throw new Error(
      "The one-time installer is unavailable. Revoke this enrollment and create a new one.",
    );
  const encoded = enrollmentPayload(enrollment);
  if (platform === "windows") {
    return {
      fileName: `jarvis-connect-${enrollment.ref}.ps1`,
      mediaType: "text/plain",
      content: `$ErrorActionPreference = 'Stop'
$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  $escapedScriptPath = $PSCommandPath.Replace('"', '\"')
  Start-Process powershell.exe -Verb RunAs -Wait -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File \`"$escapedScriptPath\`""
  exit $LASTEXITCODE
}
$api = ${powershellQuote(enrollment.server_url)}
$enrollment = ${powershellQuote(enrollment.id)}
$code = ${powershellQuote(enrollment.code)}
$architecture = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
switch ($architecture.ToUpperInvariant()) {
  'AMD64' { $arch = 'amd64' }
  'ARM64' { $arch = 'arm64' }
  default { throw "Unsupported Windows architecture: $architecture" }
}
$temporary = Join-Path ([IO.Path]::GetTempPath()) ('jarvis-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $temporary | Out-Null
try {
  $binary = Join-Path $temporary 'jarvis-device.exe'
  $document = Join-Path $temporary 'enrollment.json'
  $headers = @{ 'X-Jarvis-Enrollment' = $enrollment; 'X-Jarvis-Enrollment-Code' = $code }
  Invoke-WebRequest -UseBasicParsing -Headers $headers -Uri "$api/v1/device/binaries/windows/$arch" -OutFile $binary
  [IO.File]::WriteAllBytes($document, [Convert]::FromBase64String(${powershellQuote(encoded)}))
  & $binary install -enrollment $document
  if ($LASTEXITCODE -ne 0) { throw "Rori installer exited with code $LASTEXITCODE" }
  Write-Host 'Rori Computer Agent installed. Verify and activate its fingerprint in Mission Control.' -ForegroundColor Green
} finally {
  Remove-Item -Recurse -Force $temporary -ErrorAction SilentlyContinue
}
`,
    };
  }
  return {
    fileName: `jarvis-connect-${enrollment.ref}.sh`,
    mediaType: "application/x-sh",
    content: `#!/bin/sh
set -eu
api=${shellQuote(enrollment.server_url)}
enrollment=${shellQuote(enrollment.id)}
code=${shellQuote(enrollment.code)}
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) platform=darwin/arm64 ;;
  Darwin-x86_64) platform=darwin/amd64 ;;
  Linux-aarch64|Linux-arm64) platform=linux/arm64 ;;
  Linux-x86_64) platform=linux/amd64 ;;
  *) echo "Unsupported platform: $(uname -s) $(uname -m)" >&2; exit 1 ;;
esac
temporary="$(mktemp -d)"
trap 'rm -rf "$temporary"' EXIT INT TERM
curl --fail --silent --show-error --location \
  -H "X-Jarvis-Enrollment: $enrollment" \
  -H "X-Jarvis-Enrollment-Code: $code" \
  "$api/v1/device/binaries/$platform" -o "$temporary/jarvis-device"
chmod 700 "$temporary/jarvis-device"
if base64 --help 2>&1 | grep -q -- '--decode'; then
  printf %s ${shellQuote(encoded)} | base64 --decode > "$temporary/enrollment.json"
else
  printf %s ${shellQuote(encoded)} | base64 -D > "$temporary/enrollment.json"
fi
"$temporary/jarvis-device" install -enrollment "$temporary/enrollment.json"
`,
  };
}
