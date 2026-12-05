import { describe, it, expect } from "vitest";
import type { ZodArray } from "zod";
import { nflScoresWidget } from "@/lib/dashboard/widgets/nfl-scores";

const schema = nflScoresWidget.configSchema;
const teams = ["ARI", "ATL", "BAL", "BUF", "CAR", "CHI", "CIN", "CLE", "DAL"];

describe("nfl-scores widget definition", () => {
  it("declares metadata", () => {
    expect(nflScoresWidget.type).toBe("nfl-scores");
    expect(nflScoresWidget.displayName).toBe("NFL Scores");
    expect(nflScoresWidget.description).toBe("This week's NFL games and scores");
    expect(nflScoresWidget.dataScope).toBe("household");
    expect(nflScoresWidget.defaultSize).toEqual({ w: 6, h: 4 });
    expect(nflScoresWidget.minSize).toEqual({ w: 3, h: 3 });
    expect(nflScoresWidget.maxSize).toEqual({ w: 12, h: 8 });
    expect(nflScoresWidget.defaultConfig).toEqual({ favoriteTeams: [], columns: "auto" });
  });

  it("defaults favoriteTeams to []", () => {
    const r = schema.safeParse({});
    expect(r.success).toBe(true);
    if (r.success) expect(r.data.favoriteTeams).toEqual([]);
  });

  it("validates favoriteTeams", () => {
    expect(schema.safeParse({ favoriteTeams: teams.slice(0, 8) }).success).toBe(true);
    expect(schema.safeParse({ favoriteTeams: teams }).success).toBe(false);
    expect(schema.safeParse({ favoriteTeams: ["KC", "KC"] }).success).toBe(false);
    expect(schema.safeParse({ favoriteTeams: ["XYZ"] }).success).toBe(false);
    expect(schema.safeParse({ favoriteTeams: ["kc"] }).success).toBe(false);
  });

  it("defaults columns to auto and accepts 1-4 only", () => {
    const r = schema.safeParse({});
    expect(r.success).toBe(true);
    if (r.success) expect(r.data.columns).toBe("auto");
    for (const c of ["auto", "1", "2", "3", "4"]) {
      expect(schema.safeParse({ columns: c }).success).toBe(true);
    }
    expect(schema.safeParse({ columns: "5" }).success).toBe(false);
  });

  it("rejects an 81-character title", () => {
    expect(schema.safeParse({ title: "x".repeat(81) }).success).toBe(false);
    expect(schema.safeParse({ title: "x".repeat(80) }).success).toBe(true);
  });

  it("exposes optionLabels meta on the inner array", () => {
    const shape = (schema as unknown as { shape: Record<string, { _def: { innerType: ZodArray } }> }).shape;
    const inner = shape["favoriteTeams"]!._def.innerType;
    const meta = inner.meta() as { optionLabels: Record<string, string> };
    expect(meta.optionLabels["KC"]).toBe("Kansas City Chiefs");
  });
});
