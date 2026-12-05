import type { NflGame, NflScoreboardAttributes } from "@/types/models/sports";

export const KICKOFF_GRACE_MS = 4 * 60 * 60 * 1000;
export const LIVE_REFETCH_MS = 60_000;
export const IDLE_REFETCH_MS = 600_000;

export function isLiveish(games: NflGame[], nowMs: number): boolean {
  return games.some((g) => {
    if (g.state === "in_progress" || g.state === "halftime" || g.state === "delayed") {
      return true;
    }
    if (g.state === "scheduled") {
      const kickoff = Date.parse(g.kickoff);
      return kickoff <= nowMs && kickoff > nowMs - KICKOFF_GRACE_MS;
    }
    return false;
  });
}

export function refetchIntervalFor(
  attrs: NflScoreboardAttributes | undefined,
  nowMs: number,
): number {
  return attrs && isLiveish(attrs.games, nowMs) ? LIVE_REFETCH_MS : IDLE_REFETCH_MS;
}

export function isFavoriteGame(g: NflGame, favorites: readonly string[]): boolean {
  return favorites.includes(g.away.abbreviation) || favorites.includes(g.home.abbreviation);
}

export function sortGames(games: readonly NflGame[], favorites: readonly string[]): NflGame[] {
  return [...games].sort((a, b) => {
    const fa = isFavoriteGame(a, favorites) ? 0 : 1;
    const fb = isFavoriteGame(b, favorites) ? 0 : 1;
    if (fa !== fb) return fa - fb;
    const ka = Date.parse(a.kickoff);
    const kb = Date.parse(b.kickoff);
    if (ka !== kb) return ka - kb;
    return a.id.localeCompare(b.id);
  });
}

export function formatKickoff(iso: string, tz?: string): string {
  const opts: Intl.DateTimeFormatOptions = {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  };
  let fmt: Intl.DateTimeFormat;
  try {
    fmt = new Intl.DateTimeFormat("en-US", { ...opts, timeZone: tz });
  } catch (e) {
    if (!(e instanceof RangeError)) throw e;
    fmt = new Intl.DateTimeFormat("en-US", opts);
  }
  // Newer ICU emits U+202F before AM/PM; normalize to a regular space.
  return fmt.format(new Date(iso)).replace(/[\u202f\u00a0]/g, " ").replace(",", "");
}

export function weekHeading(
  attrs: Pick<NflScoreboardAttributes, "weekLabel" | "seasonType" | "seasonTypeLabel">,
): string {
  return attrs.seasonType === 2
    ? attrs.weekLabel
    : `${attrs.weekLabel} · ${attrs.seasonTypeLabel}`;
}
