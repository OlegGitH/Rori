export function researchSearchStatus(value: unknown): "configured" | "not_connected" | "unknown" {
  if (!value || typeof value !== "object" || !("tools" in value) || !Array.isArray(value.tools)) return "unknown";
  return value.tools.some((tool) => tool && tool.name === "perplexity.web_search" && !["disabled", "deny"].includes(tool.mode) && Array.isArray(tool.granted_to) && tool.granted_to.includes("research")) ? "configured" : "not_connected";
}
