import type {Metadata} from "next";
import "@fontsource-variable/ibm-plex-sans/wght.css";
import "./globals.css";
export const metadata:Metadata={title:"Mobile App Studio · Ideas to useful apps",description:"A private mobile app portfolio with Rori-managed assessment, implementation and release gates."};
export default function Layout({children}:{children:React.ReactNode}){return <html lang="en"><body suppressHydrationWarning>{children}</body></html>;}
