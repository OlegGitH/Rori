import { expect, it } from "vitest";
import { sameOrigin } from "../src/lib/origin";
it("accepts browser authority even if Next constructs an internal localhost URL", () => {
  expect(sameOrigin(new Request("http://localhost:3400/api/login", { headers: { Host: "127.0.0.1:3400", Origin: "http://127.0.0.1:3400" } }))).toBe(true);
});
it.each(["https://evil.example", "null", "https://user:pass@127.0.0.1:3400", "http://127.0.0.1:3400/untrusted"])('rejects invalid origin %s', (origin) => {
  expect(sameOrigin(new Request("http://localhost:3400/api/ideas", { headers: { Host: "127.0.0.1:3400", Origin: origin } }))).toBe(false);
});
it("rejects a missing browser origin", () => expect(sameOrigin(new Request("http://localhost:3400/api/ideas"))).toBe(false));
