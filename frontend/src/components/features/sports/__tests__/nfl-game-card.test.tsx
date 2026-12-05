import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { NflGameCard } from "../nfl-game-card";
import type { NflGame, NflTeamLine } from "@/types/models/sports";

function makeTeam(abbreviation: string, overrides: Partial<NflTeamLine> = {}): NflTeamLine {
  return {
    abbreviation,
    name: abbreviation,
    displayName: `${abbreviation} Team`,
    logoUrl: null,
    record: null,
    score: null,
    winner: null,
    ...overrides,
  };
}

function makeGame(overrides: Partial<NflGame> = {}): NflGame {
  return {
    id: "g1",
    kickoff: "2026-12-04T01:15:00Z",
    state: "scheduled",
    statusDetail: "",
    period: null,
    displayClock: null,
    away: makeTeam("KC"),
    home: makeTeam("LAR"),
    venue: null,
    broadcast: null,
    boxScoreUrl: null,
    espnUrl: null,
    ...overrides,
  };
}

describe("NflGameCard", () => {
  it("shows kickoff and broadcast for scheduled games, no scores", () => {
    render(
      <NflGameCard
        game={makeGame({ broadcast: "Prime Video" })}
        favorite={false}
        timeZone="America/New_York"
      />,
    );
    expect(screen.getByText("Thu 8:15 PM")).toBeInTheDocument();
    expect(screen.getByText("Prime Video")).toBeInTheDocument();
    expect(screen.queryByTestId("away-score")).not.toBeInTheDocument();
    expect(screen.queryByTestId("home-score")).not.toBeInTheDocument();
  });

  it.each(["in_progress", "halftime", "delayed"] as const)(
    "shows scores, detail and Live for %s",
    (state) => {
      render(
        <NflGameCard
          game={makeGame({
            state,
            statusDetail: "Q3 4:12",
            away: makeTeam("KC", { score: 17 }),
            home: makeTeam("LAR", { score: 14 }),
          })}
          favorite={false}
        />,
      );
      expect(screen.getByText("17")).toBeInTheDocument();
      expect(screen.getByText("14")).toBeInTheDocument();
      expect(screen.getByText("Q3 4:12")).toBeInTheDocument();
      expect(screen.getByText("Live")).toBeInTheDocument();
    },
  );

  it("styles the winner and loser of a final game", () => {
    render(
      <NflGameCard
        game={makeGame({
          state: "final",
          statusDetail: "Final/OT",
          away: makeTeam("KC", { score: 27, winner: true }),
          home: makeTeam("LAR", { score: 24, winner: false }),
        })}
        favorite={false}
      />,
    );
    expect(screen.getByTestId("away-score")).toHaveClass("font-semibold");
    expect(screen.getByTestId("home-score")).toHaveClass("text-muted-foreground");
    expect(screen.getByText("Final/OT")).toBeInTheDocument();
  });

  it("shows Postponed without scores", () => {
    render(<NflGameCard game={makeGame({ state: "postponed" })} favorite={false} />);
    expect(screen.getByText("Postponed")).toBeInTheDocument();
    expect(screen.queryByTestId("away-score")).not.toBeInTheDocument();
  });

  it("shows Canceled without scores", () => {
    render(<NflGameCard game={makeGame({ state: "canceled" })} favorite={false} />);
    expect(screen.getByText("Canceled")).toBeInTheDocument();
    expect(screen.queryByTestId("home-score")).not.toBeInTheDocument();
  });

  it("renders an external link when boxScoreUrl is present", () => {
    render(
      <NflGameCard
        game={makeGame({ boxScoreUrl: "https://sleeper.com/box/1" })}
        favorite={false}
      />,
    );
    const link = screen.getByRole("link", { name: "KC at LAR box score on Sleeper" });
    expect(link).toHaveAttribute("href", "https://sleeper.com/box/1");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("renders a focusable non-link root when boxScoreUrl is null", () => {
    const { container } = render(<NflGameCard game={makeGame()} favorite={false} />);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(container.firstElementChild).toHaveAttribute("tabindex", "0");
  });

  it("shows the favorite star only for favorites", () => {
    const { rerender } = render(<NflGameCard game={makeGame()} favorite />);
    expect(screen.getByLabelText("Favorite team")).toBeInTheDocument();
    rerender(<NflGameCard game={makeGame()} favorite={false} />);
    expect(screen.queryByLabelText("Favorite team")).not.toBeInTheDocument();
  });

  it("prefixes the home row with @", () => {
    render(<NflGameCard game={makeGame()} favorite={false} />);
    expect(screen.getByText(/@\s*LAR/)).toBeInTheDocument();
  });
});
