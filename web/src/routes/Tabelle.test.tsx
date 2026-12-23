import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import type { BracketMatch, PostseasonResponse, TeamEntry } from "../api/postseason";
import type { TableResponse, TableRow } from "../api/table";
import { renderWithProviders } from "../test/render";
import Tabelle from "./Tabelle";

afterEach(() => vi.unstubAllGlobals());

const seasons = [
  { id: 2, name: "Saison 2", current: true },
  { id: 1, name: "Saison 1", current: false },
];

function row(rank: number, team: string, extra: Partial<TableRow> = {}): TableRow {
  return {
    team,
    slug: team.toLowerCase().replace(/\s+/g, "-"),
    played: 4,
    wins: 2,
    draws: 1,
    losses: 1,
    gameWins: 14,
    gameLosses: 10,
    points: 7,
    rank,
    logoSlug: null,
    form: ["W", "D", "L", "W"],
    playoffs: false,
    move: "",
    pointDeduction: 0,
    ...extra,
  };
}

function table(division: number, rows: TableRow[], season = 2): TableResponse {
  return {
    division: `Division ${division}`,
    divisionNo: division,
    rows,
    season,
    currentSeason: 2,
    seasons: [2, 1],
    seasonOptions: seasons,
    divisions: [1, 2],
    generatedAt: 0,
    format: "legacy",
    progress: { matchday: 4, matchdays: 9, played: 5, matches: 5 },
  };
}

const entry = (r: TableRow): TeamEntry => ({ rank: r.rank, team: r.team, slug: r.slug, points: r.points, logoSlug: null });

const div1 = [
  row(1, "Ink Crows", { playoffs: true }),
  row(2, "Battle Bears", { playoffs: true }),
  row(3, "Playing Ducks", { playoffs: true }),
  row(4, "Lore Owls", { playoffs: true }),
  row(5, "Glimmer Gang", { move: "relegation" }),
  row(6, "Night Moths", { move: "down" }),
];
const div2 = [row(1, "Ember Foxes", { move: "up" }), row(2, "Steel Hearts", { move: "relegation" }), row(3, "Last Lamps", { move: "out" })];

function postseason(extra: Partial<PostseasonResponse> = {}): PostseasonResponse {
  return {
    season: 2,
    divisions: [
      { division: "Division 1", divisionNo: 1, top4: div1.slice(0, 4).map(entry), semi1: null, semi2: null, final: null, third: null, hasPlayoffs: false },
    ],
    relegation: [],
    relegationPreview: {
      plan: {
        directMoves: 1,
        expansion: false,
        down: [entry(div1[5])],
        up: [entry(div2[0])],
        out: [entry(div2[2])],
        relegationUpper: entry(div1[4]),
        relegationLower: entry(div2[1]),
        qualifierRelegation: entry(div2[1]),
      },
    },
    generatedAt: 0,
    format: "legacy",
    ...extra,
  };
}

