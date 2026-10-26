import { ConsoleShell } from "@/components/shell/console-shell";
import { ControlPlaneProvider } from "@/hooks/use-control-plane";
export default function ConsoleLayout({ children }: { children: React.ReactNode }) { return <ControlPlaneProvider><ConsoleShell>{children}</ConsoleShell></ControlPlaneProvider>; }
