import { describe, it, expect } from "vitest";
import { shoppingItemSubstituteSchema } from "../shopping.schema";

describe("shoppingItemSubstituteSchema", () => {
  it("rejects whitespace-only name", () => {
    const r = shoppingItemSubstituteSchema.safeParse({ name: "   " });
    expect(r.success).toBe(false);
    if (!r.success) expect(r.error.issues[0]!.message).toBe("Name is required");
  });

  it("accepts 255 characters", () => {
    expect(shoppingItemSubstituteSchema.safeParse({ name: "a".repeat(255) }).success).toBe(true);
  });

  it("rejects 256 characters", () => {
    const r = shoppingItemSubstituteSchema.safeParse({ name: "a".repeat(256) });
    expect(r.success).toBe(false);
    if (!r.success) expect(r.error.issues[0]!.message).toBe("Name must be 255 characters or fewer");
  });

  it("trims the name", () => {
    const r = shoppingItemSubstituteSchema.safeParse({ name: "  shallots " });
    expect(r.success && r.data.name).toBe("shallots");
  });
});
