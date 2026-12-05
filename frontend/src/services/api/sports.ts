import { api } from "@/lib/api/client";
import type { ApiResponse } from "@/types/api/responses";
import type { NflScoreboard, NflWeekRef } from "@/types/models/sports";

class SportsService {
  getNflScoreboard(ref?: NflWeekRef) {
    let query = "";
    if (ref) {
      const params = new URLSearchParams({
        season: String(ref.season),
        seasonType: String(ref.seasonType),
        week: String(ref.week),
      });
      query = `?${params}`;
    }
    return api.get<ApiResponse<NflScoreboard>>(`/sports/nfl/scoreboard${query}`);
  }
}

export const sportsService = new SportsService();
