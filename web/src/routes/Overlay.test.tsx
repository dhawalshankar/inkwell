import { act, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import App from "../App";
import type { OverlayState } from "../api/overlay";
import { useRoom, type RoomView } from "../api/room";
import { renderWithProviders } from "../test/render";

vi.mock("../api/room", async (original) => ({ ...(await original<typeof import("../api/room")>()), useRoom: vi.fn() }));

type Call = { url: string; body: unknown };

function view(over: Partial<RoomView> = {}): RoomView {
  return {
    matchId: 127,
    seq: 40,
    serverNow: "2026-12-03T18:40:00Z",
    phase: "playing",
    gates: { lists: null, prep: null, seeding: null, start: null },
    opened: false,
    override: false,
    stopped: false,
    viewer: { role: "spectator", side: null, can: [] },
    teams: { a: { slug: "glimmer-gang", name: "Glimmer Gang" }, b: { slug: "mondlicht-mainz", name: "Mondlicht Mainz" } },
    decks: { a: [], b: [] },
    roll: { rounds: [], winner: "a" },
    picks: { round: null, a: { picked: true }, b: { picked: true } },
    tables: [
      {
        no: 1,
        a: { player: { slug: "anton-wolf", name: "Anton Wolf" }, ink: "amber_steel" },
        b: { player: { slug: "kim-kurz", name: "Kim Kurz" }, ink: "amethyst_ruby" },
        games: [
          { no: 1, onPlay: "a", winner: "a", overtime: false, awarded: false, voidable: false },
          { no: 2, onPlay: "b", winner: "a", overtime: false, awarded: false, voidable: false },
        ],
        done: true,
        canEnd: false,
        nextOnPlay: null,
      },
      {
        no: 2,
        a: { player: { slug: "bea-berg", name: "Bea Berg" } },
        b: { player: { slug: "lu-licht", name: "Lu Licht" }, ink: "emerald_sapphire" },
        games: [{ no: 1, onPlay: "a", winner: "b", overtime: false, awarded: false, voidable: false }],
        done: false,
        canEnd: false,
        nextOnPlay: "b",
      },
    ],
    score: { a: 1, b: 0 },
    log: [],
    ...over,
  };
}

const state: OverlayState = {
  streamer: { name: "Demo-Streamer" },
  match: {
    id: 127,
    stage: "regular",
    matchday: "Spieltag 7",
    division: 1,
    scheduledAt: "2026-12-03T18:30:00Z",
    teamA: { slug: "glimmer-gang", name: "Glimmer Gang", logoUrl: null },
    teamB: { slug: "mondlicht-mainz", name: "Mondlicht Mainz", logoUrl: null },
  },
  lore: [
    { table: 2, a: 7, b: 25 },
    { table: 1, a: 12, b: 3 },
  ],
};

function fake(answer: OverlayState | null = state) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ url, body });
      if (url === "/api/overlay" && body?.secret === "geheim" && answer) return Response.json(answer);
      if (url === "/api/public/logos") return Response.json({ teams: {} });
      if (url === "/api/public/match/127/timer") {
        return Response.json({ matchId: 127, table: 2, durationMs: 2_400_000, elapsedMs: 600_000, running: false, overtime: false, serverNow: "2026-12-03T18:40:00.000Z" });
      }
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  return calls;
}

const roomFor = (v: RoomView | undefined) =>
  vi.mocked(useRoom).mockReturnValue({ query: { data: v } as ReturnType<typeof useRoom>["query"], connection: "live" });

beforeEach(() => roomFor(view()));

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.mocked(useRoom).mockReset();
});

test("the scoreboard polls the overlay, follows the room and leaves out the site", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const calls = fake();
  renderWithProviders(<App />, { route: "/overlay/scoreboard#geheim" });
  expect(await screen.findByText("Glimmer Gang")).toBeInTheDocument();
  expect(screen.getByText("Mondlicht Mainz")).toBeInTheDocument();
  expect(screen.getByText("1:0")).toBeInTheDocument();
  expect(screen.getByText("1 zu 0")).toBeInTheDocument();
  expect(screen.getByText("Spieltag 7 · Division 1")).toBeInTheDocument();
  expect(screen.getByText("Spiele laufen")).toBeInTheDocument();
  expect(screen.getByText("Tisch 1: 2 zu 0")).toBeInTheDocument();
  expect(screen.getByText("Tisch 2: 0 zu 1")).toBeInTheDocument();
  expect(vi.mocked(useRoom)).toHaveBeenCalledWith(127);
  expect(screen.queryByRole("navigation", { name: "Hauptnavigation" })).not.toBeInTheDocument();
  expect(screen.queryByRole("contentinfo")).not.toBeInTheDocument();
  expect(document.documentElement.dataset.overlay).toBe("");
  expect(document.documentElement.dataset.theme).toBe("dark");

  const polls = () => calls.filter((c) => c.url === "/api/overlay");
  expect(polls()).toHaveLength(1);
  await act(() => vi.advanceTimersByTimeAsync(3000));
  expect(polls()).toHaveLength(2);
  await act(() => vi.advanceTimersByTimeAsync(3000));
  expect(polls()).toHaveLength(3);
  expect(polls().every((c) => (c.body as { secret: string }).secret === "geheim")).toBe(true);
  expect(calls.every((c) => !c.url.includes("geheim"))).toBe(true);
});

