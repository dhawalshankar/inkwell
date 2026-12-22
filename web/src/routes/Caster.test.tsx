import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { Briefing, BriefingDeck } from "../api/caster";
import { CasterBriefing } from "../features/CasterBriefing";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const hiddenDecks: BriefingDeck[] = [1, 2, 3].flatMap((table) =>
  (["a", "b"] as const).map((side) => ({ side, table, player: null, inks: null, deckUrl: null })),
);

function briefing(over: Partial<Briefing> = {}): Briefing {
  return {
    match: { id: 127, stage: "regular", matchday: "Spieltag 7", division: 1, scheduledAt: "2026-12-03T18:30:00Z", streamUrl: "https://twitch.tv/demo", phase: "waiting" },
    teams: [
      {
        side: "a",
        slug: "glimmer-gang",
        name: "Glimmer Gang",
        logoUrl: null,
        division: 1,
        rank: 2,
        points: 13,
        form: ["W", "W", "L", "D", "W"],
        roster: [
          { slug: "anton-wolf", name: "Anton Wolf", role: "captain", elo: 1612, games: 14, wins: 9 },
          { slug: "bea-berg", name: "Bea Berg", role: "player", elo: null, games: 0, wins: 0 },
        ],
        inks: [{ combo: "amber_steel", games: 4 }],
        lastMatches: [{ matchId: 101, date: "2026-11-01T15:00:00Z", opponent: { slug: "lore-owls", name: "Lore Owls" }, scoreFor: 2, scoreAgainst: 2, result: "W", decidedBy: "games" }],
      },
      {
        side: "b",
        slug: "mondlicht-mainz",
        name: "Mondlicht Mainz",
        logoUrl: null,
        division: 1,
        rank: 5,
        points: 7,
        form: [],
        roster: [],
        inks: [],
        lastMatches: [],
      },
    ],
    headToHead: [{ matchId: 55, date: "2025-10-12T14:00:00Z", season: "Saison 1", scoreA: 3, scoreB: 3, result: "D" }],
    decks: hiddenDecks,
    streamer: { name: "Demo-Streamer" },
    coStreamer: "Kim",
    ...over,
  };
}

function fake(answer: Briefing | null = briefing()) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method: init?.method ?? "GET", url, body });
      if (url === "/api/caster" && body?.token === "tok" && answer) return Response.json(answer);
      if (url === "/api/streamer/matches/127/briefing" && answer) return Response.json(answer);
      return Response.json({ error: { code: "not_found", message: "Dieser Link gilt nicht (mehr)." } }, { status: 404 });
    }),
  );
  return calls;
}

test("a caster link shows the briefing, with the token only in the body", async () => {
  const calls = fake();
  renderWithProviders(<App />, { route: "/caster#tok" });
  expect(await screen.findByRole("heading", { level: 1, name: "Caster-Briefing" })).toBeInTheDocument();
  const a = within(await screen.findByRole("region", { name: "Glimmer Gang" }));
  expect(a.getByText("2.")).toBeInTheDocument();
  expect(a.getByText("13")).toBeInTheDocument();
  expect(a.getByRole("img", { name: /^Letzte Spiele: Sieg/ })).toBeInTheDocument();
  expect(a.getByRole("link", { name: "Anton Wolf" })).toHaveAttribute("href", "/player/anton-wolf");
  expect(a.getByText("Captain")).toBeInTheDocument();
  expect(a.getByText("1612")).toBeInTheDocument();
  expect(a.getByText("Bernstein · Stahl")).toBeInTheDocument();
  expect(a.getByText("4 Tische")).toBeInTheDocument();
  expect(a.getByRole("link", { name: "gegen Lore Owls" })).toHaveAttribute("href", "/match/101");
  const b = within(screen.getByRole("region", { name: "Mondlicht Mainz" }));
  expect(b.getByText("Kein Kader eingetragen.")).toBeInTheDocument();
  expect(screen.getByText("Saison 1")).toBeInTheDocument();
  expect(screen.getByText("Demo-Streamer")).toBeInTheDocument();
  expect(screen.getByText("Kim")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Zum Stream/ })).toHaveAttribute("href", "https://twitch.tv/demo");

  const posts = calls.filter((c) => c.url === "/api/caster");
  expect(posts[0]).toEqual({ method: "POST", url: "/api/caster", body: { token: "tok" } });
  expect(calls.every((c) => !c.url.includes("tok"))).toBe(true);
});

