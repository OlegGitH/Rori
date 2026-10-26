import { expect, it } from "vitest";
import { researchSearchStatus } from "../src/lib/capabilities";
it("does not infer live research from a registered but ungranted tool", () => {
  expect(researchSearchStatus({ tools: [{ name: "perplexity.web_search", mode: "auto", granted_to: [] }] })).toBe("not_connected");
  expect(researchSearchStatus({ tools: [{ name: "perplexity.web_search", mode: "deny", granted_to: ["research"] }] })).toBe("not_connected");
  expect(researchSearchStatus({ tools: [{ name: "perplexity.web_search", mode: "auto", granted_to: ["research"] }] })).toBe("configured");
});
it("does not break the saved board when capability metadata is unavailable", () => { expect(researchSearchStatus(null)).toBe("unknown"); expect(researchSearchStatus({ tools: "invalid" })).toBe("unknown"); });
