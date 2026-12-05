import { z } from "zod";
import { NflScoresWidgetAdapter } from "@/components/features/dashboard-widgets/nfl-scores-adapter";
import type { WidgetDefinition } from "@/lib/dashboard/widget-registry";
import { NFL_TEAM_ABBRS, NFL_TEAM_LABELS } from "@/lib/sports/nfl-teams";
import type { NflTeamAbbr } from "@/lib/sports/nfl-teams";

const schema = z.object({
  title: z.string().max(80).optional(),
  favoriteTeams: z
    .array(z.enum(NFL_TEAM_ABBRS))
    .max(8)
    .refine((a) => new Set(a).size === a.length, "Duplicate team")
    .meta({ optionLabels: NFL_TEAM_LABELS })
    .default([]),
  columns: z.enum(["auto", "1", "2", "3", "4"]).default("auto"),
});

export type NflScoresConfig = {
  title?: string;
  favoriteTeams: NflTeamAbbr[];
  columns?: "auto" | "1" | "2" | "3" | "4";
};

export const nflScoresWidget: WidgetDefinition<NflScoresConfig> = {
  type: "nfl-scores",
  displayName: "NFL Scores",
  description: "This week's NFL games and scores",
  component: NflScoresWidgetAdapter,
  configSchema: schema as unknown as WidgetDefinition<NflScoresConfig>["configSchema"],
  defaultConfig: { favoriteTeams: [], columns: "auto" },
  defaultSize: { w: 6, h: 4 },
  minSize: { w: 3, h: 3 },
  maxSize: { w: 12, h: 8 },
  dataScope: "household",
};