function stubAPI(routes: Record<string, unknown>, status = 200) {
  const fetch = vi.fn(async (url: string) => {
    const body = routes[url];
    if (body === undefined) return Response.json({ error: { code: "not_found", message: `no stub for ${url}` } }, { status: 404 });
    return Response.json(body, { status });
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

test("renders a division's standings with zones and form", async () => {
  stubAPI({ "/api/table/1": table(1, div1), "/api/public/postseason": postseason() });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  const standings = await screen.findByRole("region", { name: "Division 1" });
  const crows = within(standings).getByText("Ink Crows").closest("tr")!;
  expect(within(crows).getByText("14:10")).toBeInTheDocument();
  expect(within(crows).getByText("+4")).toBeInTheDocument();
  expect(within(crows).getByText("Playoffs:")).toBeInTheDocument();
  expect(within(crows).getByRole("img", { name: "Letzte Spiele: Sieg, Remis, Niederlage, Sieg" })).toBeInTheDocument();
  for (const zone of ["Playoffs", "Relegation", "Abstieg"]) {
    expect(within(standings).getByText(zone, { selector: "span" })).toBeInTheDocument();
  }
  expect(screen.getByRole("tab", { name: "Division 1", selected: true })).toBeInTheDocument();
  expect(screen.getByRole("combobox", { name: "Saison" })).toHaveTextContent("Saison 2");
});

test("says how far the matchday has got", async () => {
  const at = async (extra: Partial<TableResponse>) => {
    stubAPI({ "/api/table/1": { ...table(1, div1), ...extra }, "/api/public/postseason": postseason() });
    const { unmount } = renderWithProviders(<Tabelle />, { route: "/tabelle" });
    const text = (await screen.findByRole("region", { name: "Division 1" })).textContent;
    unmount();
    return text;
  };
  const running = { matchday: 4, matchdays: 11, played: 3, matches: 6 };
  expect(await at({})).toContain("Nach Spieltag 4 von 9");
  expect(await at({ progress: running })).toContain("Spieltag 4 von 11: 3 von 6 Matches gespielt");
  expect(await at({ progress: running, format: "dach2027" })).toContain("3 von 6 Duellen gespielt");
  expect(await at({ progress: null })).not.toContain("Spieltag");
});

test("passes a dach2027 table's no-show policy to the standings", async () => {
  const foxes = row(2, "Sly Foxes", { played: 1, wins: 0, draws: 0, losses: 1, points: 0, form: ["L"], noShows: 1, matchWins: 0, matchDraws: 0, matchLosses: 4, matchDiff: -4, gameDiff: -8, unresolved: false });
  const crows = row(1, "Ink Crows", { played: 1, wins: 1, draws: 0, losses: 0, points: 3, form: ["W"], noShows: 0, matchWins: 4, matchDraws: 0, matchLosses: 0, matchDiff: 4, gameDiff: 8, unresolved: false });
  stubAPI({
    "/api/table/1": { ...table(1, [crows, foxes]), format: "dach2027", held: [], policy: { noShow: { matches: 4, games: 8, provisional: true } } },
    "/api/public/postseason": postseason(),
  });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  const standings = await screen.findByRole("region", { name: "Division 1" });
  expect(within(standings).getByText("Sly Foxes: einmal nicht angetreten, jeweils als 0:4 Matches und 0:8 Games gewertet.")).toBeInTheDocument();
  expect(within(standings).getByText(/^Vorläufig:/)).toBeInTheDocument();
  expect(within(within(standings).getByText("Ink Crows").closest("tr")!).getByText("4–0–0")).toBeInTheDocument();
});

test("switches divisions through the tabs and keeps it in the URL", async () => {
  const fetch = stubAPI({
    "/api/table/1": table(1, div1),
    "/api/table/2": table(2, div2),
    "/api/public/postseason": postseason(),
  });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  await screen.findByRole("region", { name: "Division 1" });
  await userEvent.click(screen.getByRole("tab", { name: "Division 2" }));
  expect(await screen.findByRole("region", { name: "Division 2" })).toHaveTextContent("Ember Foxes");
  expect(fetch).toHaveBeenCalledWith("/api/table/2", expect.anything());
});

test("loads the season and division from the URL", async () => {
  const fetch = stubAPI({ "/api/table/2?season=1": table(2, div2, 1), "/api/public/postseason?season=1": postseason({ season: 1, divisions: [] }) });
  renderWithProviders(<Tabelle />, { route: "/tabelle?saison=1&division=2" });
  expect(await screen.findByRole("region", { name: "Division 2" })).toHaveTextContent("Steel Hearts");
  expect(screen.getByRole("combobox", { name: "Saison" })).toHaveTextContent("Saison 1");
  expect(fetch).toHaveBeenCalledWith("/api/public/postseason?season=1", expect.anything());
});

test("projects the bracket and the relegation from the running table", async () => {
  stubAPI({ "/api/table/1": table(1, div1), "/api/public/postseason": postseason() });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  const semi1 = await screen.findByRole("region", { name: "Halbfinale 1" });
  expect(semi1).toHaveTextContent("Ink Crows");
  expect(semi1).toHaveTextContent("Lore Owls");
  expect(screen.getByRole("region", { name: "Halbfinale 2" })).toHaveTextContent(/Battle Bears.*Playing Ducks/);
  expect(screen.getByRole("region", { name: "Finale" })).toHaveTextContent(/Sieger Halbfinale 1.*Sieger Halbfinale 2/);

  const boundary = screen.getByRole("region", { name: "Division 1 und 2" });
  expect(boundary).toHaveTextContent(/Direkter Abstieg.*Night Moths/);
  expect(boundary).toHaveTextContent(/Relegation.*Glimmer Gang.*gegen.*Steel Hearts/);
  expect(screen.getByRole("region", { name: "Division 2 und Qualifikation" })).toHaveTextContent(/Team aus der Qualifikation.*Scheidet aus.*Last Lamps/);
  expect(screen.getAllByText("Stand jetzt")).toHaveLength(2);
  expect(screen.getByRole("region", { name: "Spiel um Platz 3" })).toHaveTextContent(/Verlierer Halbfinale 1.*Verlierer Halbfinale 2/);
});

test("before the league grows nobody goes down directly", async () => {
  const data = postseason();
  const plan = { ...data.relegationPreview!.plan, expansion: true, down: [], out: [] };
  stubAPI({ "/api/table/1": table(1, div1), "/api/public/postseason": { ...data, relegationPreview: { plan } } });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  expect(await screen.findByText(/keines steigt direkt ab/)).toBeInTheDocument();
  expect(screen.getByRole("region", { name: "Division 1 und 2" })).toHaveTextContent(/Direkter Abstieg—/);
  expect(screen.getByRole("region", { name: "Division 2 und Qualifikation" })).toHaveTextContent(/Scheidet aus—/);
});

test("a Season 4 table and its relegation speak of Liga 1 and Liga 2", async () => {
  stubAPI({ "/api/table/1": { ...table(1, div1), division: "Liga 1", format: "dach2027" }, "/api/public/postseason": postseason({ format: "dach2027" }) });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  await screen.findByRole("region", { name: "Liga 1" });
  expect(within(screen.getByRole("tablist", { name: "Ligen" })).getAllByRole("tab").map((tab) => tab.textContent)).toEqual(["Liga 1", "Liga 2"]);
  expect(await screen.findByRole("region", { name: "Liga 1 und 2" })).toBeInTheDocument();
  expect(screen.getByRole("region", { name: "Liga 2 und Qualifikation" })).toBeInTheDocument();
  expect(document.body).not.toHaveTextContent("Division ");
});

test("a Season 4 bracket has no third-place match", async () => {
  stubAPI({ "/api/table/1": table(1, div1), "/api/public/postseason": postseason({ format: "dach2027" }) });
  renderWithProviders(<Tabelle />, { route: "/tabelle" });
  expect(await screen.findByRole("region", { name: "Finale" })).toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Spiel um Platz 3" })).not.toBeInTheDocument();
  expect(screen.getByText("Der Meister erhält den Wanderpokal.")).toBeInTheDocument();
  expect(screen.getByText("Je zwei Teams steigen direkt auf und ab. Platz 10 spielt Relegation.")).toBeInTheDocument();
});

test("shows a finished postseason's results", async () => {
  const match = (stage: string, a: TableRow, b: TableRow, scoreA: number, scoreB: number, deciders = 0): BracketMatch => ({
    id: scoreA * 10 + scoreB,
    stage,
    teamA: a.team,
    teamB: b.team,
    slugA: a.slug,
    slugB: b.slug,
    logoA: null,
    logoB: null,
    winner: scoreA > scoreB ? a.team : b.team,
    published: true,
    hasResult: true,
    matchDate: "2026-01-31T19:30:00",
    scheduledAt: "2026-01-31T18:30:00Z",
    streamUrl: null,
    isLive: false,
    scoreA,
    scoreB,
    deciders,
  });
  const [c, b, d, o] = div1;
  stubAPI({
    "/api/table/1?season=1": table(1, div1, 1),
    "/api/public/postseason?season=1": postseason({
      season: 1,
      divisions: [
        {
          division: "Division 1",
          divisionNo: 1,
          top4: div1.slice(0, 4).map(entry),
          semi1: match("semi1", c, o, 4, 2),
          semi2: { ...match("semi2", b, d, 2, 2), winner: d.team, decidedBy: "captain", deciders: 1 },
          final: match("final", c, d, 3, 4, 1),
          third: match("third", o, b, 3, 3),
          hasPlayoffs: true,
        },
      ],
      relegation: [
        {
          id: 99,
          type: "div1_relegation",
          teamA: "Glimmer Gang",
          teamB: "Steel Hearts",
          slugA: "glimmer-gang",
          slugB: "steel-hearts",
          logoA: null,
          logoB: null,
          winner: "B",
          winnerTeam: "Steel Hearts",
          scheduledAt: 1769971800000,
          resolvedAt: null,
          notes: null,
          scoreA: 2,
          scoreB: 2,
          decidedBy: "ruling",
          isLive: false,
        },
      ],
    }),
  });
  renderWithProviders(<Tabelle />, { route: "/tabelle?saison=1" });
  const final = await screen.findByRole("region", { name: "Finale" });
  expect(final).toHaveTextContent("mit Decider");
  expect(within(final).getByText("Playing Ducks").parentElement).toHaveClass("font-semibold");
  expect(screen.queryByText("Stand jetzt")).not.toBeInTheDocument();
  expect(screen.getByRole("region", { name: "Division 1 und 2" })).toHaveTextContent("Ligaentscheid · Steel Hearts spielt in Division 1");
  const semi = screen.getByRole("region", { name: "Halbfinale 2" });
  expect(semi).toHaveTextContent("Kapitäns-Bo1");
  expect(within(semi).getByText(d.team).parentElement).toHaveClass("font-semibold");
});

test("says so when there is no season yet", async () => {
  stubAPI({
    "/api/table/1": { ...table(1, []), season: null, currentSeason: null, seasons: [], seasonOptions: [], divisions: [] },
    "/api/public/postseason": { season: null, divisions: [], relegation: [], relegationPreview: null, generatedAt: 0 },
  });
  renderWithProviders(<Tabelle />);
  expect(await screen.findByText("Noch keine Saison angelegt.")).toBeInTheDocument();
});

test("tells an empty season apart from no season", async () => {
  stubAPI({
    "/api/table/1": { ...table(1, []), divisions: [], seasonOptions: [seasons[0]] },
    "/api/public/postseason": { season: 2, divisions: [], relegation: [], relegationPreview: null, generatedAt: 0 },
  });
  renderWithProviders(<Tabelle />);
  expect(await screen.findByText("Noch keine Teams in dieser Saison.")).toBeInTheDocument();
  expect(screen.getByText("Saison 2")).toBeInTheDocument();
});

test("shows the server's error and offers a retry", async () => {
  stubAPI({ "/api/table/1": { error: { code: "internal", message: "Interner Fehler" } }, "/api/public/postseason": {} }, 500);
  renderWithProviders(<Tabelle />);
  expect(await screen.findByRole("alert")).toHaveTextContent("Interner Fehler");
  expect(screen.getByRole("button", { name: "Erneut versuchen" })).toBeInTheDocument();
});

test("falls back to Division 1 when the season lacks the linked division", async () => {
  stubAPI({ "/api/table/1": table(1, div1), "/api/public/postseason": postseason() });
  renderWithProviders(<Tabelle />, { route: "/tabelle?division=3" });
  expect(await screen.findByRole("region", { name: "Division 1" })).toHaveTextContent("Ink Crows");
});
