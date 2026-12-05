export type NflGameState =
  | "scheduled"
  | "in_progress"
  | "halftime"
  | "delayed"
  | "final"
  | "postponed"
  | "canceled";

export interface NflWeekRef {
  season: number;
  seasonType: number;
  week: number;
}

export interface NflTeamLine {
  abbreviation: string;
  name: string;
  displayName: string;
  logoUrl: string | null;
  record: string | null;
  score: number | null;
  winner: boolean | null;
}

export interface NflGame {
  id: string;
  kickoff: string;
  state: NflGameState;
  statusDetail: string;
  period: number | null;
  displayClock: string | null;
  away: NflTeamLine;
  home: NflTeamLine;
  venue: string | null;
  broadcast: string | null;
  boxScoreUrl: string | null;
  espnUrl: string | null;
}

export interface NflScoreboardAttributes {
  season: number;
  seasonType: number;
  seasonTypeLabel: string;
  week: number;
  weekLabel: string;
  startDate: string;
  endDate: string;
  isCurrent: boolean;
  previous: NflWeekRef | null;
  next: NflWeekRef | null;
  teamsOnBye: string[];
  fetchedAt: string;
  stale: boolean;
  games: NflGame[];
}

export interface NflScoreboard {
  id: string;
  type: "nfl-scoreboards";
  attributes: NflScoreboardAttributes;
}
