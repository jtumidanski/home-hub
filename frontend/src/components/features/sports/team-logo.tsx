import { useState } from "react";
import type { NflTeamLine } from "@/types/models/sports";

export function TeamLogo({ team }: { team: NflTeamLine }) {
  const [failed, setFailed] = useState(false);
  if (team.logoUrl === null || failed) {
    return (
      <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-[10px] font-semibold text-muted-foreground">
        {team.abbreviation}
      </span>
    );
  }
  return (
    <img
      src={team.logoUrl}
      alt={`${team.displayName} logo`}
      loading="lazy"
      onError={() => setFailed(true)}
      className="hidden size-6 shrink-0 object-contain @xs:block"
    />
  );
}
