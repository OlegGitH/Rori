import { expect, it } from "vitest";
import { boundedText } from "../src/lib/body";
it("measures UTF-8 bytes and rejects oversized bodies", async () => {
  await expect(boundedText(new Request("http://localhost", { method: "POST", body: "ąąą" }), 5)).rejects.toThrow(RangeError);
  await expect(boundedText(new Request("http://localhost", { method: "POST", body: "ąąą" }), 6)).resolves.toBe("ąąą");
});
it("accepts an absent body", async () => { await expect(boundedText(new Request("http://localhost"), 5)).resolves.toBe(""); });
