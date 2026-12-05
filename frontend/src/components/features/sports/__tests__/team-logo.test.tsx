import { describe, it, expect } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { TeamLogo } from "../team-logo";
import type { NflTeamLine } from "@/types/models/sports";

function makeTeam(overrides: Partial<NflTeamLine> = {}): NflTeamLine {
  return {
    abbreviation: "KC",
    name: "Chiefs",
    displayName: "Kansas City Chiefs",
    logoUrl: "https://example.com/kc.png",
    record: null,
    score: null,
    winner: null,
    ...overrides,
  };
}

describe("TeamLogo", () => {
  it("renders the logo image with alt text", () => {
    render(<TeamLogo team={makeTeam()} />);
    expect(screen.getByAltText("Kansas City Chiefs logo")).toBeInTheDocument();
  });

  it("falls back to an abbreviation badge on image error", () => {
    render(<TeamLogo team={makeTeam()} />);
    fireEvent.error(screen.getByAltText("Kansas City Chiefs logo"));
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
    expect(screen.getByText("KC")).toBeInTheDocument();
  });

  it("renders only the badge when logoUrl is null", () => {
    render(<TeamLogo team={makeTeam({ logoUrl: null })} />);
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
    expect(screen.getByText("KC")).toBeInTheDocument();
  });
});
