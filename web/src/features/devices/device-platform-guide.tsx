import { BookOpen } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

const platforms = [
  { name: "macOS", summary: <><span>Apple Silicon and Intel. Installs a per-user </span><code>launchd</code><span> agent without sudo.</span></>, extra: <><b>Extra for public release:</b> Apple Developer Program, Developer ID signing, hardened runtime, and notarization.</> },
  { name: "Linux", summary: <><span>AMD64 and ARM64. Installs a </span><code>systemd --user</code><span> service without sudo.</span></>, extra: <><b>Extra for unattended hosts:</b> enable user lingering. Signed DEB/RPM repositories are recommended for public release.</> },
  { name: "Windows", summary: <>Windows 10/11 and Server on AMD64 or ARM64. Installs an auto-start service under the restricted LocalService account.</>, extra: <><b>Required:</b> Administrator approval during installation. The device key is machine-protected with DPAPI.</> },
];

export function DevicePlatformGuide() {
  return <Card className="mb-4"><CardHeader><div><CardTitle>Platform setup and registration</CardTitle><p className="mt-1 text-[10px] text-muted">Rori identity enrollment is automatic. Publisher signing is needed only when distributing agents beyond controlled machines.</p></div><BookOpen size={16} className="text-accent-text" /></CardHeader><CardContent>
    <div className="grid gap-3 lg:grid-cols-3">{platforms.map((platform) => <div key={platform.name} className="rounded-md border border-ok-line bg-ok-soft p-3"><div className="flex items-center justify-between"><b className="text-xs">{platform.name}</b><Badge severity="safe">Supported</Badge></div><p className="mt-2 text-[10px] leading-4 text-ink-2">{platform.summary}</p><p className="mt-2 text-[10px] leading-4 text-muted">{platform.extra}</p></div>)}</div>
    <details className="mt-3 rounded-md border bg-surface-2 p-3"><summary className="cursor-pointer text-[10px] font-semibold uppercase text-ink-2">What “registration” means</summary><div className="mt-2 space-y-2 text-[10px] leading-4 text-muted"><p><b>Every platform:</b> the one-time installer registers the computer identity with Rori, then you verify its fingerprint.</p><p><b>Private use:</b> no publisher account is required on controlled machines. Windows asks for Administrator approval to register its service.</p><p><b>Public distribution:</b> use Apple Developer ID and notarization on macOS, signed packages and repositories on Linux, and trusted Authenticode signing on Windows.</p></div></details>
  </CardContent></Card>;
}
