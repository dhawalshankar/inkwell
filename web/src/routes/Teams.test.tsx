import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { Route, Routes } from "react-router";
import type { TeamDetail, TeamListItem, TeamMatch } from "../api/teams";
import { renderWithProviders } from "../test/render";
import { stubAPI } from "../test/stubAPI";
import Team from "./Team";
import Teamuebersicht from "./Teamuebersicht";

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

function listed(name: string, slug: string, divisionNo: number | null, extra: Partial<TeamListItem> = {}): TeamListItem {
  return {
    id: 1,
    name,
    short: null,
    division: divisionNo === null ? "Archiv" : `Division ${divisionNo}`,
    logoSlug: null,
    logoScale: 1,
    active: 1,
    sortOrder: 0,
    slug,
    divisionNo,
    isQualifier: false,
    founded: null,
    players: 6,
    ...extra,
  };
}

test("lists the season's teams by division, then the archive", async () => {
  stubAPI({
    "/api/teams": [
      listed("Ink Crows", "ink-crows", 1, { short: "IC", founded: "2023" }),
      listed("Battle Bears", "battle-bears", 2),
      listed("Old Owls", "old-owls", null, { active: 0, players: 0 }),
    ],
  });
  renderWithProviders(<Teamuebersicht />);
  const d1 = await screen.findByRole("region", { name: "Division 1" });
  expect(within(d1).getByRole("link", { name: /Ink Crows/ })).toHaveAttribute("href", "/team/ink-crows");
  expect(d1).toHaveTextContent("IC");
  expect(d1).toHaveTextContent("6 Spieler");
  expect(d1).toHaveTextContent("seit 2023");
  expect(screen.getByRole("region", { name: "Division 2" })).toHaveTextContent("Battle Bears");
  const archive = screen.getByRole("region", { name: "Archiv" });
  expect(archive).toHaveTextContent("Old Owls");
  expect(archive).toHaveTextContent("inaktiv");
  expect(archive).not.toHaveTextContent("Spieler");
  expect(document.title).toBe("Teams · Inkwell");
});

function match(id: number, extra: Partial<TeamMatch>): TeamMatch {
  return {
    id,
    opponent: "Battle Bears",
    opponentSlug: "battle-bears",
    opponentLogo: null,
    matchDate: "2026-10-01T19:30",
    spieltag: "1",
    streamUrl: null,
    season: 2,
    stage: "regular",
    stageLabel: null,
    status: "finished",
    scheduledAt: "2026-10-01T17:30:00Z",
    isLive: false,
    vodUrl: null,
    home: true,
    awarded: false,
    deciders: 0,
    overtime: 0,
    ...extra,
  };
}

const record = { played: 2, wins: 1, draws: 1, losses: 0, points: 4, gameWins: 7, gameLosses: 5 };

function detail(extra: Partial<TeamDetail> = {}): TeamDetail {
  return {
    team: { name: "Ink Crows", short: "IC", division: "Division 1", logoSlug: null, slug: "ink-crows", divisionNo: 1 },
    season: 2,
    rank: 3,
    record,
    socials: { homepage: null, instagram: null, twitch: null, youtube: null, twitter: null },
    manager: null,
    captain: { name: "Anna Alt", imageUrl: null, slug: "anna-alt" },
    players: [
      { slug: "anna-alt", name: "Anna Alt", role: null, imageUrl: null, nickname: "Inkwizard", rosterRole: "captain", stats: { games: 8, winRate: 0.625, elo: 1024 } },
      { slug: "bo-berg", name: "Bo Berg", role: null, imageUrl: null, nickname: null, rosterRole: "player", stats: { games: 1, winRate: 1, elo: null } },
      { slug: "cem-cay", name: "Cem Cay", role: null, imageUrl: null, nickname: null, rosterRole: "sub", stats: null },
    ],
    played: [
      match(12, { ownScore: 3, oppScore: 3, result: "D", overtime: 1, spieltag: "2", home: false }),
      match(11, { ownScore: 4, oppScore: 2, result: "W", opponent: "Playing Ducks", opponentSlug: "playing-ducks" }),
      match(3, { ownScore: 1, oppScore: 5, result: "L", season: 1 }),
    ],
    upcoming: [match(13, { status: "scheduled", spieltag: "3", scheduledAt: null, matchDate: null })],
    inkPreferences: [
      { combo: "amber_steel", label: "Amber / Steel", decks: 4, games: 8, wins: 6, winrate: 75, losses: 2, draws: 0, inks: ["Amber", "Steel"] },
    ],
    generatedAt: 0,
    seasonName: "Saison 2",
    rosterSeasonName: "Saison 2",
    active: true,
    founded: "2023",
    discord: "https://discord.example/crows",
    history: [
      { season: 2, seasonName: "Saison 2", current: true, division: "Division 1", divisionNo: 1, isQualifier: false, rank: 3, teams: 10, record },
      { season: 1, seasonName: "Saison 1", current: false, division: "Division 2", divisionNo: 2, isQualifier: false, rank: 1, teams: 10, record },
    ],
    positions: [
      { matchday: 1, rank: 5 },
      { matchday: 3, rank: 3 },
    ],
    ...extra,
  };
}

