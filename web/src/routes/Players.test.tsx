import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { Route, Routes, useLocation } from "react-router";
import type { PlayerDetail, PlayerListItem, PlayersResponse } from "../api/players";
import { renderWithProviders } from "../test/render";
import { stubAPI } from "../test/stubAPI";
import Player from "./Player";
import Players from "./Players";

afterEach(() => vi.unstubAllGlobals());

const crows = { name: "Ink Crows", short: "IC", logoSlug: null, slug: "ink-crows", division: "Division 1", divisionNo: 1 };
const bears = { name: "Battle Bears", short: "BB", logoSlug: null, slug: "battle-bears", division: "Division 2", divisionNo: 2 };

function listed(name: string, team: typeof crows, extra: Partial<PlayerListItem> = {}): PlayerListItem {
  return {
    slug: name.toLowerCase().replace(/\s+/g, "-"),
    name,
    role: null,
    imageUrl: null,
    team,
    nickname: null,
    rosterRole: "player",
    ...extra,
  };
}

const index: PlayersResponse = {
  season: 2,
  players: [
    listed("Zoe Weiß", crows, { rosterRole: "captain" }),
    listed("Anna Alt", bears, { nickname: "Inkwizard" }),
    listed("Bo Berg", crows),
  ],
  currentSeason: 2,
  seasonOptions: [
    { id: 2, name: "Saison 2", current: true },
    { id: 1, name: "Saison 1", current: false },
  ],
  generatedAt: 0,
};

function Search() {
  return <span data-testid="search">{useLocation().search}</span>;
}

