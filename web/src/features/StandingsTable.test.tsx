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

const dachRow = (rank: number, team: string, points: number, extra: Partial<TableRow> = {}): TableRow => ({
  ...row(rank, team, points),
  played: 1,
  matchWins: 0,
  matchDraws: 0,
  matchLosses: 0,
  matchDiff: 0,
  gameDiff: 0,
  noShows: 0,
  unresolved: false,
  ...extra,
});

test("a dach2027 table shows match and game differences, no-shows, open ties and held results", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(
    <StandingsTable
      format="dach2027"
      policy={{ noShow: { matches: 4, games: 8, provisional: true } }}
      held={[{ matchId: 3, teamA: "battle-bears", teamB: "sly-foxes", reason: "no_show_margin" }]}
      rows={[
        dachRow(1, "Ink Crows", 3, { matchWins: 4, matchDiff: 4, gameWins: 8, gameLosses: 0, gameDiff: 8 }),
        dachRow(2, "Battle Bears", 0, { unresolved: true }),
        dachRow(2, "Sly Foxes", 0, { matchLosses: 4, matchDiff: -4, gameWins: 0, gameLosses: 8, gameDiff: -8, noShows: 1, unresolved: true }),
      ]}
    />,
  );
  expect(screen.getByTitle("Match-Differenz")).toBeInTheDocument();
  expect(screen.getByTitle("Game-Differenz")).toBeInTheDocument();
  const crows = within(screen.getByText("Ink Crows").closest("tr")!);
  expect(screen.getByTitle("Matches: Siege–Remis–Niederlagen")).toBeInTheDocument();
  expect(crows.getByText("4–0–0")).toBeInTheDocument();
  expect(crows.getByText("8:0")).toBeInTheDocument();
  expect(crows.getAllByText("+4")).toHaveLength(1);
  expect(crows.getByText("+8")).toBeInTheDocument();
  expect(crows.queryByTitle(/Gleichstand offen/)).not.toBeInTheDocument();
  const foxes = within(screen.getByText("Sly Foxes").closest("tr")!);
  expect(foxes.getByText("0–0–4")).toBeInTheDocument();
  expect(foxes.getByText("−8")).toBeInTheDocument();
  expect(foxes.getByTitle(/Gleichstand offen/)).toBeInTheDocument();
  expect(screen.getByText(/Sly Foxes: einmal nicht angetreten, jeweils als 0:4 Matches und 0:8 Games/)).toBeInTheDocument();
  expect(screen.getByText(/= Gleichstand nach allen Kriterien/)).toBeInTheDocument();
  expect(screen.getByText(/Ein Ergebnis zählt noch nicht.*Battle Bears – Sly Foxes \(nicht angetreten\)/)).toBeInTheDocument();
  expect(screen.getByText(/^Regelwerk: .*Match-Differenz, dann die Game-Differenz/)).toBeInTheDocument();
  expect(screen.getByText(/^Vorläufig: .*Ligarat noch nicht beschlossen/)).toBeInTheDocument();
  expect(screen.queryByText(/^Regelwerk: .*(vorläufig|Nichtantritt)/i)).not.toBeInTheDocument();
});

test("drawn matches are shown in the matches column", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(
    <StandingsTable
      format="dach2027"
      rows={[
        dachRow(1, "Ink Crows", 3, { wins: 1, matchWins: 2, matchDraws: 1, matchLosses: 1, matchDiff: 1 }),
        dachRow(2, "Battle Bears", 1, { draws: 1, matchDraws: 4 }),
      ]}
    />,
  );
  expect(within(screen.getByText("Ink Crows").closest("tr")!).getByText("2–1–1")).toBeInTheDocument();
  expect(within(screen.getByText("Battle Bears").closest("tr")!).getByText("0–4–0")).toBeInTheDocument();
});

test("the no-show note takes its margin from the API and drops the provisional mark once decided", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(
    <StandingsTable
      format="dach2027"
      policy={{ noShow: { matches: 3, games: 6, provisional: false } }}
      rows={[dachRow(1, "Ink Crows", 3), dachRow(2, "Sly Foxes", 0, { noShows: 2 })]}
    />,
  );
  expect(screen.getByText("Sly Foxes: 2-mal nicht angetreten, jeweils als 0:3 Matches und 0:6 Games gewertet.")).toBeInTheDocument();
  expect(screen.queryByText(/^Vorläufig/)).not.toBeInTheDocument();
});

test("a division nobody has played yet flags no open tie", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(
    <StandingsTable
      format="dach2027"
      policy={{ noShow: { matches: 4, games: 8, provisional: true } }}
      rows={[dachRow(1, "Ink Crows", 0, { played: 0 }), dachRow(1, "Sly Foxes", 0, { played: 0 })]}
    />,
  );
  expect(screen.queryByTitle(/Gleichstand offen/)).not.toBeInTheDocument();
  expect(screen.queryByText(/= Gleichstand/)).not.toBeInTheDocument();
  expect(screen.queryByText(/^Vorläufig/)).not.toBeInTheDocument();
  expect(screen.queryByText(/Playoffs|Abstieg|Relegation/)).not.toBeInTheDocument();
});

test("a legacy table keeps its columns", () => {
  stubAPI({ "/api/public/logos": { teams: {}, scales: {} } });
  renderWithProviders(<StandingsTable rows={[row(1, "Ink Crows", 4)]} />);
  expect(screen.getByTitle("Differenz")).toBeInTheDocument();
  expect(screen.queryByText("Matches")).not.toBeInTheDocument();
  expect(screen.queryByText(/nicht angetreten|^Vorläufig|^Regelwerk:/)).not.toBeInTheDocument();
  expect(screen.queryByTitle("Match-Differenz")).not.toBeInTheDocument();
  expect(screen.getByText(/Game-Differenz, dann der direkte Vergleich/)).toBeInTheDocument();
});