function renderTeam(path: string) {
  return renderWithProviders(
    <Routes>
      <Route path="/team/:slug" element={<Team />} />
    </Routes>,
    { route: path },
  );
}

test("a duel level on tables counts as decided, one awaiting its ruling as open", async () => {
  stubAPI({
    "/api/public/team/ink-crows": detail({
      played: [
        match(21, { ownScore: 2, oppScore: 2, result: "W", decidedBy: "games" }),
        match(20, { ownScore: 2, oppScore: 2, result: undefined, decidedBy: "pending_ruling", opponent: "Playing Ducks", opponentSlug: "playing-ducks" }),
      ],
    }),
  });
  renderTeam("/team/ink-crows");
  const won = await screen.findByRole("link", { name: /2:2, nach Spielen$/ });
  expect(within(won).getByTitle("Sieg")).toBeInTheDocument();
  const open = screen.getByRole("link", { name: /Playing Ducks, 2:2, Entscheidung offen$/ });
  expect(open).toHaveTextContent("2:2");
  expect(within(open).queryByTitle(/Sieg|Unentschieden|Niederlage|Remis/)).not.toBeInTheDocument();
});

test("names the roster's season when the rank is from another one", async () => {
  stubAPI({ "/api/public/team/ink-crows": detail({ rosterSeasonName: "Saison 3" }) });
  renderTeam("/team/ink-crows");
  expect(await screen.findByRole("heading", { name: "Kader Saison 3" })).toBeInTheDocument();
  expect(screen.getByRole("region", { name: "Saison 2" })).toHaveTextContent("3. von 10");
});

test("shows a team's season, roster, inks, matches and history", async () => {
  stubAPI({ "/api/public/team/ink-crows": detail() });
  renderTeam("/team/ink-crows");
  expect(await screen.findByRole("heading", { level: 1, name: "Ink Crows" })).toBeInTheDocument();
  expect(document.title).toBe("Ink Crows · Inkwell");
  expect(screen.getByText("Gegründet 2023")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Discord/ })).toHaveAttribute("href", "https://discord.example/crows");

  const stats = screen.getByRole("region", { name: "Saison 2" });
  expect(stats).toHaveTextContent("3. von 10");
  expect(stats).toHaveTextContent("1–1–0");
  expect(stats).toHaveTextContent("7:5");

  const captain = screen.getByRole("link", { name: /Anna Alt/ });
  expect(captain).toHaveAttribute("href", "/player/anna-alt");
  expect(captain).toHaveTextContent("Captain");
  expect(captain).toHaveTextContent("„Inkwizard“");
  expect(screen.getByRole("link", { name: /Cem Cay/ })).toHaveTextContent("Ersatz");
  expect(screen.getByRole("meter", { name: "Siegquote Bernstein · Stahl" })).toHaveAttribute("aria-valuenow", "75");

  const draw = screen.getByRole("link", { name: "Spieltag 2, gegen Battle Bears, 3:3" });
  expect(draw).toHaveAttribute("href", "/match/12");
  expect(draw).toHaveTextContent("Auswärts");
  expect(draw).toHaveTextContent("OT");
  expect(within(draw).getByTitle("Remis")).toHaveTextContent("R");
  // Results come per season once there are several.
  expect(screen.getByRole("region", { name: "Ergebnisse Saison 1" })).toHaveTextContent("1:5");
  const next = screen.getByRole("link", { name: "Spieltag 3, gegen Battle Bears" });
  expect(next).toHaveTextContent("Termin offen");
  expect(next).toHaveTextContent("Geplant");

  const history = screen.getByRole("region", { name: "Saisons" });
  expect(within(history).getByRole("link", { name: "Saison 1" })).toHaveAttribute("href", "/tabelle?saison=1&division=2");
  expect(within(history).getByRole("link", { name: "Saison 2" })).toHaveAttribute("href", "/tabelle");
});

