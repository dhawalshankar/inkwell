import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type {
  CommunityStats,
  EventDetail,
  EventItem,
  EventsResponse,
  PlayerDetail,
  RankingRow,
  RankingsResponse,
  StoreDetail,
  StoresResponse,
  UpcomingResponse,
} from "../api/community";
import { renderWithProviders } from "../test/render";
import { fullSite, stubAPI } from "../test/stubAPI";

vi.mock("../features/community/StoreMap", () => ({
  default: ({ stores }: { stores: { name: string }[] }) => <div role="region" aria-label="Karte der Läden">{stores.map((s) => s.name).join(", ")}</div>,
}));

afterEach(() => vi.unstubAllGlobals());

const day = 86_400_000;
const future = new Date(Date.now() + 10 * day).toISOString();
const past = new Date(Date.now() - 10 * day).toISOString();

const store = { id: 1, name: "Spielwiese am Dom", city: "Köln", state: "NRW" };

function row(playerId: number, over: Partial<RankingRow> = {}): RankingRow {
  return {
    playerId,
    name: "Mira K.",
    elo: 1062.4,
    eventsPlayed: 4,
    wins: 14,
    losses: 3,
    draws: 2,
    homeStore: "Spielwiese am Dom (Köln)",
    rank: 1,
    homeStoreId: 1,
    points: 44,
    tier: { key: "gold", label: "Gold" },
    peakElo: 1070,
    lastEventAt: past,
    player: null,
    ...over,
  };
}

function rankings(over: Partial<RankingsResponse> = {}): RankingsResponse {
  return {
    enabled: true,
    summary: { stores: 4, events: 5, players: 8, results: 25 },
    seasons: [
      { setNumber: 9, name: "Set Neun", startsOn: "2026-05-01" },
      { setNumber: 10, name: "Set Zehn", startsOn: "2026-08-01" },
    ],
    categories: [
      { key: "all", label: "Gesamt", hint: "", factor: null },
      { key: "locals", label: "Locals", hint: "", factor: 1 },
      { key: "major", label: "Großturniere", hint: "", factor: 2 },
    ],
    activeCutoff: "2026-05-08",
    currentSeasonName: "Set Zehn",
    rankings: [row(1), row(4, { name: "Anton W.", rank: 2, elo: 1010, tier: { key: "silver", label: "Silber" }, player: { slug: "anton-wolf", name: "Anton Wolf" } })],
    total: 2,
    ...over,
  };
}

const upcoming: UpcomingResponse = {
  enabled: true,
  lastSync: null,
  states: ["NRW"],
  events: [
    { id: 7, name: "Donnerstagsrunde", date: future, format: "Core Constructed", eventType: "LOCALS", registered: 0, capacity: 16, store, playhubUrl: null, category: "locals" },
  ],
};

const stores: StoresResponse = {
  enabled: true,
  states: ["HH", "NRW", "SN"],
  stores: [
    { id: 1, name: "Spielwiese am Dom", city: "Köln", state: "NRW", events: 4, lat: 50.94, lng: 6.95, address: "Tintengasse 1", website: null },
    { id: 2, name: "Würfelturm", city: "Hamburg", state: "HH", events: 2, lat: 53.54, lng: 9.96, address: null, website: null },
    { id: 4, name: "Drachenhort", city: "Leipzig", state: "SN", events: 2, lat: null, lng: null, address: null, website: null },
  ],
};

const defaultRankings = "/api/public/community/rankings?category=all&season=all&minEvents=0&q=&active=0&limit=100";

function hub(extra: Record<string, unknown> = {}) {
  return stubAPI({
    [defaultRankings]: rankings(),
    "/api/public/community/upcoming": upcoming,
    "/api/public/community/stores": stores,
    ...extra,
  });
}

