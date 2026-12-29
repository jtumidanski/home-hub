import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("@/lib/api/client", () => ({
  api: { get: vi.fn().mockResolvedValue({ data: {} }), clearHousehold: vi.fn() },
}));

describe("sportsService.getNflScoreboard", () => {
  beforeEach(() => vi.clearAllMocks());

  it("requests the current week without a ref", async () => {
    const { api } = await import("@/lib/api/client");
    const { sportsService } = await import("../sports");
    await sportsService.getNflScoreboard();
    expect(api.get).toHaveBeenCalledWith("/sports/nfl/scoreboard");
  });

  it("adds query params for a week ref", async () => {
    const { api } = await import("@/lib/api/client");
    const { sportsService } = await import("../sports");
    await sportsService.getNflScoreboard({ season: 2026, seasonType: 2, week: 12 });
    expect(api.get).toHaveBeenCalledWith(
      "/sports/nfl/scoreboard?season=2026&seasonType=2&week=12",
    );
  });
});
