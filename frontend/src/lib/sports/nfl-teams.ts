export const NFL_TEAMS = [
  { abbreviation: "ARI", displayName: "Arizona Cardinals" },
  { abbreviation: "ATL", displayName: "Atlanta Falcons" },
  { abbreviation: "BAL", displayName: "Baltimore Ravens" },
  { abbreviation: "BUF", displayName: "Buffalo Bills" },
  { abbreviation: "CAR", displayName: "Carolina Panthers" },
  { abbreviation: "CHI", displayName: "Chicago Bears" },
  { abbreviation: "CIN", displayName: "Cincinnati Bengals" },
  { abbreviation: "CLE", displayName: "Cleveland Browns" },
  { abbreviation: "DAL", displayName: "Dallas Cowboys" },
  { abbreviation: "DEN", displayName: "Denver Broncos" },
  { abbreviation: "DET", displayName: "Detroit Lions" },
  { abbreviation: "GB", displayName: "Green Bay Packers" },
  { abbreviation: "HOU", displayName: "Houston Texans" },
  { abbreviation: "IND", displayName: "Indianapolis Colts" },
  { abbreviation: "JAX", displayName: "Jacksonville Jaguars" },
  { abbreviation: "KC", displayName: "Kansas City Chiefs" },
  { abbreviation: "LV", displayName: "Las Vegas Raiders" },
  { abbreviation: "LAC", displayName: "Los Angeles Chargers" },
  { abbreviation: "LAR", displayName: "Los Angeles Rams" },
  { abbreviation: "MIA", displayName: "Miami Dolphins" },
  { abbreviation: "MIN", displayName: "Minnesota Vikings" },
  { abbreviation: "NE", displayName: "New England Patriots" },
  { abbreviation: "NO", displayName: "New Orleans Saints" },
  { abbreviation: "NYG", displayName: "New York Giants" },
  { abbreviation: "NYJ", displayName: "New York Jets" },
  { abbreviation: "PHI", displayName: "Philadelphia Eagles" },
  { abbreviation: "PIT", displayName: "Pittsburgh Steelers" },
  { abbreviation: "SF", displayName: "San Francisco 49ers" },
  { abbreviation: "SEA", displayName: "Seattle Seahawks" },
  { abbreviation: "TB", displayName: "Tampa Bay Buccaneers" },
  { abbreviation: "TEN", displayName: "Tennessee Titans" },
  { abbreviation: "WSH", displayName: "Washington Commanders" },
] as const;

export type NflTeamAbbr = (typeof NFL_TEAMS)[number]["abbreviation"];

export const NFL_TEAM_ABBRS = NFL_TEAMS.map((t) => t.abbreviation) as unknown as readonly [
  NflTeamAbbr,
  ...NflTeamAbbr[],
];

export const NFL_TEAM_LABELS = Object.fromEntries(
  NFL_TEAMS.map((t) => [t.abbreviation, t.displayName]),
) as Record<NflTeamAbbr, string>;
