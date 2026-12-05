import { useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "@/lib/utils";
import { useTenant } from "@/context/tenant-context";
import { useNflScoreboard } from "@/lib/hooks/api/use-nfl-scoreboard";
import { isFavoriteGame, sortGames, weekHeading } from "@/lib/sports/nfl-scoreboard";
import type { NflWeekRef } from "@/types/models/sports";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import { WidgetError } from "@/components/features/dashboard-widgets/widget-error";
import { NflGameCard } from "./nfl-game-card";

export type NflColumns = "auto" | "1" | "2" | "3" | "4";

export interface NflScoreboardWidgetProps {
  favoriteTeams: readonly string[];
  title?: string;
  columns?: NflColumns;
}

// Static class names so Tailwind can see them. Fixed counts still collapse to
// one column below @md.
const COLUMN_CLASSES: Record<NflColumns, string> = {
  auto: "grid-cols-1 @2xl:grid-cols-2 @5xl:grid-cols-3 @7xl:grid-cols-4",
  "1": "grid-cols-1",
  "2": "grid-cols-1 @md:grid-cols-2",
  "3": "grid-cols-1 @md:grid-cols-3",
  "4": "grid-cols-1 @md:grid-cols-4",
};

export function NflScoreboardWidget({ favoriteTeams, title, columns = "auto" }: NflScoreboardWidgetProps) {
  const [ref, setRef] = useState<NflWeekRef | null>(null);
  const { household } = useTenant();
  const timeZone = household?.attributes.timezone;
  const { data, isLoading, isError, isPlaceholderData } = useNflScoreboard(ref);
  const attrs = data?.attributes;

  const thisWeekButton = (
    <Button variant="outline" size="sm" onClick={() => setRef(null)}>
      This week
    </Button>
  );
  const thisWeek = ref !== null && !(attrs?.isCurrent ?? false) && thisWeekButton;

  if (!attrs) {
    if (isError) {
      return (
        <div className="flex h-full flex-col gap-2">
          <WidgetError message="NFL scores unavailable" />
          {ref !== null && thisWeekButton}
        </div>
      );
    }
    if (isLoading || !data) {
      return (
        <Card className="@container h-full">
          <CardHeader className="pb-2">
            <CardTitle className="font-heading text-lg @xl:text-2xl">{title ?? "NFL"}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-2">
            <Skeleton data-slot="skeleton" className="h-12 w-full" />
            <Skeleton data-slot="skeleton" className="h-12 w-full" />
          </CardContent>
        </Card>
      );
    }
  }

  const games = attrs ? sortGames(attrs.games, favoriteTeams) : [];

  return (
    <Card className="@container flex h-full min-h-0 flex-col">
      <CardHeader className="pb-2">
        <div className="flex items-center gap-2">
          <CardTitle className="font-heading text-lg @xl:text-2xl">{title ?? "NFL"}</CardTitle>
          {attrs && (
            <span className="text-sm text-muted-foreground @xl:text-lg">{weekHeading(attrs)}</span>
          )}
          <div className="ml-auto flex items-center gap-1">
            {thisWeek}
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label="Previous week"
              disabled={!attrs?.previous || isPlaceholderData}
              onClick={() => attrs?.previous && setRef(attrs.previous)}
            >
              <ChevronLeft aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label="Next week"
              disabled={!attrs?.next || isPlaceholderData}
              onClick={() => attrs?.next && setRef(attrs.next)}
            >
              <ChevronRight aria-hidden="true" />
            </Button>
          </div>
        </div>
      </CardHeader>
      <CardContent className="flex min-h-0 flex-1 flex-col gap-2">
        <div className={cn("min-h-0 flex-1 gap-2 overflow-y-auto grid", COLUMN_CLASSES[columns] ?? COLUMN_CLASSES.auto)}>
          {games.length === 0 ? (
            <p className="col-span-full text-sm text-muted-foreground @xl:text-lg">No games this week</p>
          ) : (
            games.map((g) => (
              <NflGameCard
                key={g.id}
                game={g}
                favorite={isFavoriteGame(g, favoriteTeams)}
                timeZone={timeZone}
              />
            ))
          )}
        </div>
        {attrs && attrs.teamsOnBye.length > 0 && (
          <p className="text-xs text-muted-foreground @xl:text-base">
            Bye: {attrs.teamsOnBye.join(", ")}
          </p>
        )}
        {attrs?.stale && (
          <p className="text-xs text-muted-foreground @xl:text-base">Scores may be delayed</p>
        )}
      </CardContent>
    </Card>
  );
}