test("lists players by name and filters by search and team", async () => {
  stubAPI({ "/api/players/index": index });
  const user = userEvent.setup();
  renderWithProviders(
    <>
      <Players />
      <Search />
    </>,
    { route: "/players" },
  );
  const links = await screen.findAllByRole("link");
  expect(links.map((l) => l.getAttribute("href"))).toEqual(["/player/anna-alt", "/player/bo-berg", "/player/zoe-weiß"]);
  expect(screen.getByText("3 Personen")).toBeInTheDocument();
  expect(links[2]).toHaveTextContent("Captain");
  expect(links[0]).toHaveTextContent("Battle Bears");

  // Case and accents don't matter, and every word has to match.
  await user.type(screen.getByRole("searchbox", { name: "Suche" }), "zoe weiss");
  expect(screen.getAllByRole("link")).toHaveLength(1);
  expect(screen.getByTestId("search")).toHaveTextContent("q=zoe+weiss");
  await user.clear(screen.getByRole("searchbox"));
  await user.type(screen.getByRole("searchbox"), "inkwiz");
  expect(screen.getByRole("link")).toHaveAttribute("href", "/player/anna-alt");
  await user.clear(screen.getByRole("searchbox"));
  await user.type(screen.getByRole("searchbox"), "crows");
  expect(screen.getAllByRole("link")).toHaveLength(2);

  await user.type(screen.getByRole("searchbox"), " niemand");
  expect(screen.getByText("Niemand passt zu dieser Suche.")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Suche zurücksetzen" }));
  expect(screen.getAllByRole("link")).toHaveLength(3);
});

test("keeps the team filter in the URL", async () => {
  stubAPI({ "/api/players/index?season=1": { ...index, season: 1 } });
  renderWithProviders(<Players />, { route: "/players?saison=1&team=battle-bears" });
  expect(await screen.findByRole("link")).toHaveAttribute("href", "/player/anna-alt");
  expect(screen.getByText("1 Person")).toBeInTheDocument();
});

function detail(extra: Partial<PlayerDetail> = {}): PlayerDetail {
  return {
    slug: "anna-alt",
    playedDecks: [],
    player: { name: "Anna Alt", nickname: "Inkwizard", discord: null, imageUrl: null, role: null },
    currentTeam: crows,
    teamHistory: [
      { season: 2, team: crows, role: null, isCurrent: true, seasonName: "Saison 2", rosterRole: "captain" },
      { season: 1, team: bears, role: null, isCurrent: false, seasonName: "Saison 1", rosterRole: "player" },
    ],
    stats: { appearances: 3, gamesPlayed: 5, gamesWon: 3, gamesLost: 1, winRate: 0.6, overtimeAppearances: 1, gamesDrawn: 1 },
    inkPlay: [{ ink: "amber_steel", count: 3, wins: 3, losses: 1, draws: 1, label: "Amber / Steel", inks: ["Amber", "Steel"], winrate: 60 }],
    recent: [
      {
        matchId: 12,
        date: "2026-10-01T19:30",
        opponent: "Battle Bears",
        tableIndex: 3,
        ink: "amber_steel",
        gamesWon: 1,
        gamesLost: 0,
        hadOvertime: false,
        tableNo: 4,
        isDecider: true,
        gamesDrawn: 0,
        opponentSlug: "battle-bears",
        opponentPlayer: "Bo Berg",
        opponentPlayerSlug: "bo-berg",
        team: "Ink Crows",
        teamSlug: "ink-crows",
        season: 2,
        spieltag: "Finale",
        stageLabel: "Finale",
        scheduledAt: "2026-10-01T17:30:00Z",
      },
      {
        matchId: 11,
        date: "2026-09-20T19:30",
        opponent: "Playing Ducks",
        tableIndex: 1,
        ink: "amber_steel",
        gamesWon: 0,
        gamesLost: 0,
        hadOvertime: true,
        tableNo: 2,
        isDecider: false,
        gamesDrawn: 1,
        opponentSlug: "playing-ducks",
        opponentPlayer: null,
        opponentPlayerSlug: null,
        team: "Ink Crows",
        teamSlug: "ink-crows",
        season: 2,
        spieltag: "3",
        stageLabel: null,
        scheduledAt: "2026-09-20T17:30:00Z",
      },
    ],
    generatedAt: 0,
    ...extra,
  };
}

function renderPlayer(path: string) {
  return renderWithProviders(
    <Routes>
      <Route path="/player/:slug" element={<Player />} />
    </Routes>,
    { route: path },
  );
}

test("shows a player's team, record, inks and tables", async () => {
  stubAPI({ "/api/player/anna-alt": detail() });
  renderPlayer("/player/anna-alt");
  expect(await screen.findByRole("heading", { level: 1, name: "Anna Alt" })).toBeInTheDocument();
  expect(document.title).toBe("Anna Alt · Inkwell");
  expect(screen.getByText("„Inkwizard“")).toBeInTheDocument();
  expect(screen.getAllByRole("link", { name: "Ink Crows" })[0]).toHaveAttribute("href", "/team/ink-crows");
  // In the header and in the team history.
  expect(screen.getAllByText("Captain")).toHaveLength(2);
  const stats = screen.getByText("Tische mit OT").closest("dl")!;
  expect(stats).toHaveTextContent("3–1–1");
  expect(stats).toHaveTextContent("60 %");

  const tables = within(screen.getAllByRole("list")[0]).getAllByRole("listitem");
  expect(tables[0]).toHaveTextContent("Finale");
  expect(tables[0]).toHaveTextContent("Decider 1");
  expect(within(tables[0]).getByRole("link", { name: "Bo Berg" })).toHaveAttribute("href", "/player/bo-berg");
  expect(tables[1]).toHaveTextContent("Spieltag 3");
  expect(tables[1]).toHaveTextContent("nicht angetreten");
  expect(tables[1]).toHaveTextContent("+1 Remis");
  expect(tables[1]).toHaveTextContent("OT");
  expect(within(tables[0]).getByRole("link", { name: "Battle Bears" })).toHaveAttribute("href", "/team/battle-bears");
});

test("a player without a current team says so", async () => {
  stubAPI({ "/api/player/anna-alt": detail({ currentTeam: null, teamHistory: [], recent: [], inkPlay: [] }) });
  renderPlayer("/player/anna-alt");
  expect(await screen.findByText("In der aktuellen Saison in keinem Kader.")).toBeInTheDocument();
  expect(screen.getByText("Noch keine Tische gespielt.")).toBeInTheDocument();
  expect(screen.getByText("Noch keine Inks gespielt.")).toBeInTheDocument();
});

test("says so for a player that doesn't exist", async () => {
  stubAPI({});
  renderPlayer("/player/gibt-es-nicht");
  expect(await screen.findByRole("heading", { level: 1, name: "Dieses Spielerprofil gibt es nicht." })).toBeInTheDocument();
});

test("a photo shows where the player agreed, and a team's logo where it has one", async () => {
  stubAPI({
    "/api/players/index": {
      ...index,
      players: [listed("Anna Alt", bears, { imageUrl: "/media/players/anna-alt?v=f00" }), listed("Bo Berg", crows)],
    },
    "/api/public/logos": { teams: { "ink-crows": "c0ffee" }, scales: { "ink-crows": 0.8 } },
  });
  renderWithProviders(<Players />, { route: "/players" });
  const anna = await screen.findByRole("link", { name: /Anna Alt/ });
  expect(anna.querySelector("img")).toHaveAttribute("src", "/media/players/anna-alt?v=f00");
  const bo = screen.getByRole("link", { name: /Bo Berg/ });
  await vi.waitFor(() => expect(bo.querySelector("img")).toHaveAttribute("src", "/media/teams/ink-crows?v=c0ffee"));
  expect(bo.querySelector("img")).toHaveStyle({ transform: "scale(0.8)" });
  // Battle Bears has no logo, Bo no photo: crest and monogram.
  expect(anna.querySelectorAll("img")).toHaveLength(1);
  expect(bo.querySelectorAll("img")).toHaveLength(1);
});

test("someone without a team is told who takes their photo down", async () => {
  const imageUrl = "/media/players/anna-alt?v=f00";
  const player = { ...detail().player, imageUrl };
  stubAPI({ "/api/player/anna-alt": detail({ player, currentTeam: null }) });
  const { unmount } = renderPlayer("/player/anna-alt");
  expect(await screen.findByText(/das Foto soll weg/)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Schreib der Ligaleitung/ })).toHaveAttribute("href", "/mitmachen");
  unmount();
  stubAPI({ "/api/player/anna-alt": detail({ player }) });
  renderPlayer("/player/anna-alt");
  expect(await screen.findByRole("heading", { name: "Anna Alt" })).toBeInTheDocument();
  expect(screen.queryByText(/das Foto soll weg/)).not.toBeInTheDocument();
});
