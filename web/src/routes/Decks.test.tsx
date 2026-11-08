import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { Route, Routes, useLocation } from "react-router";
import type { DeckDetail, DeckListItem, DecksResponse } from "../api/decks";
import { renderWithProviders } from "../test/render";
import { stubAPI } from "../test/stubAPI";
import Deck from "./Deck";
import Decklisten from "./Decklisten";

afterEach(() => vi.unstubAllGlobals());

let nextId = 1;

function listed(player: string, ink: string, extra: Partial<DeckListItem> = {}): DeckListItem {
  return {
    id: nextId++,
    player,
    team: "Ink Crows",
    deckName: null,
    inks: ink.split("_").map((i) => i[0].toUpperCase() + i.slice(1)),
    cardCount: 60,
    playerImage: null,
    matchId: 10,
    teamA: "Ink Crows",
    teamB: "Battle Bears",
    spieltag: "1",
    division: "1",
    playerSlug: player.toLowerCase().replace(/\s+/g, "-"),
    nickname: null,
    teamSlug: "ink-crows",
    slugA: "ink-crows",
    slugB: "battle-bears",
    ink,
    season: 2,
    divisionNo: 1,
    stage: "regular",
    stageLabel: null,
    scheduledAt: "2026-10-01T17:30:00Z",
    slot: 1,
    ...extra,
  };
}

const bears = { team: "Battle Bears", teamSlug: "battle-bears" };

