import { NflScoreboardWidget } from "@/components/features/sports/nfl-scoreboard-widget";
import type { NflScoresConfig } from "@/lib/dashboard/widgets/nfl-scores";

export function NflScoresWidgetAdapter({ config }: { config: NflScoresConfig }) {
  return (
    <div className="@container h-full">
      <NflScoreboardWidget
        favoriteTeams={config.favoriteTeams}
        columns={config.columns ?? "auto"}
        {...(config.title !== undefined ? { title: config.title } : {})}
      />
    </div>
  );
}