test("the hub shows the summary, what's next, the ranking and the stores", async () => {
  hub();
  renderWithProviders(<App />, { route: "/community" });
  expect(await screen.findByRole("heading", { level: 1, name: "Community" })).toBeInTheDocument();
  expect(document.title).toBe("Community · Inkwell");
  const next = within(await screen.findByRole("region", { name: "Demnächst" }));
  expect(next.getByRole("link", { name: "Donnerstagsrunde" })).toHaveAttribute("href", "/community/events/7");
  const ranking = within(screen.getByRole("region", { name: "Rangliste" }));
  const rows = ranking.getAllByRole("row");
  expect(within(rows[1]).getByRole("link", { name: "Mira K." })).toHaveAttribute("href", "/community/spieler/1");
  expect(within(rows[1]).getByText("1.062")).toBeInTheDocument();
  expect(within(rows[1]).getByText("Gold")).toBeInTheDocument();
  expect(within(rows[1]).getByText("14–3–2")).toBeInTheDocument();
  expect(ranking.getByText("2 Personen")).toBeInTheDocument();
  const teaser = within(await screen.findByRole("region", { name: "Läden" }));
  expect(teaser.getByRole("link", { name: /Spielwiese am Dom/ })).toHaveAttribute("href", "/community/stores/1");
});

test("the ranking's filters live in the URL and go to the API", async () => {
  const fetch = hub({
    "/api/public/community/rankings?category=major&season=all&minEvents=3&q=&active=1&limit=100": rankings({ rankings: [row(7, { name: "Nachteule" })], total: 1 }),
    "/api/public/community/rankings?category=major&season=all&minEvents=3&q=nacht&active=1&limit=100": rankings({ rankings: [row(7, { name: "Nachteule" })], total: 1 }),
  });
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/community?kategorie=major&min=3&aktiv=1" });
  const ranking = within(await screen.findByRole("region", { name: "Rangliste" }));
  expect(await ranking.findByRole("link", { name: "Nachteule" })).toBeInTheDocument();
  expect(ranking.queryByRole("combobox", { name: "Set" })).not.toBeInTheDocument();
  expect(ranking.getByRole("checkbox", { name: /Nur aktive/ })).toBeChecked();
  await user.type(ranking.getByRole("searchbox", { name: "Name suchen" }), "nacht");
  await waitFor(() => expect(fetch).toHaveBeenCalledWith("/api/public/community/rankings?category=major&season=all&minEvents=3&q=nacht&active=1&limit=100", expect.anything()));
});

