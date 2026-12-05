import type { ReactNode } from "react";
import { Star } from "lucide-react";
import type { NflGame, NflTeamLine } from "@/types/models/sports";
import { formatKickoff } from "@/lib/sports/nfl-scoreboard";
import { cn } from "@/lib/utils";
import { TeamLogo } from "./team-logo";

const LIVE_STATES = new Set(["in_progress", "halftime", "delayed"]);

function TeamRow({
  team,
  home,
  showScore,
  isFinal,
}: {
  team: NflTeamLine;
  home: boolean;
  showScore: boolean;
  isFinal: boolean;
}) {
  const scoreClass = isFinal
    ? team.winner
      ? "font-semibold"
      : "text-muted-foreground"
    : "font-semibold";
  return (
    <div className="flex items-center gap-2">
      <TeamLogo team={team} />
      <span className="sr-only">{home ? "home" : "away"}</span>
      <span className="text-sm font-medium @xl:text-lg">
        {home ? "@ " : ""}
        {team.abbreviation}
      </span>
      <span className="truncate text-sm text-muted-foreground @xl:text-lg">{team.name}</span>
      {team.record && (
        <span className="text-xs text-muted-foreground @xl:text-base">{team.record}</span>
      )}
      {showScore && team.score !== null && (
        <span
          data-testid={`${home ? "home" : "away"}-score`}
          className={cn("ml-auto tabular-nums text-lg @xl:text-2xl", scoreClass)}
        >
          {team.score}
        </span>
      )}
    </div>
  );
}

export function NflGameCard({
  game,
  favorite,
  timeZone,
}: {
  game: NflGame;
  favorite: boolean;
  timeZone?: string | undefined;
}) {
  const live = LIVE_STATES.has(game.state);
  const isFinal = game.state === "final";
  const showScore = live || isFinal;

  let status: ReactNode;
  if (game.state === "scheduled") {
    status = (
      <>
        <span>{formatKickoff(game.kickoff, timeZone)}</span>
        {game.broadcast && <span>{game.broadcast}</span>}
      </>
    );
  } else if (live) {
    status = (
      <>
        <span className="flex items-center gap-1 font-medium text-destructive">
          <span
            aria-hidden="true"
            className="size-2 animate-pulse rounded-full bg-destructive motion-reduce:animate-none"
          />
          Live
        </span>
        <span>{game.statusDetail}</span>
      </>
    );
  } else if (isFinal) {
    status = <span>{game.statusDetail}</span>;
  } else {
    status = <span>{game.state === "postponed" ? "Postponed" : "Canceled"}</span>;
  }

  const className = cn(
    "relative block rounded-md border p-2 outline-none focus-visible:ring-2 focus-visible:ring-ring coarse:min-h-11",
    favorite ? "border-primary" : "border-border",
    game.boxScoreUrl && "hover:bg-accent/50",
  );

  const body = (
    <>
      {favorite && (
        <Star
          aria-label="Favorite team"
          role="img"
          className="absolute right-1 top-1 size-3.5 fill-primary text-primary"
        />
      )}
      <TeamRow team={game.away} home={false} showScore={showScore} isFinal={isFinal} />
      <TeamRow team={game.home} home showScore={showScore} isFinal={isFinal} />
      <div className="mt-1 flex items-center gap-2 text-xs text-muted-foreground @xl:text-base">
        {status}
      </div>
    </>
  );

  if (game.boxScoreUrl) {
    return (
      <a
        href={game.boxScoreUrl}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={`${game.away.abbreviation} at ${game.home.abbreviation} box score on Sleeper`}
        className={className}
      >
        {body}
      </a>
    );
  }
  return (
    <div tabIndex={0} className={className}>
      {body}
    </div>
  );
}
