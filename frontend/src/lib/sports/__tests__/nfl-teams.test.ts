import { describe, it, expect } from "vitest";
import { NFL_TEAMS, NFL_TEAM_ABBRS, NFL_TEAM_LABELS } from "../nfl-teams";

describe("nfl teams", () => {
  it("has 32 unique teams", () => {
    expect(NFL_TEAMS).toHaveLength(32);
    expect(new Set(NFL_TEAMS.map((t) => t.abbreviation)).size).toBe(32);
    expect(NFL_TEAM_ABBRS).toHaveLength(32);
  });
  it("uses WSH not WAS", () => {
    const abbrs: readonly string[] = NFL_TEAM_ABBRS;
    expect(abbrs).toContain("WSH");
    expect(abbrs).not.toContain("WAS");
  });
  it("labels every abbreviation", () => {
    for (const abbr of NFL_TEAM_ABBRS) expect(NFL_TEAM_LABELS[abbr]).toBeTruthy();
  });
});
