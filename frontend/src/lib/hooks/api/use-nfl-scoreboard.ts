import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { sportsService } from "@/services/api/sports";
import { refetchIntervalFor } from "@/lib/sports/nfl-scoreboard";
import type { NflWeekRef } from "@/types/models/sports";

// Scoreboard data is global (not household-scoped), so keys carry no tenant segment.
export const nflKeys = {
  all: ["sports", "nfl"] as const,
  scoreboard: (ref?: NflWeekRef) =>
    ref
      ? (["sports", "nfl", "scoreboard", ref.season, ref.seasonType, ref.week] as const)
      : (["sports", "nfl", "scoreboard"] as const),
};

export function useNflScoreboard(ref: NflWeekRef | null) {
  return useQuery({
    queryKey: nflKeys.scoreboard(ref ?? undefined),
    queryFn: () => sportsService.getNflScoreboard(ref ?? undefined),
    select: (r) => r.data,
    refetchInterval: (q) => refetchIntervalFor(q.state.data?.data.attributes, Date.now()),
    placeholderData: keepPreviousData,
  });
}
