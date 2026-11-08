import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import type { TableRow } from "../api/table";
import { renderWithProviders } from "../test/render";
import { stubAPI } from "../test/stubAPI";
import { StandingsTable } from "./StandingsTable";

afterEach(() => vi.unstubAllGlobals());

const row = (rank: number, team: string, points: number, pointDeduction = 0): TableRow => ({
  team,
  slug: team.toLowerCase().replace(/\s+/g, "-"),
  played: 3,
  wins: 1,
  draws: 1,
  losses: 1,
  gameWins: 9,
  gameLosses: 9,
  points,
  rank,
  logoSlug: null,
  form: [],
  playoffs: false,
  move: "",
  pointDeduction,
});

test("a deduction is marked at the points and explained below the table, without a reason", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(<StandingsTable rows={[row(1, "Ink Crows", 4), row(2, "Battle Bears", 1, 3)]} />);
  const bears = screen.getByText("Battle Bears").closest("tr")!;
  expect(within(bears).getByTitle("inkl. 3 Punkte Abzug")).toHaveTextContent(/^1−3/);
  expect(within(bears).getByText("(inkl. 3 Punkte Abzug)")).toHaveClass("sr-only");
  expect(screen.getByText("Battle Bears: inkl. 3 Punkte Abzug")).toBeInTheDocument();

  const crows = screen.getByText("Ink Crows").closest("tr")!;
  expect(within(crows).queryByText(/^−\d/)).not.toBeInTheDocument();
  expect(screen.queryByText(/Ink Crows: inkl/)).not.toBeInTheDocument();
});

test("one point is singular", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(<StandingsTable rows={[row(1, "Ink Crows", 2, 1)]} />);
  expect(screen.getByText("Ink Crows: inkl. 1 Punkt Abzug")).toBeInTheDocument();
});