test("hidden decks say so per table and seat", async () => {
  fake();
  renderWithProviders(<App />, { route: "/caster#tok" });
  const table = within(await screen.findByRole("group", { name: "Tisch 2" }));
  expect(table.getAllByText("noch verborgen")).toHaveLength(2);
  expect(screen.getByText(/Inks ab 30 Minuten vor Beginn/)).toBeInTheDocument();
});

test("decks with inks but no table yet are listed per team, not per table", async () => {
  const unseated = (side: "a" | "b", inks: string[][]): BriefingDeck[] => inks.map((pair) => ({ side, table: null, player: null, inks: pair, deckUrl: null }));
  fake(
    briefing({
      decks: [
        ...unseated("a", [["Amber", "Steel"], ["Amethyst", "Ruby"], ["Emerald", "Sapphire"]]),
        ...unseated("b", [["Ruby", "Steel"], ["Amber", "Emerald"], ["Sapphire", "Amethyst"]]),
      ],
    }),
  );
  renderWithProviders(<CasterBriefing matchId={127} />);
  const a = within(await screen.findByRole("group", { name: "Decks von Glimmer Gang" }));
  expect(a.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["Bernstein · Stahl", "Amethyst · Rubin", "Smaragd · Saphir"]);
  const b = within(screen.getByRole("group", { name: "Decks von Mondlicht Mainz" }));
  expect(b.getAllByRole("listitem")).toHaveLength(3);
  expect(b.getByText("Rubin · Stahl")).toBeInTheDocument();
  expect(screen.queryByRole("group", { name: /^Tisch/ })).not.toBeInTheDocument();
  expect(screen.queryByText("noch verborgen")).not.toBeInTheDocument();
});

test("revealed decks show the player, inks and list", async () => {
  const decks: BriefingDeck[] = [
    { side: "a", table: 1, player: { slug: "anton-wolf", name: "Anton Wolf" }, inks: ["amethyst", "ruby"], deckUrl: "/deck/861" },
    { side: "b", table: 1, player: null, inks: ["sapphire", "steel"], deckUrl: null },
  ];
  fake(briefing({ decks }));
  renderWithProviders(<CasterBriefing matchId={127} />);
  const table = within(await screen.findByRole("group", { name: "Tisch 1" }));
  expect(table.getByRole("link", { name: "Anton Wolf" })).toBeInTheDocument();
  expect(table.getByText("Amethyst · Rubin")).toBeInTheDocument();
  expect(table.getByText("Saphir · Stahl")).toBeInTheDocument();
  expect(table.getByText("Spieler offen")).toBeInTheDocument();
  expect(table.getByRole("link", { name: /^Liste ansehen ?\(Anton Wolf\)$/ })).toHaveAttribute("href", "/deck/861");
  expect(table.queryByText("noch verborgen")).not.toBeInTheDocument();
});

test("an unknown or missing token gets a friendly notice", async () => {
  fake(null);
  const first = renderWithProviders(<App />, { route: "/caster#kaputt" });
  expect(await screen.findByRole("heading", { level: 1, name: "Dieser Link gilt nicht (mehr)" })).toBeInTheDocument();
  first.unmount();

  const calls = fake();
  renderWithProviders(<App />, { route: "/caster" });
  expect(await screen.findByRole("heading", { level: 1, name: "Dieser Link gilt nicht (mehr)" })).toBeInTheDocument();
  expect(calls.some((c) => c.url === "/api/caster")).toBe(false);
});
