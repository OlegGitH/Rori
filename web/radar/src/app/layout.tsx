import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "World Future Radar", template: "%s · World Future Radar" },
  description: "Evidence-linked world developments, forecasts, confidence changes, and weekly intelligence reports.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="en" suppressHydrationWarning><body suppressHydrationWarning>{children}</body></html>;
}
