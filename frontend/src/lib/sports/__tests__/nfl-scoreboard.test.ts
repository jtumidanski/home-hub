import { describe, it, expect } from "vitest";
import {
  formatKickoff,
  isLiveish,
  refetchIntervalFor,
  sortGames,
  weekHeading,
} from "../nfl-scoreboard";
import type { NflGame, NflGameState, NflScoreboardAttributes } from "@/types/models/sports";

const NOW = Date.parse("2026-12-06T18:00:00Z");
const H = 60 * 60 * 1000;

function game(id: string, state: NflGameState, kickoffMs: number, away = "AAA", home = "BBB"): NflGame {
  const team = (abbreviation: string) => ({
    abbreviation,
    name: abbreviation,
    displayName: abbreviation,
    logoUrl: null,
    record: null,
    score: null,
    winner: null,
  });
  return {
    id,
    kickoff: new Date(kickoffMs).toISOString(),
    state,
    statusDetail: "",
    period: null,
    displayClock: null,
    away: team(away),
    home: team(home),
    venue: null,
    broadcast: null,
    boxScoreUrl: null,
    espnUrl: null,
  };
}

function attrs(games: NflGame[]): NflScoreboardAttributes {
  return {
    season: 2026, seasonType: 2, seasonTypeLabel: "Regular Season", week: 13, weekLabel: "Week 13",
    startDate: "", endDate: "", isCurrent: true, previous: null, next: null,
    teamsOnBye: [], fetchedAt: "", stale: false, games,
  };
}

describe("refetchIntervalFor", () => {
  it.each(["in_progress", "halftime", "delayed"] as const)("is 60s for %s", (s) => {
    expect(refetchIntervalFor(attrs([game("1", s, NOW + 5 * H)]), NOW)).toBe(60_000);
  });
  it("is 60s for scheduled within grace window", () => {
    expect(refetchIntervalFor(attrs([game("1", "scheduled", NOW - H)]), NOW)).toBe(60_000);
    expect(refetchIntervalFor(attrs([game("1", "scheduled", NOW)]), NOW)).toBe(60_000);
    expect(isLiveish([game("1", "scheduled", NOW - H)], NOW)).toBe(true);
  });
  it("is 600s at exactly now-4h, future kickoff, all final, or no data", () => {
    expect(refetchIntervalFor(attrs([game("1", "scheduled", NOW - 4 * H)]), NOW)).toBe(600_000);
    expect(refetchIntervalFor(attrs([game("1", "scheduled", NOW + H)]), NOW)).toBe(600_000);
    expect(refetchIntervalFor(attrs([game("1", "final", NOW - H)]), NOW)).toBe(600_000);
    expect(refetchIntervalFor(undefined, NOW)).toBe(600_000);
  });
});

describe("sortGames", () => {
  it("puts favorites first, then kickoff, then id", () => {
    const fav = game("9", "scheduled", NOW + 3 * H, "KC", "DEN");
    const early = game("5", "scheduled", NOW + H);
    const tieB = game("402", "scheduled", NOW + 2 * H);
    const tieA = game("401", "scheduled", NOW + 2 * H);
    const input = [tieB, early, fav, tieA];
    const copy = [...input];
    expect(sortGames(input, ["KC"]).map((g) => g.id)).toEqual(["9", "5", "401", "402"]);
    expect(input).toEqual(copy);
  });
});

describe("formatKickoff", () => {
  const iso = "2026-12-04T01:15:00Z";
  it("formats in a given zone", () => {
    expect(formatKickoff(iso, "America/New_York")).toBe("Thu 8:15 PM");
    expect(formatKickoff(iso, "America/Los_Angeles")).toBe("Thu 5:15 PM");
  });
  it("falls back without a zone or with an invalid zone", () => {
    expect(formatKickoff(iso, undefined)).not.toBe("");
    expect(formatKickoff(iso, "Not/AZone")).not.toBe("");
  });
});

describe("weekHeading", () => {
  it("omits label for regular season", () => {
    expect(weekHeading({ weekLabel: "Week 13", seasonType: 2, seasonTypeLabel: "Regular Season" })).toBe("Week 13");
  });
  it("appends label otherwise", () => {
    expect(weekHeading({ weekLabel: "Week 2", seasonType: 1, seasonTypeLabel: "Preseason" })).toBe("Week 2 · Preseason");
    expect(weekHeading({ weekLabel: "Wild Card", seasonType: 3, seasonTypeLabel: "Postseason" })).toBe("Wild Card · Postseason");
  });
});