test("roster cards show games, win rate and rating once a player has played", async () => {
  stubAPI({ "/api/public/team/ink-crows": detail() });
  renderTeam("/team/ink-crows");
  expect(await screen.findByRole("link", { name: /Anna Alt/ })).toHaveTextContent(/8 Games · 63\s% Siege\s*ELO 1024/);
  const bo = screen.getByRole("link", { name: /Bo Berg/ });
  expect(bo).toHaveTextContent(/1 Game · 100\s% Siege$/);
  expect(screen.getByRole("link", { name: /Cem Cay/ })).not.toHaveTextContent("Game");
});

test("charts the position over the season, with a table view", async () => {
  stubAPI({ "/api/public/team/ink-crows": detail() });
  renderTeam("/team/ink-crows");
  const chart = await screen.findByRole("list", { name: "Platz nach jedem Spieltag" });
  // Matchday 2 has no result yet, so it has a column but no point.
  expect(within(chart).getAllByRole("button").map((b) => b.getAttribute("aria-label"))).toEqual(["Spieltag 1: Platz 5", "Spieltag 3: Platz 3"]);
  await userEvent.click(screen.getByRole("button", { name: "Als Tabelle" }));
  expect(screen.queryByRole("list", { name: "Platz nach jedem Spieltag" })).not.toBeInTheDocument();
  expect(screen.getByRole("row", { name: "Spieltag 3 3" })).toBeInTheDocument();
});

test("one matchday makes no chart", async () => {
  stubAPI({ "/api/public/team/ink-crows": detail({ positions: [{ matchday: 1, rank: 5 }] }) });
  renderTeam("/team/ink-crows");
  await screen.findByRole("heading", { level: 1, name: "Ink Crows" });
  expect(screen.queryByRole("heading", { name: "Platzierung im Saisonverlauf" })).not.toBeInTheDocument();
});

test("a visitor can mark the team as theirs", async () => {
  stubAPI({ "/api/public/team/ink-crows": detail() });
  renderTeam("/team/ink-crows");
  const follow = await screen.findByRole("button", { name: "Als mein Team merken" });
  expect(follow).toHaveAttribute("aria-pressed", "false");
  await userEvent.click(follow);
  expect(screen.getByRole("button", { name: "Mein Team" })).toHaveAttribute("aria-pressed", "true");
  expect(localStorage.getItem("inkwell.myTeam")).toBe("ink-crows");
});

test("an archived team says it isn't playing", async () => {
  stubAPI({
    "/api/public/team/ink-crows": detail({
      team: { name: "Ink Crows", short: null, division: "Archiv", logoSlug: null, slug: "ink-crows", divisionNo: null },
      upcoming: [],
      discord: "javascript:alert(1)",
    }),
  });
  renderTeam("/team/ink-crows");
  expect(await screen.findByText("Spielt in der aktuellen Saison nicht mit.")).toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Nächste Matches" })).not.toBeInTheDocument();
  expect(screen.queryByRole("link", { name: /Discord/ })).not.toBeInTheDocument();
});

test("says so for a team that doesn't exist", async () => {
  stubAPI({});
  renderTeam("/team/gibt-es-nicht");
  expect(await screen.findByRole("heading", { level: 1, name: "Dieses Team gibt es nicht." })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Alle Teams" })).toHaveAttribute("href", "/teamuebersicht");
});

test("shows the team's own links next to Discord", async () => {
  stubAPI({
    "/api/public/team/ink-crows": detail({
      socials: { homepage: "https://crows.example", instagram: null, twitch: "https://twitch.example/crows", youtube: null, twitter: "https://x.example/crows" },
    }),
  });
  renderTeam("/team/ink-crows");
  expect(await screen.findByRole("link", { name: /Website/ })).toHaveAttribute("href", "https://crows.example");
  expect(screen.getByRole("link", { name: /Twitch/ })).toHaveAttribute("href", "https://twitch.example/crows");
  expect(screen.getByRole("link", { name: /^X/ })).toHaveAttribute("href", "https://x.example/crows");
  expect(screen.queryByRole("link", { name: /Instagram/ })).not.toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Discord/ })).toBeInTheDocument();
});
