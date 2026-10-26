import type { Metadata } from "next";
import "./globals.css";
export const metadata: Metadata = { title: "Investment Idea Lab", description: "A private research workspace for investment patterns, logic and evidence." };
export default function Layout({ children }: { children: React.ReactNode }) {
  // Browser extensions such as Grammarly add body attributes before hydration.
  // Suppression applies only to this element; child mismatches remain visible.
  return <html lang="en" data-scroll-behavior="smooth"><body suppressHydrationWarning>{children}</body></html>;
}
