import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    id: "/mobile", name: "Rori Mission Control", short_name: "Rori",
    description: "Manage projects, tasks, approvals and computers with your Rori account.",
    start_url: "/mobile", scope: "/", display: "standalone", lang: "en",
    background_color: "#111612", theme_color: "#111612",
    icons: [
      { src: "/icons/jarvis-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
      { src: "/icons/jarvis-512.png", sizes: "512x512", type: "image/png", purpose: "any" },
      { src: "/icons/jarvis-maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
    shortcuts: [
      { name: "Projects", url: "/mobile/projects" },
      { name: "Work board", url: "/mobile/work" },
      { name: "Approvals", url: "/mobile/approvals" },
    ],
  };
}
