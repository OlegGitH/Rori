import type {Metadata} from "next";
import "@fontsource-variable/ibm-plex-sans/wght.css";
import "@fontsource/ibm-plex-mono/400.css";
import "./globals.css";
export const metadata:Metadata={title:"Citizen Scientist Lab",description:"A personal research operating system for autonomous system correctness, reproducible experiments and independent computational science."};
export default function Layout({children}:{children:React.ReactNode}){return <html lang="en" data-scroll-behavior="smooth"><body suppressHydrationWarning>{children}</body></html>;}
