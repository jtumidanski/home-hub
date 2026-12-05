import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import type { NflGame, NflScoreboard, NflScoreboardAttributes, NflTeamLine } from "@/types/models/sports";

const hookState = vi.hoisted(() => ({
  current: {} as Record<string, unknown>,
  calls: [] as unknown[],
}));

vi.mock("@/lib/hooks/api/use-nfl-scoreboard", () => ({
  useNflScoreboard: (ref: unknown) => {
    hookState.calls.push(ref);
    return hookState.current;
  },
}));
vi.mock("@/context/tenant-context", () => ({
  useTenant: () => ({ household: { attributes: { timezone: "America/New_York" } } }),
}));

import { NflScoreboardWidget } from "../nfl-scoreboard-widget";

function makeTeam(abbreviation: string): NflTeamLine {
  return {
    abbreviation,
    name: abbreviation,
    displayName: `${abbreviation} Team`,
    logoUrl: null,
    record: null,
    score: null,
    winner: null,
  };
}

function makeGame(id: string, away: string, home: string, kickoff: string): NflGame {
  return {
    id,
    kickoff,
    state: "scheduled",
    statusDetail: "",
    period: null,
    displayClock: null,
    away: makeTeam(away),
    home: makeTeam(home),
    venue: null,
    broadcast: null,
    boxScoreUrl: null,
    espnUrl: null,
  };
}

function makeBoard(overrides: Partial<NflScoreboardAttributes> = {}): NflScoreboard {
  return {
    id: "2026-2-13",
    type: "nfl-scoreboards",
    attributes: {
      season: 2026,
      seasonType: 2,
      seasonTypeLabel: "Regular Season",
      week: 13,
      weekLabel: "Week 13",
      startDate: "2026-12-01",
      endDate: "2026-12-07",
      isCurrent: true,
      previous: { season: 2026, seasonType: 2, week: 12 },
      next: { season: 2026, seasonType: 2, week: 14 },
      teamsOnBye: [],
      fetchedAt: "2026-12-04T00:00:00Z",
      stale: false,
      games: [
        makeGame("a", "BUF", "MIA", "2026-12-06T18:00:00Z"),
        makeGame("b", "LAR", "SEA", "2026-12-06T23:00:00Z"),
      ],
      ...overrides,
    },
  };
}

function setHook(state: Record<string, unknown>) {
  hookState.current = { data: undefined, isLoading: false, isError: false, isPlaceholderData: false, ...state };
}

const lastCall = () => hookState.calls[hookState.calls.length - 1];

describe("NflScoreboardWidget", () => {
  beforeEach(() => {
    hookState.calls = [];
    setHook({ data: makeBoard() });
  });

  it("shows the default title and week heading", () => {
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByText("NFL")).toBeInTheDocument();
    expect(screen.getByText("Week 13")).toBeInTheDocument();
  });

  it("uses a custom title", () => {
    render(<NflScoreboardWidget favoriteTeams={[]} title="Sunday" />);
    expect(screen.getByText("Sunday")).toBeInTheDocument();
    expect(screen.queryByText("NFL")).not.toBeInTheDocument();
  });

  it("disables previous when null and navigates next", () => {
    setHook({ data: makeBoard({ previous: null }) });
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByRole("button", { name: "Previous week" })).toBeDisabled();
    const next = screen.getByRole("button", { name: "Next week" });
    expect(next).toBeEnabled();
    fireEvent.click(next);
    expect(lastCall()).toEqual({ season: 2026, seasonType: 2, week: 14 });
  });

  it("shows This week only after navigating and resets on click", () => {
    const { rerender } = render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.queryByRole("button", { name: "This week" })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Next week" }));
    setHook({ data: makeBoard({ isCurrent: false }) });
    rerender(<NflScoreboardWidget favoriteTeams={[]} />);
    fireEvent.click(screen.getByRole("button", { name: "This week" }));
    expect(lastCall()).toBeNull();
    expect(screen.queryByRole("button", { name: "This week" })).not.toBeInTheDocument();
  });

  it("hides This week when navigating back to the current week", () => {
    const { rerender } = render(<NflScoreboardWidget favoriteTeams={[]} />);
    fireEvent.click(screen.getByRole("button", { name: "Next week" }));
    setHook({ data: makeBoard({ isCurrent: false }) });
    rerender(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByRole("button", { name: "This week" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Previous week" }));
    setHook({ data: makeBoard({ isCurrent: true }) });
    rerender(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.queryByRole("button", { name: "This week" })).not.toBeInTheDocument();
  });

  it("applies container-query columns for auto and a fixed grid class otherwise", () => {
    const { container, rerender } = render(<NflScoreboardWidget favoriteTeams={[]} />);
    const grid = () => container.querySelector("div.overflow-y-auto") as HTMLElement;
    expect(grid().className).toContain("@2xl:grid-cols-2");
    expect(grid().className).toContain("@7xl:grid-cols-4");
    rerender(<NflScoreboardWidget favoriteTeams={[]} columns="3" />);
    expect(grid().className).toContain("@md:grid-cols-3");
    expect(grid().className).not.toContain("@2xl:grid-cols-2");
  });

  it("disables navigation while showing placeholder data", () => {
    setHook({ data: makeBoard(), isPlaceholderData: true });
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByRole("button", { name: "Previous week" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next week" })).toBeDisabled();
  });

  it("shows the error and a This week escape after navigating", () => {
    const { rerender } = render(<NflScoreboardWidget favoriteTeams={[]} />);
    fireEvent.click(screen.getByRole("button", { name: "Next week" }));
    setHook({ isError: true, data: undefined });
    rerender(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByText("NFL scores unavailable")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "This week" }));
    expect(lastCall()).toBeNull();
  });

  it("puts favorite games first", () => {
    render(<NflScoreboardWidget favoriteTeams={["LAR"]} />);
    const cards = document.querySelectorAll("div[tabindex='0']");
    expect(cards).toHaveLength(2);
    expect(cards[0]).toHaveTextContent("LAR");
  });

  it("lists teams on bye", () => {
    setHook({ data: makeBoard({ teamsOnBye: ["BAL", "IND"] }) });
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByText("Bye: BAL, IND")).toBeInTheDocument();
  });

  it("omits the bye line when empty", () => {
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.queryByText(/Bye:/)).not.toBeInTheDocument();
  });

  it("warns when data is stale", () => {
    setHook({ data: makeBoard({ stale: true }) });
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByText("Scores may be delayed")).toBeInTheDocument();
  });

  it("shows an empty state", () => {
    setHook({ data: makeBoard({ games: [] }) });
    render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(screen.getByText("No games this week")).toBeInTheDocument();
  });

  it("shows a skeleton while loading", () => {
    setHook({ isLoading: true, data: undefined });
    const { container } = render(<NflScoreboardWidget favoriteTeams={[]} />);
    expect(container.querySelector("[data-slot='skeleton']")).not.toBeNull();
    expect(screen.queryByText("LAR")).not.toBeInTheDocument();
  });

  it("shows the title while loading", () => {
    setHook({ isLoading: true, data: undefined });
    render(<NflScoreboardWidget favoriteTeams={[]} title="My NFL" />);
    expect(screen.getByText("My NFL")).toBeInTheDocument();
  });
});