test("before the room opens, the scoreboard counts down to the start", async () => {
  roomFor(view({ phase: "waiting", serverNow: "2026-12-03T18:00:00Z", gates: { lists: null, prep: null, seeding: null, start: "2026-12-03T18:30:00Z" }, tables: [], score: { a: 0, b: 0 } }));
  fake();
  renderWithProviders(<App />, { route: "/overlay/scoreboard#geheim" });
  expect(await screen.findByText("Vor dem Match")).toBeInTheDocument();
  const timer = screen.getByRole("timer");
  expect(timer).toHaveTextContent("Beginn in");
  expect(timer).toHaveTextContent(/30:00|29:5\d/);
});

test("the decks overlay shows each table's players and inks once seated", async () => {
  fake();
  renderWithProviders(<App />, { route: "/overlay/decks#geheim" });
  expect(await screen.findByText("Anton Wolf")).toBeInTheDocument();
  expect(screen.getByText("Bernstein · Stahl")).toBeInTheDocument();
  expect(screen.getByText("Amethyst · Rubin")).toBeInTheDocument();
  expect(screen.getByText("Bea Berg")).toBeInTheDocument();
  expect(screen.getByText("Inks folgen")).toBeInTheDocument();
});

test("the decks overlay waits for the seating", async () => {
  roomFor(view({ phase: "check", tables: [] }));
  fake();
  renderWithProviders(<App />, { route: "/overlay/decks#geheim" });
  expect(await screen.findByText("Aufstellung folgt")).toBeInTheDocument();
});

test("the lore overlay shows two counters per table, capped at 20", async () => {
  fake();
  renderWithProviders(<App />, { route: "/overlay/lore#geheim" });
  const first = within(await screen.findByRole("group", { name: "Anton Wolf: 12 Lore" }));
  expect(first.getByText("12")).toBeInTheDocument();
  expect(screen.getByRole("group", { name: "Kim Kurz: 3 Lore" })).toBeInTheDocument();
  expect(screen.getByRole("group", { name: "Lu Licht: 20 Lore" })).toBeInTheDocument();
  const tables = screen.getAllByText(/^Tisch \d$/).map((el) => el.textContent);
  expect(tables).toEqual(["Tisch 1", "Tisch 2"]);
});

test("an unknown secret gets a small notice and stops polling", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const calls = fake(null);
  renderWithProviders(<App />, { route: "/overlay/scoreboard#kaputt" });
  expect(await screen.findByText("Overlay-Link ungültig")).toBeInTheDocument();
  await act(() => vi.advanceTimersByTimeAsync(9000));
  expect(calls.filter((c) => c.url === "/api/overlay")).toHaveLength(1);
  expect(vi.mocked(useRoom)).not.toHaveBeenCalled();
});

test("no active match says so", async () => {
  fake({ ...state, match: null, lore: [] });
  renderWithProviders(<App />, { route: "/overlay/lore#geheim" });
  expect(await screen.findByText("Kein Match aktiv")).toBeInTheDocument();
});

test("the timer overlay shows the judge's timer for a match, without any secret", async () => {
  const calls = fake();
  renderWithProviders(<App />, { route: "/overlay/timer?match=127" });
  expect(await screen.findByRole("timer", { name: "Noch 30:00" })).toHaveTextContent("30:00");
  expect(screen.getByText("Tisch 2")).toBeInTheDocument();
  expect(calls.some((c) => c.url === "/api/overlay")).toBe(false);
  expect(document.documentElement.dataset.overlay).toBe("");
});

test("the number-only timer is just the digits, and follows the streamer's active match", async () => {
  fake();
  renderWithProviders(<App />, { route: "/overlay/timer-zahl#geheim" });
  expect(await screen.findByRole("timer")).toHaveTextContent("30:00");
  expect(screen.queryByText("Tisch 2")).not.toBeInTheDocument();
  expect(vi.mocked(useRoom)).not.toHaveBeenCalled();
});

test("a timer link for a match that doesn't exist says so", async () => {
  fake();
  renderWithProviders(<App />, { route: "/overlay/timer?match=5" });
  expect(await screen.findByText("Overlay-Link ungültig")).toBeInTheDocument();
});