test("a filter with no one in it offers to start over", async () => {
  hub({ "/api/public/community/rankings?category=all&season=all&minEvents=10&q=&active=0&limit=100": rankings({ rankings: [], total: 0 }) });
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/community?min=10" });
  expect(await screen.findByText("Niemand passt zu diesen Filtern.")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Filter zurücksetzen" }));
  expect(await screen.findByRole("link", { name: "Mira K." })).toBeInTheDocument();
});

test("without stores the community says it starts soon", async () => {
  hub({ [defaultRankings]: rankings({ enabled: false, rankings: [], total: 0 }) });
  renderWithProviders(<App />, { route: "/community" });
  expect(await screen.findByText("Die Community-Wertung startet bald.")).toBeInTheDocument();
});

test("the nav has a community menu", async () => {
  stubAPI({ "/api/public/site": fullSite });
  const user = userEvent.setup();
  renderWithProviders(<App />);
  const nav = screen.getByRole("navigation", { name: "Hauptnavigation" });
  await user.click(await within(nav).findByRole("button", { name: "Community" }));
  expect(await within(nav).findByRole("link", { name: /^Läden/ })).toHaveAttribute("href", "/community/stores");
  expect(within(nav).getByRole("link", { name: /^Community-Termine/ })).toHaveAttribute("href", "/community/termine");
});

function item(id: number, over: Partial<EventItem> = {}): EventItem {
  return {
    id,
    name: "Donnerstagsrunde",
    date: future,
    format: "Core Constructed",
    category: "locals",
    counted: true,
    capacity: 16,
    signupUrl: "https://anmeldung.example/spielwiese",
    players: 0,
    store,
    isSetChamp: false,
    winnerId: null,
    winner: null,
    winnerRank: null,
    ...over,
  };
}

const events: EventsResponse = {
  enabled: true,
  stores: [store, { id: 2, name: "Würfelturm", city: "Hamburg", state: "HH" }],
  events: [
    item(1, { date: past, players: 5, winner: "Mira K.", winnerId: 1 }),
    item(3, { name: "Set-Meisterschaft Herbst", date: past, category: "setchamps", store: { id: 2, name: "Würfelturm", city: "Hamburg", state: "HH" }, players: 7, winner: "Mira K." }),
    item(7),
    item(9, { name: "Set-Meisterschaft Winter", category: "setchamps", signupUrl: null, store: { id: 2, name: "Würfelturm", city: "Hamburg", state: "HH" } }),
  ],
};

test("Termine lists upcoming events, or past ones, filtered by store and category in the URL", async () => {
  stubAPI({ "/api/public/community/events": events });
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/community/termine" });
  expect(await screen.findByRole("heading", { level: 1, name: "Termine" })).toBeInTheDocument();
  expect(await screen.findByRole("link", { name: "Donnerstagsrunde" })).toHaveAttribute("href", "/community/events/7");
  expect(screen.getByRole("link", { name: /Zur Anmeldung/ })).toHaveAttribute("href", "https://anmeldung.example/spielwiese");
  expect(screen.getByRole("link", { name: "Set-Meisterschaft Winter" })).toBeInTheDocument();
  expect(screen.queryByRole("link", { name: "Set-Meisterschaft Herbst" })).not.toBeInTheDocument();

  await user.click(screen.getByRole("button", { name: "Vergangene" }));
  expect(screen.getByRole("button", { name: "Vergangene" })).toHaveAttribute("aria-pressed", "true");
  const herbst = screen.getByRole("link", { name: "Set-Meisterschaft Herbst" }).closest("li")!;
  expect(herbst).toHaveTextContent("7 Personen · Gewonnen von Mira K.");
  expect(herbst.parentElement!.firstElementChild).toBe(herbst);
});

test("Termine reads its filters from the URL", async () => {
  stubAPI({ "/api/public/community/events": events });
  renderWithProviders(<App />, { route: "/community/termine?laden=2&kategorie=setchamps" });
  expect(await screen.findByRole("link", { name: "Set-Meisterschaft Winter" })).toBeInTheDocument();
  expect(screen.queryByRole("link", { name: "Donnerstagsrunde" })).not.toBeInTheDocument();
});

test("the store map loads only after the visitor asks for it", async () => {
  const fetch = stubAPI({ "/api/public/community/stores": stores });
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/community/stores" });
  expect(await screen.findByRole("heading", { level: 1, name: "Läden" })).toBeInTheDocument();
  const list = within(await screen.findByRole("region", { name: "3 Läden" }));
  expect(list.getByRole("link", { name: /Spielwiese am Dom/ })).toHaveAttribute("href", "/community/stores/1");
  expect(screen.queryByRole("region", { name: "Karte der Läden" })).not.toBeInTheDocument();
  expect(screen.getByText(/Die Karte kommt von OpenStreetMap/)).toBeInTheDocument();
  expect(fetch.mock.calls.every(([url]) => !String(url).includes("openstreetmap"))).toBe(true);

  await user.click(screen.getByRole("button", { name: "Karte laden" }));
  expect(await screen.findByRole("region", { name: "Karte der Läden" })).toHaveTextContent("Spielwiese am Dom, Würfelturm");

  await user.type(screen.getByRole("searchbox", { name: "Laden oder Ort suchen" }), "hamburg");
  expect(screen.getByRole("region", { name: "1 Laden" })).toBeInTheDocument();
  expect(screen.getByRole("region", { name: "Karte der Läden" })).toHaveTextContent(/^Würfelturm$/);
});

const storeDetail: StoreDetail = {
  enabled: true,
  store: { id: 1, name: "Spielwiese am Dom", city: "Köln", state: "NRW", website: "https://spielwiese.example", playhubUrl: null, address: "Tintengasse 1", lat: 50.94, lng: 6.95 },
  events: [item(7), item(1, { date: past, players: 5, winner: "Mira K.", winnerId: 1 })],
  leaderboard: [{ playerId: 1, name: "Mira K.", eventsHere: 3, elo: 1062.4, rank: 1 }],
};

test("a store's page shows its events and its best players", async () => {
  stubAPI({ "/api/public/community/store/1": storeDetail });
  renderWithProviders(<App />, { route: "/community/stores/1" });
  expect(await screen.findByRole("heading", { level: 1, name: "Spielwiese am Dom" })).toBeInTheDocument();
  expect(document.title).toBe("Spielwiese am Dom · Inkwell");
  expect(screen.getByText("Tintengasse 1 · Köln · NRW")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Website/ })).toHaveAttribute("href", "https://spielwiese.example");
  expect(within(screen.getByRole("region", { name: "Kommende Events" })).getByRole("link", { name: "Donnerstagsrunde" })).toHaveAttribute("href", "/community/events/7");
  expect(within(screen.getByRole("region", { name: "Vergangene Events" })).getByText(/Gewonnen von Mira K\./)).toBeInTheDocument();
  const leaders = within(screen.getByRole("region", { name: "Die Besten hier" }));
  expect(leaders.getByRole("link", { name: "Mira K." })).toHaveAttribute("href", "/community/spieler/1");
});

