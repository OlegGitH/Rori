import type { Metadata } from "next";
import "@fontsource-variable/ibm-plex-sans/wght.css";
import "./globals.css";
export const metadata: Metadata = { title: "IncomeManager · Build your next income stream", description: "Compare income opportunities, test assumptions and coordinate implementation through Rori." };
export default function Layout({children}:{children:React.ReactNode}) { return <html lang="en" data-scroll-behavior="smooth"><body suppressHydrationWarning>{children}</body></html>; }
