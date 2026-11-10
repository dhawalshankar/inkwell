import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import type { MatchDetail, MatchTable, TableSide } from "../api/matches";
import { renderWithProviders } from "../test/render";
import { Route, Routes } from "react-router";
import Match from "./Match";

afterEach(() => vi.unstubAllGlobals());

function side(player: string | null, ink: string | null, wins: number): TableSide {
  const inks = ink ? ink.split("_").map((i) => i[0].toUpperCase() + i.slice(1)) : [];
  return {
    player,
    playerSlug: player?.toLowerCase().replace(/\s+/g, "-") ?? null,
    imageUrl: null,
    ink,
    inkLabel: ink ? inks.join(" / ") : null,
    wins,
    nickname: null,
    inks,
  };
}

const tables: MatchTable[] = [
  {
    tisch: 1,
    isDecider: false,
    a: side("Anna Alt", "amber_steel", 2),
    b: side("Bo Berg", "ruby_sapphire", 0),
    games: [
      { gameNumber: 1, winner: "A", overtime: false, onPlay: "A", awarded: false },
      { gameNumber: 2, winner: "A", overtime: false, onPlay: "B", awarded: false },
    ],
    hasResult: true,
  },
  {
    tisch: 2,
    isDecider: false,
    a: side("Cem Cay", "amethyst_emerald", 0),
    b: side("Dana Dorn", "emerald_steel", 0),
    games: [{ gameNumber: 1, winner: "D", overtime: true, onPlay: "B", awarded: false }],
    hasResult: true,
  },
  {
    tisch: 3,
    isDecider: false,
    a: side("Eva Eck", "amber_ruby", 2),
    b: side(null, null, 0),
    games: [
      { gameNumber: 1, winner: "A", overtime: false, onPlay: "A", awarded: true },
      { gameNumber: 2, winner: "A", overtime: false, onPlay: "B", awarded: true },
    ],
    hasResult: true,
  },
  {
    tisch: 4,
    isDecider: true,
    a: side("Anna Alt", "amber_steel", 0),
    b: side("Bo Berg", "ruby_sapphire", 1),
    games: [{ gameNumber: 1, winner: "B", overtime: false, onPlay: "A", awarded: false }],
    hasResult: true,
  },
];

function detail(extra: Partial<MatchDetail> = {}): MatchDetail {
  return {
    mode: "recap",
    id: 7,
    teamA: { name: "Ink Crows", slug: "ink-crows", logoSlug: null },
    teamB: { name: "Battle Bears", slug: "battle-bears", logoSlug: null },
    division: "1",
    divisionLabel: "Division 1",
    spieltag: "Finale",
    matchDate: "2026-01-31T19:30",
    isPlayoff: true,
    scoreA: 4,
    scoreB: 1,
    tables,
    streamUrl: "https://twitch.example/x",
    isLive: false,
    decks: {
      a: [{ slotIndex: 1, playerName: "Anna Alt", deckName: null, inks: ["Amber", "Steel"], cardCount: 60, deckId: 3, playerSlug: "anna-alt", pdfUrl: "/api/public/deck/3/pdf" }],
      b: [],
    },
    generatedAt: 0,
    status: "finished",
    stage: "final",
    stageLabel: "Finale",
    season: 1,
    seasonName: "Saison 1",
    divisionNo: 1,
    matchday: null,
    scheduledAt: "2026-01-31T18:30:00Z",
    vodUrl: "https://vod.example/x",
    featured: false,
    winner: "A",
    awarded: false,
    deciders: 1,
    ...extra,
  };
}

function stubAPI(routes: Record<string, unknown>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      const body = routes[url];
      if (body === undefined) return Response.json({ error: { code: "not_found", message: "Dieses Match gibt es nicht" } }, { status: 404 });
      return Response.json(body);
    }),
  );
}

function renderMatch(path: string) {
  return renderWithProviders(
    <Routes>
      <Route path="/match/:id" element={<Match />} />
    </Routes>,
    { route: path },
  );
}

test("recaps a finished match table by table", async () => {
  stubAPI({ "/api/public/match/7": detail() });
  renderMatch("/match/7");
  expect(await screen.findByLabelText("Ergebnis")).toHaveTextContent("4:1");
  expect(screen.getByText("Sieg für Ink Crows")).toBeInTheDocument();
  expect(screen.getByText("Saison 1 · Finale · Division 1")).toBeInTheDocument();
  expect(screen.getByText(/Samstag, 31\. Januar 2026 um 19:30/)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Aufzeichnung ansehen/ })).toHaveAttribute("href", "https://vod.example/x");
  expect(document.title).toBe("Ink Crows – Battle Bears · Inkwell");

  const t1 = screen.getByRole("group", { name: "Tisch 1" });
  expect(t1).toHaveTextContent("Bernstein · Stahl");
  expect(t1).toHaveTextContent("2:0");
  expect(within(t1).getByRole("img", { name: "Game 1: gewonnen von Anna Alt, Anna Alt beginnt" })).toBeInTheDocument();
  expect(within(t1).getByRole("img", { name: "Game 2: gewonnen von Anna Alt, Bo Berg beginnt" })).toBeInTheDocument();

  const t2 = within(screen.getByRole("group", { name: "Tisch 2" })).getAllByRole("img");
  expect(t2.map((i) => i.getAttribute("aria-label"))).toEqual(["Game 1: Remis nach Overtime, Dana Dorn beginnt", "Game 2: nicht gespielt"]);
  expect(t2[0]).toHaveClass("ring-2");

  const t3 = screen.getByRole("group", { name: "Tisch 3" });
  expect(t3).toHaveTextContent("Nicht angetreten");
  expect(within(t3).getAllByRole("img", { name: /gewertet für Eva Eck, nicht gespielt/ })).toHaveLength(2);

  const decider = within(screen.getByRole("group", { name: "Decider 1" })).getAllByRole("img");
  expect(decider).toHaveLength(1);
  expect(decider[0]).toHaveAccessibleName("Game 1: gewonnen von Bo Berg, Anna Alt beginnt");
  expect(screen.getByRole("region", { name: "Tische" })).toHaveTextContent(/Ink Crows.*Battle Bears/);
  const decks = screen.getByRole("region", { name: "Decks von Ink Crows" });
  expect(within(decks).getByRole("link", { name: /^Anna Alt.*Karten/ })).toHaveAttribute("href", "/deck/3");
  expect(within(decks).getByRole("link", { name: "Anna Alt als PDF" })).toHaveAttribute("href", "/api/public/deck/3/pdf");
  expect(decks).toHaveTextContent("60 Karten");
});