test("an unknown store gets a not-found page", async () => {
  stubAPI({});
  renderWithProviders(<App />, { route: "/community/stores/99" });
  expect(await screen.findByRole("heading", { level: 1, name: "Diesen Laden gibt es hier nicht." })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Alle Läden/ })).toHaveAttribute("href", "/community/stores");
});

const eventDetail: EventDetail = {
  enabled: true,
  event: {
    id: 3,
    name: "Set-Meisterschaft Herbst",
    date: past,
    format: "Core Constructed",
    isSetChamp: true,
    isChallenge: false,
    counted: true,
    excludedReason: null,
    storeId: 2,
    store: "Würfelturm (Hamburg)",
    category: "setchamps",
    categoryLabel: "Set Champs",
    capacity: 32,
    signupUrl: null,
    storeRef: { id: 2, name: "Würfelturm", city: "Hamburg", state: "HH" },
  },
  standings: [
    { playerId: 1, name: "Mira K.", place: 1, wins: 4, losses: 0, draws: 1, points: 13, delta: 21.3, rank: 1, erased: false, player: null },
    { playerId: 2, name: "Gelöschte Person", place: 2, wins: 4, losses: 1, draws: 0, points: 12, delta: -2, rank: null, erased: true, player: null },
  ],
};

test("an event's page shows its standings; erased people have no link", async () => {
  stubAPI({ "/api/public/community/event/3": eventDetail });
  renderWithProviders(<App />, { route: "/community/events/3" });
  expect(await screen.findByRole("heading", { level: 1, name: "Set-Meisterschaft Herbst" })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Würfelturm" })).toHaveAttribute("href", "/community/stores/2");
  const rows = within(screen.getByRole("region", { name: "Ergebnis" })).getAllByRole("row");
  expect(within(rows[1]).getByRole("link", { name: "Mira K." })).toHaveAttribute("href", "/community/spieler/1");
  expect(rows[1]).toHaveTextContent("+21,3");
  expect(within(rows[2]).queryByRole("link")).not.toBeInTheDocument();
  expect(rows[2]).toHaveTextContent("Gelöschte Person");
  expect(rows[2]).toHaveTextContent("−2");
});

const playerDetail: PlayerDetail = {
  enabled: true,
  player: { id: 4, name: "Anton W.", league: { slug: "anton-wolf", name: "Anton Wolf" } },
  selectedSeason: null,
  rating: {
    elo: 1010.2,
    rank: 3,
    totalRanked: 8,
    tier: { key: "silver", label: "Silber" },
    eventsPlayed: 3,
    wins: 8,
    losses: 5,
    draws: 0,
    winrate: 8 / 13,
    top1: 0,
    top4: 3,
    top8: 3,
    avgPercentile: 0.6,
    peakElo: 1012,
    peakAt: past,
    homeStore: "Spielwiese am Dom (Köln)",
    homeStoreId: 1,
    lastEventAt: past,
    points: 24,
  },
  categories: [{ key: "locals", label: "Locals", elo: 998, rank: 4, events: 2, wins: 3, losses: 3, draws: 0, tier: { key: "bronze", label: "Bronze" } }],
  seasons: [{ setNumber: 10, name: "Set Zehn", elo: 1010, rank: 3, events: 3, wins: 8, losses: 5, draws: 0, tier: { key: "silver", label: "Silber" } }],
  placeDist: { p1: 0, p2: 0, p34: 3, p58: 0, p9plus: 0, avgPlace: 3.3 },
  monthly: [],
  advanced: { bestStreak: 2, currentStreak: 1, eloGain: 10, eloRange: 20, setChampWins: 0 },
  chart: [
    { date: past, elo: 990, eventId: 1, name: "Donnerstagsrunde", delta: -10 },
    { date: past, elo: 1010, eventId: 5, name: "Großes Herbstturnier", delta: 20 },
  ],
  history: [
    { eventId: 6, date: past, eventName: "Probelauf", storeId: 1, store: "Spielwiese am Dom (Köln)", place: 2, field: 2, wins: 0, losses: 2, draws: 0, isSetChamp: false, isChallenge: false, delta: null, counted: false, points: 0, category: "locals" },
    { eventId: 5, date: past, eventName: "Großes Herbstturnier", storeId: 4, store: "Drachenhort (Leipzig)", place: 3, field: 6, wins: 5, losses: 2, draws: 0, isSetChamp: false, isChallenge: false, delta: 20, counted: true, points: 15, category: "major" },
  ],
};

test("a community player's page shows rating, league link, chart and history, with the set in the URL", async () => {
  stubAPI({ "/api/public/community/player/4": playerDetail, "/api/public/community/player/4?season=10": { ...playerDetail, selectedSeason: 10 } });
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/community/spieler/4" });
  expect(await screen.findByRole("heading", { level: 1, name: "Anton W." })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Spielt in der Liga als Anton Wolf" })).toHaveAttribute("href", "/player/anton-wolf");
  expect(screen.getByText("3 von 8")).toBeInTheDocument();
  expect(screen.getByRole("img", { name: "Wertung von 990 auf 1010 über 2 Events" })).toBeInTheDocument();
  const history = within(screen.getByRole("region", { name: "Events" })).getAllByRole("row");
  expect(history[1]).toHaveTextContent("ohne Wertung");
  expect(within(history[2]).getByText("3. von 6")).toBeInTheDocument();
  expect(history[2]).toHaveTextContent("+20");

  await user.click(screen.getByRole("combobox", { name: "Set" }));
  await user.click(await screen.findByRole("option", { name: "Set Zehn" }));
  await waitFor(() => expect(screen.getByRole("combobox", { name: "Set" })).toHaveTextContent("Set Zehn"));
});

const stats: CommunityStats = {
  enabled: true,
  summary: { players: 8, events: 5, stores: 4, results: 25, avgField: 5, medianElo: 1001 },
  tiers: [
    { key: "master", label: "Master", count: 0, pct: 0 },
    { key: "silver", label: "Silber", count: 5, pct: 62.5 },
    { key: "bronze", label: "Bronze", count: 3, pct: 37.5 },
  ],
  eloHist: [{ lo: 950, count: 3 }],
  monthly: [{ month: "2026-10", events: 4, players: 8 }],
  weekdays: [{ label: "Do", count: 2 }],
  states: [{ state: "NRW", players: 5 }],
  topStores: [{ id: 1, name: "Spielwiese am Dom", city: "Köln", events: 2 }],
  movers: { week: [], month: [{ playerId: 7, name: "Nachteule", delta: 25, elo: 1031, events: 2 }], newMasters: [], newDiamonds: [] },
  records: {
    topElo: { playerId: 1, name: "Mira K.", value: 1062 },
    topPeak: null,
    mostEvents: { playerId: 1, name: "Mira K.", value: 4 },
    mostWins: null,
    bestWinrate: { playerId: 1, name: "Mira K.", value: 73.7 },
    biggestEvent: { id: 3, name: "Set-Meisterschaft Herbst", players: 7, date: past, store: "Würfelturm (Hamburg)" },
  },
};

test("the stats page shows the numbers, tiers, records and movers", async () => {
  stubAPI({ "/api/public/community/stats": stats });
  renderWithProviders(<App />, { route: "/community/statistik" });
  expect(await screen.findByRole("heading", { level: 1, name: "Statistik" })).toBeInTheDocument();
  expect(within(await screen.findByRole("list", { name: "Wertungsstufen" })).getByText("5 (62,5 %)")).toBeInTheDocument();
  const records = within(screen.getByRole("region", { name: "Rekorde" }));
  expect(records.getByText("73,7 %")).toBeInTheDocument();
  expect(records.getByRole("link", { name: "Set-Meisterschaft Herbst" })).toHaveAttribute("href", "/community/events/3");
  expect(within(screen.getByRole("region", { name: "Diesen Monat" })).getByRole("link", { name: "Nachteule" })).toBeInTheDocument();
  expect(within(screen.getByRole("region", { name: "Diese Woche" })).getByText("Niemand hat zuletzt zugelegt.")).toBeInTheDocument();
});