const index: DecksResponse = {
  decks: [
    listed("Zoe Weiß", "amber_steel", { deckName: "Steelsong", spieltag: "2" }),
    listed("Anna Alt", "amethyst_ruby", { ...bears, nickname: "Inkwizard" }),
    listed("Bo Berg", "amber_sapphire", { ...bears, spieltag: null, stage: "final", stageLabel: "Finale", divisionNo: 2, division: "2" }),
  ],
  season: 2,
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

const deckLinks = () => screen.getAllByRole("link").filter((l) => l.getAttribute("href")?.startsWith("/deck/"));

test("lists decks and filters them by inks and search", async () => {
  stubAPI({ "/api/public/decks": index });
  const user = userEvent.setup();
  renderWithProviders(
    <>
      <Decklisten />
      <Search />
    </>,
    { route: "/decklisten" },
  );
  await screen.findByText("3 Decks");
  const links = deckLinks();
  expect(links).toHaveLength(3);
  expect(links[0]).toHaveTextContent("Steelsong");
  expect(links[0]).toHaveTextContent("Zoe Weiß");
  expect(links[0]).toHaveTextContent("Spieltag 2");
  expect(links[1]).toHaveTextContent("Deck von Anna Alt");
  expect(links[2]).toHaveTextContent("Finale");
  expect(links[2]).toHaveTextContent("60 Karten");

  // Every selected ink has to be in the deck.
  await user.click(screen.getByRole("button", { name: "Nur Decks mit Bernstein" }));
  expect(deckLinks()).toHaveLength(2);
  expect(screen.getByTestId("search")).toHaveTextContent("ink=amber");
  await user.click(screen.getByRole("button", { name: "Nur Decks mit Stahl" }));
  expect(deckLinks()).toHaveLength(1);
  expect(screen.getByRole("button", { name: "Nur Decks mit Stahl" })).toHaveAttribute("aria-pressed", "true");
  await user.click(screen.getByRole("button", { name: "Nur Decks mit Bernstein" }));
  await user.click(screen.getByRole("button", { name: "Nur Decks mit Stahl" }));
  expect(deckLinks()).toHaveLength(3);

  // Search covers player, nickname, team and deck name, ignoring accents.
  await user.type(screen.getByRole("searchbox", { name: "Suche" }), "zoe weiss");
  expect(deckLinks()).toHaveLength(1);
  await user.clear(screen.getByRole("searchbox"));
  await user.type(screen.getByRole("searchbox"), "inkwiz");
  expect(deckLinks()[0]).toHaveTextContent("Anna Alt");
  await user.type(screen.getByRole("searchbox"), " niemand");
  expect(screen.getByText("Kein Deck passt zu diesen Filtern.")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Filter zurücksetzen" }));
  expect(deckLinks()).toHaveLength(3);
});

test("keeps team, matchday and division filters in the URL", async () => {
  stubAPI({ "/api/public/decks?season=1": { ...index, season: 1 } });
  renderWithProviders(<Decklisten />, { route: "/decklisten?saison=1&team=battle-bears&spieltag=ko" });
  await screen.findByText("1 Deck");
  expect(deckLinks()[0]).toHaveTextContent("Bo Berg");
});

test("ignores filters that match nothing in the season", async () => {
  stubAPI({ "/api/public/decks": index });
  renderWithProviders(<Decklisten />, { route: "/decklisten?team=gone&spieltag=9&division=7&ink=purple" });
  expect(await screen.findByText("3 Decks")).toBeInTheDocument();
});

test("filters by division", async () => {
  stubAPI({ "/api/public/decks": index });
  renderWithProviders(<Decklisten />, { route: "/decklisten?division=2" });
  await screen.findByText("1 Deck");
  expect(deckLinks()[0]).toHaveTextContent("Bo Berg");
});

test("shows decks in pages", async () => {
  const many = Array.from({ length: 50 }, (_, i) => listed(`Spieler ${i}`, "amber_steel"));
  stubAPI({ "/api/public/decks": { ...index, decks: many } });
  const user = userEvent.setup();
  renderWithProviders(<Decklisten />, { route: "/decklisten" });
  await screen.findByText("50 Decks");
  expect(deckLinks()).toHaveLength(48);
  await user.click(screen.getByRole("button", { name: "2 weitere anzeigen" }));
  expect(deckLinks()).toHaveLength(50);
});

test("says when no decks are public yet", async () => {
  stubAPI({ "/api/public/decks": { ...index, decks: [] } });
  renderWithProviders(<Decklisten />, { route: "/decklisten" });
  expect(await screen.findByText(/Noch keine Decks veröffentlicht/)).toBeInTheDocument();
});

function card(name: string, count: number, cost: number | null, extra: Partial<DeckDetail["groups"][number]["cards"][number]> = {}) {
  const known = cost !== null;
  return {
    name,
    count,
    cost,
    ink: known ? "Amber" : null,
    inkable: known ? true : null,
    imageUrl: known ? `/media/cards/crd_${name.length}` : null,
    cardId: known ? `crd_${name.length}` : null,
    inks: known ? ["Amber"] : [],
    song: false,
    set: known ? "9" : null,
    number: known ? "1" : null,
    rarity: known ? "Common" : null,
    ...extra,
  };
}

const detail: DeckDetail = {
  id: 7,
  player: "Anna Alt",
  team: "Ink Crows",
  deckName: "Steelsong",
  playerImage: null,
  inks: ["Amber", "Steel"],
  match: {
    id: 10,
    teamA: "Ink Crows",
    teamB: "Battle Bears",
    spieltag: "2",
    division: "1",
    slugA: "ink-crows",
    slugB: "battle-bears",
    season: 2,
    seasonName: "Saison 2",
    divisionNo: 1,
    stage: "regular",
    stageLabel: null,
    scheduledAt: "2026-10-01T17:30:00Z",
    label: "Ink Crows vs Battle Bears · Spieltag 2",
  },
  counts: { total: 13, distinct: 4, inkable: 8, uninkable: 4, byType: { Character: 8, Action: 4 }, unknown: 1 },
  curve: [
    { cost: 1, count: 4 },
    { cost: 3, count: 8 },
  ],
  groups: [
    { type: "Character", count: 8, cards: [card("Higgins - Undercover Officer", 4, 1), card("Dale - Excited Friend", 4, 3)] },
    { type: "Action", count: 4, cards: [card("Mother Will Protect You", 4, 3, { song: true, inkable: false })] },
    { type: "Unknown", count: 1, cards: [card("Mysterious Card", 1, null)] },
  ],
  playerSlug: "anna-alt",
  nickname: null,
  teamSlug: "ink-crows",
  ink: "amber_steel",
  slot: 1,
  skipped: ["Characters (8)"],
  generatedAt: 0,
};

function renderDeck(path: string) {
  return renderWithProviders(
    <Routes>
      <Route path="/deck/:id" element={<Deck />} />
    </Routes>,
    { route: path },
  );
}

test("shows a deck's cards, curve and counts", async () => {
  stubAPI({ "/api/public/deck/7": detail });
  const user = userEvent.setup();
  renderDeck("/deck/7");
  expect(await screen.findByRole("heading", { level: 1, name: "Steelsong" })).toBeInTheDocument();
  expect(document.title).toBe("Steelsong · Inkwell");
  expect(screen.getByRole("link", { name: "Anna Alt" })).toHaveAttribute("href", "/player/anna-alt");
  expect(screen.getByRole("link", { name: "Ink Crows" })).toHaveAttribute("href", "/team/ink-crows");
  expect(screen.getByRole("link", { name: "Ink Crows vs Battle Bears · Spieltag 2" })).toHaveAttribute("href", "/match/10");

  const stats = screen.getByText("Inkbar").closest("dl")!;
  expect(within(stats).getByText("Karten").nextSibling).toHaveTextContent("13");
  expect(within(stats).getByText("Charaktere").nextSibling).toHaveTextContent("8");
  expect(within(stats).getByText("Orte").nextSibling).toHaveTextContent("0");

  // Costs without cards get an empty bar.
  const bars = within(screen.getByText("Kostenkurve").closest("div")!.parentElement!).getAllByRole("listitem");
  expect(bars.map((b) => b.getAttribute("aria-label"))).toEqual(["Kosten 1: 4 Karten", "Kosten 2: 0 Karten", "Kosten 3: 8 Karten"]);

  const characters = screen.getByRole("region", { name: "Charaktere" });
  expect(within(characters).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
    "41Higgins - Undercover Officer",
    "43Dale - Excited Friend",
  ]);
  expect(screen.getByRole("region", { name: "Aktionen" })).toHaveTextContent("Lied");
  expect(screen.getByRole("region", { name: "Aktionen" })).toHaveTextContent("nicht inkbar");
  expect(screen.getByRole("region", { name: "Unbekannte Karten" })).toHaveTextContent(/Tippfehler/);
  expect(screen.getByText("1 Zeile ohne Karte ausgelassen")).toBeInTheDocument();

  await user.click(screen.getByRole("tab", { name: "Bilder" }));
  expect(screen.getByRole("img", { name: "Dale - Excited Friend" })).toHaveAttribute("src", "/media/cards/crd_21");
  expect(screen.queryByRole("img", { name: "Mysterious Card" })).not.toBeInTheDocument();
});

test("copies the list as text", async () => {
  stubAPI({ "/api/public/deck/7": detail });
  const user = userEvent.setup();
  const writeText = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue();
  renderDeck("/deck/7");
  await user.click(await screen.findByRole("button", { name: "Liste kopieren" }));
  expect(writeText).toHaveBeenCalledWith(
    "4 Higgins - Undercover Officer\n4 Dale - Excited Friend\n4 Mother Will Protect You\n1 Mysterious Card",
  );
  expect(await screen.findByText("Deckliste kopiert")).toBeInTheDocument();
});

test("an unnamed deck is titled by its player", async () => {
  stubAPI({ "/api/public/deck/7": { ...detail, deckName: null } });
  renderDeck("/deck/7");
  expect(await screen.findByRole("heading", { level: 1, name: "Deck von Anna Alt" })).toBeInTheDocument();
});

test("says so for a deck that doesn't exist or isn't public", async () => {
  stubAPI({});
  renderDeck("/deck/99");
  expect(await screen.findByRole("heading", { level: 1, name: /noch nicht öffentlich/ })).toBeInTheDocument();
  renderDeck("/deck/07");
  expect(screen.getAllByRole("heading", { level: 1, name: /noch nicht öffentlich/ })).toHaveLength(2);
});
