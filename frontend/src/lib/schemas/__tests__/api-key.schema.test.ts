import { describe, it, expect } from "vitest";
import { createApiKeyDefaults, createApiKeySchema } from "../api-key.schema";
import { buildSetupCommand } from "@/types/models/api-key";

const valid = createApiKeyDefaults("hh-1");

describe("createApiKeySchema", () => {
  it("defaults to the given household, read-only and 90 days", () => {
    expect(valid).toEqual({ name: "", householdId: "hh-1", accessLevel: "read", expiresInDays: 90 });
  });

  it("trims the name", () => {
    expect(createApiKeySchema.parse({ ...valid, name: "  Laptop  " }).name).toBe("Laptop");
  });

  it("requires a name of 1 to 100 characters", () => {
    expect(createApiKeySchema.safeParse({ ...valid, name: "   " }).success).toBe(false);
    expect(createApiKeySchema.safeParse({ ...valid, name: "a".repeat(100) }).success).toBe(true);
    expect(createApiKeySchema.safeParse({ ...valid, name: "a".repeat(101) }).success).toBe(false);
  });

  it("requires a household", () => {
    expect(createApiKeySchema.safeParse({ ...valid, name: "x", householdId: "" }).success).toBe(false);
  });

  it("accepts only the offered expiries", () => {
    for (const expiresInDays of [30, 90, 365, null]) {
      expect(createApiKeySchema.safeParse({ ...valid, name: "x", expiresInDays }).success).toBe(true);
    }
    expect(createApiKeySchema.safeParse({ ...valid, name: "x", expiresInDays: 7 }).success).toBe(false);
  });
});

describe("buildSetupCommand", () => {
  it("builds the Claude Code setup command", () => {
    expect(buildSetupCommand("https://h.example", "hh_x")).toBe(
      'claude mcp add --transport http home-hub https://h.example/mcp --header "Authorization: Bearer hh_x"',
    );
  });
});