test("leaves out who started when it wasn't recorded", async () => {
  const games = tables[0].games.map((g) => ({ ...g, onPlay: null }));
  stubAPI({ "/api/public/match/7": detail({ tables: [{ ...tables[0], games }] }) });
  renderMatch("/match/7");
  await screen.findByLabelText("Ergebnis");
  const pill = within(screen.getByRole("group", { name: "Tisch 1" })).getByRole("img", { name: "Game 1: gewonnen von Anna Alt" });
  expect(pill.querySelector(".rounded-full")).toBeNull();
});

test("shows a live match's running score and stream", async () => {
  const live = detail({
    mode: "live",
    status: "live",
    isLive: true,
    winner: null,
    scoreA: 2,
    scoreB: 0,
    vodUrl: null,
    decks: { a: [], b: [] },
    tables: [{ ...tables[0] }, { ...tables[1], games: [], hasResult: false }],
  });
  stubAPI({ "/api/public/match/7": live });
  renderMatch("/match/7");
  expect(await screen.findByLabelText("Ergebnis")).toHaveTextContent("2:0");
  expect(screen.getByRole("link", { name: /Live ansehen/ })).toHaveAttribute("href", "https://twitch.example/x");
  expect(screen.getByText("LIVE")).toBeInTheDocument();
  expect(screen.getByRole("group", { name: "Tisch 2" })).toHaveTextContent("läuft");
  expect(screen.queryByRole("region", { name: /Decks/ })).not.toBeInTheDocument();
});

test("previews a match before it's played", async () => {
  stubAPI({
    "/api/public/match/7": detail({ mode: "preview", status: "scheduled", winner: null, scoreA: null, scoreB: null, tables: [], decks: { a: [], b: [] }, vodUrl: null }),
  });
  renderMatch("/match/7");
  expect(await screen.findByLabelText("Ergebnis")).toHaveTextContent("–");
  expect(screen.getByText(/Die Aufstellung und die Inks erscheinen/)).toBeInTheDocument();
  expect(screen.getByText("Geplant")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /^Stream/ })).toHaveAttribute("href", "https://twitch.example/x");
});

test("links only web URLs", async () => {
  stubAPI({ "/api/public/match/7": detail({ vodUrl: "javascript:alert(1)" }) });
  renderMatch("/match/7");
  await screen.findByLabelText("Ergebnis");
  expect(screen.queryByRole("link", { name: /Aufzeichnung/ })).not.toBeInTheDocument();
});

test("says so for a match that doesn't exist", async () => {
  stubAPI({});
  renderMatch("/match/99");
  expect(await screen.findByRole("heading", { name: "Dieses Match gibt es nicht." })).toBeInTheDocument();
  renderMatch("/match/abc");
  expect(screen.getAllByRole("heading", { name: "Dieses Match gibt es nicht." }).length).toBeGreaterThan(0);
});

test("shows the draft room for a match that isn't a recap", async () => {
  const room = {
    matchId: 7,
    seq: 1,
    serverNow: "2026-11-20T17:05:00Z",
    phase: "check",
    gates: { lists: null, prep: null, seeding: null, start: null },
    opened: false,
    override: false,
    stopped: false,
    viewer: { role: "spectator", side: null, can: [] },
    teams: { a: { name: "Ink Crows", slug: "ink-crows" }, b: { name: "Battle Bears", slug: "battle-bears" } },
    decks: { a: [], b: [] },
    roll: { rounds: [], winner: null },
    picks: { round: null, a: { picked: false }, b: { picked: false } },
    tables: [],
    score: { a: 0, b: 0 },
    log: [],
  };
  stubAPI({
    "/api/public/match/7": detail({ mode: "preview", status: "scheduled", winner: null, scoreA: null, scoreB: null, tables: [], decks: { a: [], b: [] } }),
    "/api/room/7": room,
  });
  renderMatch("/match/7");
  expect(await screen.findByRole("heading", { name: "Draft-Raum" })).toBeInTheDocument();
  expect(screen.queryByText(/Die Aufstellung und die Inks erscheinen/)).not.toBeInTheDocument();
});
