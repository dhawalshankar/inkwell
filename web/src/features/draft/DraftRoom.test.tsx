import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { MatchChat } from "../../api/managerSchedule";
import type { RoomGame, RoomSlot, RoomTable, RoomView } from "../../api/room";
import type { MatchTimer } from "../../api/timer";
import { FakeEventSource, installEventSource } from "../../test/eventSource";
import { renderWithProviders } from "../../test/render";
import { DraftRoom } from "./DraftRoom";

type Call = { method: string; url: string; body: unknown };

beforeEach(() => {
  installEventSource();
});
afterEach(() => vi.unstubAllGlobals());

const game = (no: number, onPlay: "a" | "b", winner: "a" | "b" | "draw", overtime: boolean, flags: { voidable?: boolean; awarded?: boolean } = {}): RoomGame => ({
  no,
  onPlay,
  winner,
  overtime,
  voidable: flags.voidable ?? false,
  awarded: flags.awarded ?? false,
});

const person = (name: string) => ({ slug: name.toLowerCase().replace(/\s+/g, "-"), name });

const slots = (side: "a" | "b", over: Partial<RoomSlot>[] = []): RoomSlot[] =>
  [1, 2, 3].map((n, i) => ({
    slot: n,
    deck: (side === "a" ? 100 : 200) + n,
    status: "approved",
    late: false,
    player: person(side === "a" ? ["Anna Alt", "Ben Bär", "Cem Cay"][i] : ["Dana Dorn", "Eva Eck", "Finn Fuchs"][i]),
    ink: ["amber_steel", "ruby_sapphire", "amethyst_emerald"][i],
    inks: [["Amber", "Steel"], ["Ruby", "Sapphire"], ["Amethyst", "Emerald"]][i],
    ...over[i],
  }));

function view(over: Partial<RoomView> = {}): RoomView {
  return {
    matchId: 7,
    seq: 3,
    serverNow: "2026-11-20T17:05:00Z",
    phase: "check",
    gates: { lists: "2026-11-20T17:00:00Z", prep: "2026-11-20T17:30:00Z", seeding: "2026-11-20T17:50:00Z", start: "2026-11-20T18:00:00Z" },
    opened: false,
    override: false,
    stopped: false,
    viewer: { role: "spectator", side: null, can: [] },
    teams: { a: { name: "Glimmer Gang", slug: "glimmer-gang" }, b: { name: "Funkenflug Hamburg", slug: "funkenflug" } },
    decks: {
      a: [1, 2, 3].map((n) => ({ slot: n, status: "pending", late: false })),
      b: [1, 2, 3].map((n) => ({ slot: n, status: n === 3 ? "missing" : "pending", late: false })),
    },
    roll: { rounds: [], winner: null },
    picks: { round: null, a: { picked: false }, b: { picked: false } },
    tables: [],
    score: { a: 0, b: 0 },
    log: [],
    ...over,
  };
}

const emptyChat: MatchChat = { canWrite: true, messages: [] };

function stub(routes: Record<string, unknown | ((body: unknown) => unknown)>) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(String(init.body)) : undefined;
      calls.push({ method, url, body });
      const answer = routes[`${method} ${url}`];
      if (answer === undefined) return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
      return Response.json(typeof answer === "function" ? answer(body) : answer);
    }),
  );
  return calls;
}

const posts = (calls: Call[]) => calls.filter((c) => c.method === "POST");

test("a spectator sees the steps and deck statuses but no actions or chat", async () => {
  const calls = stub({ "GET /api/room/7": view() });
  renderWithProviders(<DraftRoom matchId={7} />);
  const steps = await screen.findByRole("list", { name: "Ablauf" });
  expect(within(steps).getByText("Deckprüfung").closest("li")).toHaveAttribute("aria-current", "step");
  const decks = screen.getByRole("region", { name: "Decks" });
  expect(within(decks).getAllByText("Wartet auf Prüfung")).toHaveLength(5);
  expect(within(decks).getByText("Fehlt")).toBeInTheDocument();
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Chat" })).not.toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Verwarnungen" })).not.toBeInTheDocument();
  expect(calls.some((c) => c.url.includes("/chat") || c.url.includes("/warnings"))).toBe(false);
  expect(FakeEventSource.last.url).toBe("/api/room/7/events");
});

test("a spectator before the room opens sees nothing of it and gets no stream", async () => {
  stub({ "GET /api/room/7": view({ phase: "waiting" }) });
  renderWithProviders(<DraftRoom matchId={7} fallback={<p>Vorschau</p>} />);
  expect(await screen.findByText("Vorschau")).toBeInTheDocument();
  expect(screen.queryByRole("list", { name: "Ablauf" })).not.toBeInTheDocument();
  expect(FakeEventSource.instances).toHaveLength(0);
});

test("a team sees its rejected deck with the reason and the opponent's inks", async () => {
  stub({
    "GET /api/room/7": view({
      phase: "preparation",
      viewer: { role: "team", side: "a", can: ["chat"] },
      decks: {
        a: slots("a", [{}, { status: "rejected", reason: "Zu wenig Karten" }]),
        b: slots("b").map(({ list: _, deck: __, ...s }) => ({ ...s, status: "pending" as const })),
      },
    }),
    "GET /api/room/7/chat": emptyChat,
  });
  renderWithProviders(<DraftRoom matchId={7} />);
  const own = await screen.findByRole("group", { name: "Deck 2 von Glimmer Gang" });
  expect(own).toHaveTextContent("Abgelehnt");
  expect(own).toHaveTextContent("Grund: Zu wenig Karten");
  expect(within(own).getByRole("link", { name: "Neu einreichen" })).toHaveAttribute("href", "/manager/decks/7?team=glimmer-gang");
  const theirs = screen.getByRole("group", { name: "Deck 1 von Funkenflug Hamburg" });
  expect(theirs).toHaveTextContent("Bernstein · Stahl");
  expect(theirs).toHaveTextContent("Wartet auf Prüfung");
  expect(screen.queryByRole("button", { name: /freigeben/ })).not.toBeInTheDocument();
  expect(await screen.findByRole("region", { name: "Chat" })).toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Verwarnungen" })).not.toBeInTheDocument();
});

test("the judge approves and rejects decks with a reason", async () => {
  const judge = view({
    viewer: { role: "judge", side: null, can: ["approve", "reject", "open", "override", "chat", "warn"] },
    decks: { a: slots("a", [{ status: "pending" }, { status: "pending", list: "4 Goofy - Ghost Hunter" }, {}]), b: slots("b") },
  });
  const calls = stub({
    "GET /api/room/7": judge,
    "POST /api/room/7/decks/101/approve": judge,
    "POST /api/room/7/decks/102/reject": judge,
    "GET /api/room/7/chat": emptyChat,
    "GET /api/room/7/warnings": { categories: [{ id: 1, name: "Langsames Spiel" }], rosters: { a: [], b: [] } },
  });
  const user = userEvent.setup();
  renderWithProviders(<DraftRoom matchId={7} />);
  await user.click(await screen.findByRole("button", { name: "Deck 1 von Glimmer Gang freigeben" }));
  expect(screen.queryByRole("button", { name: "Deck 3 von Glimmer Gang freigeben" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Deck 2 von Glimmer Gang ablehnen" }));
  const dialog = await screen.findByRole("dialog", { name: "Deck 2 von Glimmer Gang ablehnen?" });
  expect(within(dialog).getByRole("button", { name: "Ablehnen" })).toBeDisabled();
  await user.type(within(dialog).getByLabelText("Grund"), "Illegale Karte");
  await user.click(within(dialog).getByRole("button", { name: "Ablehnen" }));
  expect(posts(calls)).toEqual([
    { method: "POST", url: "/api/room/7/decks/101/approve", body: {} },
    { method: "POST", url: "/api/room/7/decks/102/reject", body: { reason: "Illegale Karte" } },
  ]);
  expect(await screen.findByRole("button", { name: "Raum jetzt öffnen" })).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Prüfung überspringen" })).toBeInTheDocument();
  expect(await screen.findByRole("region", { name: "Verwarnungen" })).toBeInTheDocument();
});

test("a team picks its start deck hidden and can't pick again", async () => {
  const picking = view({
    phase: "pick_start",
    viewer: { role: "team", side: "a", can: ["pick", "chat"] },
    decks: { a: slots("a"), b: slots("b").map(({ deck: _, ...s }) => s) },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    picks: { round: "start", a: { picked: false }, b: { picked: true } },
  });
  const picked = { ...picking, seq: 4, picks: { round: "start" as const, a: { picked: true, deck: 102, slot: 2 }, b: { picked: true } } };
  const calls = stub({ "GET /api/room/7": picking, "POST /api/room/7/pick": picked, "GET /api/room/7/chat": emptyChat });
  const user = userEvent.setup();
  renderWithProviders(<DraftRoom matchId={7} />);
  const seeding = await screen.findByRole("region", { name: "Aufstellung" });
  expect(within(seeding).getByText("hat gewählt")).toBeInTheDocument();
  expect(within(seeding).queryByText(/Dana Dorn|Eva Eck|Finn Fuchs/)).not.toBeInTheDocument();
  await user.click(within(seeding).getByRole("button", { name: "Ben Bär wählen" }));
  expect(posts(calls)).toEqual([{ method: "POST", url: "/api/room/7/pick", body: { round: "start", deck: 102 } }]);
  expect(await within(seeding).findByText("Eure Wahl")).toBeInTheDocument();
  for (const b of within(seeding).getAllByRole("button", { name: /wählen$/ })) expect(b).toBeDisabled();
  expect(screen.getByRole("region", { name: "Würfeln" })).toHaveTextContent("17");
});

test("after the reveal a team sees both start decks and picks its counter from the other two", async () => {
  const counter = view({
    phase: "pick_counter",
    viewer: { role: "team", side: "a", can: ["pick", "chat"] },
    decks: { a: slots("a"), b: slots("b").map(({ deck: _, list: __, ...s }) => s) },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    picks: { round: "counter", a: { picked: false }, b: { picked: false }, revealed: { a: { picked: true, slot: 1, deck: 101 }, b: { picked: true, slot: 2 } } },
  });
  const calls = stub({ "GET /api/room/7": counter, "POST /api/room/7/pick": counter, "GET /api/room/7/chat": emptyChat });
  const user = userEvent.setup();
  renderWithProviders(<DraftRoom matchId={7} />);
  const seeding = await screen.findByRole("region", { name: "Aufstellung" });
  expect(seeding).toHaveTextContent("Eva Eck");
  expect(within(seeding).queryByRole("button", { name: "Anna Alt wählen" })).not.toBeInTheDocument();
  await user.click(within(seeding).getByRole("button", { name: "Cem Cay wählen" }));
  expect(posts(calls)).toEqual([{ method: "POST", url: "/api/room/7/pick", body: { round: "counter", deck: 103 } }]);
});

test("a pushed state re-renders the room", async () => {
  stub({ "GET /api/room/7": view() });
  renderWithProviders(<DraftRoom matchId={7} />);
  await screen.findByRole("region", { name: "Decks" });
  act(() => FakeEventSource.last.emit("state", view({ seq: 5, phase: "roll", roll: { rounds: [{ a: 12, b: 12 }, { a: 3 }], winner: null } })));
  const roll = await screen.findByRole("region", { name: "Würfeln" });
  expect(roll).toHaveTextContent("Gleichstand, beide würfeln neu.");
  expect(roll).toHaveTextContent("Runde 2");
  expect(within(screen.getByRole("list", { name: "Ablauf" })).getByText("Würfeln").closest("li")).toHaveAttribute("aria-current", "step");
  act(() => FakeEventSource.last.emit("state", view({ seq: 4, phase: "check" })));
  expect(screen.getByRole("region", { name: "Würfeln" })).toBeInTheDocument();
});

test("reporting a game posts table, game, winner and overtime", async () => {
  const playing = view({
    phase: "playing",
    viewer: { role: "team", side: "b", can: ["game", "table_end", "chat"] },
    decks: { a: slots("a"), b: slots("b") },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    tables: [
      { no: 1, a: { player: person("Anna Alt"), ink: "amber_steel" }, b: { player: person("Eva Eck"), ink: "ruby_sapphire", deck: 202 }, games: [], done: false, canEnd: false, nextOnPlay: "a" },
      { no: 2, a: { player: person("Ben Bär"), ink: "ruby_sapphire" }, b: { player: person("Dana Dorn"), ink: "amber_steel" }, games: [game(1, "b", "a", true)], done: false, canEnd: true, nextOnPlay: "a" },
      { no: 3, a: { player: person("Cem Cay") }, b: { player: person("Finn Fuchs") }, games: [], done: true, canEnd: false, nextOnPlay: null },
    ],
  });
  const calls = stub({ "GET /api/room/7": playing, "POST /api/room/7/games": playing, "GET /api/room/7/chat": emptyChat });
  const user = userEvent.setup();
  renderWithProviders(<DraftRoom matchId={7} />);
  const t1 = await screen.findByRole("group", { name: "Tisch 1" });
  expect(t1).toHaveTextContent("Bernstein · Stahl");
  expect(t1).toHaveTextContent("Anna Alt beginnt");
  const form = within(t1).getByRole("group", { name: "Game 1 melden" });
  await user.click(within(form).getByRole("radio", { name: "Eva Eck" }));
  await user.click(within(form).getByRole("checkbox", { name: "Overtime" }));
  await user.click(within(form).getByRole("button", { name: "Melden" }));
  expect(posts(calls)).toEqual([{ method: "POST", url: "/api/room/7/games", body: { table: 1, game: 1, winner: "b", overtime: true } }]);
  const t2 = screen.getByRole("group", { name: "Tisch 2" });
  expect(t2).toHaveTextContent("Dana Dorn beginnt");
  expect(t2).toHaveTextContent("Sieg Ben Bär");
  expect(within(t2).getByRole("group", { name: "Game 2 melden" })).toHaveTextContent("Ben Bär beginnt");
  expect(within(t2).getByRole("button", { name: "Tisch beenden" })).toBeInTheDocument();
  expect(within(screen.getByRole("group", { name: "Tisch 3" })).queryByRole("group", { name: /melden/ })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /zurücknehmen/ })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Match abschließen" })).not.toBeInTheDocument();
});

const seated = (games: RoomTable["games"][], done: boolean[], canEnd: boolean[] = [false, false, false]): RoomTable[] =>
  games.map((g, i) => ({
    no: i + 1,
    a: { player: person(["Anna Alt", "Ben Bär", "Cem Cay"][i]) },
    b: { player: person(["Dana Dorn", "Eva Eck", "Finn Fuchs"][i]) },
    games: g,
    done: done[i],
    canEnd: canEnd[i],
    nextOnPlay: done[i] ? null : "a",
  }));

test("void and table end follow the server's flags", async () => {
  const judging = view({
    phase: "playing",
    viewer: { role: "judge", side: null, can: ["game", "void", "table_end"] },
    decks: { a: slots("a"), b: slots("b") },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    tables: seated(
      [
        [game(1, "a", "a", true, { voidable: true })],
        [game(1, "b", "b", false)],
        [game(1, "a", "a", false, { awarded: true }), game(2, "b", "draw", true, { voidable: true })],
      ],
      [false, false, true],
      [true, false, false],
    ),
  });
  stub({ "GET /api/room/7": judging });
  renderWithProviders(<DraftRoom matchId={7} />);
  const t1 = await screen.findByRole("group", { name: "Tisch 1" });
  expect(within(t1).getByRole("button", { name: "Game 1 an Tisch 1 zurücknehmen" })).toBeInTheDocument();
  expect(within(t1).getByRole("button", { name: "Tisch beenden" })).toBeInTheDocument();
  const t2 = screen.getByRole("group", { name: "Tisch 2" });
  expect(within(t2).queryByRole("button", { name: "Tisch beenden" })).not.toBeInTheDocument();
  expect(within(t2).queryByRole("button", { name: /zurücknehmen/ })).not.toBeInTheDocument();
  const t3 = screen.getByRole("group", { name: "Tisch 3" });
  expect(within(t3).queryByRole("button", { name: "Game 1 an Tisch 3 zurücknehmen" })).not.toBeInTheDocument();
  expect(within(t3).getByRole("button", { name: "Game 2 an Tisch 3 zurücknehmen" })).toBeInTheDocument();
  expect(within(t3).queryByRole("button", { name: "Tisch beenden" })).not.toBeInTheDocument();
  expect(t3).toHaveTextContent("zugesprochen");
  expect(within(t1).queryByText("zugesprochen")).not.toBeInTheDocument();
});

test("while the league has stopped the live match, nobody can report, pick or finish", async () => {
  const stopped = view({
    phase: "playing",
    stopped: true,
    viewer: { role: "judge", side: null, can: ["game", "void", "table_end", "finish", "award"] },
    decks: { a: slots("a"), b: slots("b") },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    tables: seated([[game(1, "a", "a", true, { voidable: true })], [], []], [false, false, false], [true, false, false]),
  });
  stub({ "GET /api/room/7": stopped });
  renderWithProviders(<DraftRoom matchId={7} />);
  expect(await screen.findByText("Die Ligaleitung hat das Live-Spiel angehalten.")).toBeInTheDocument();
  expect(screen.getByRole("group", { name: "Tisch 1" })).toBeInTheDocument();
  expect(screen.queryByRole("group", { name: /melden/ })).not.toBeInTheDocument();
  // The timer and the links stay; nothing that changes the match does.
  expect(within(screen.getByRole("region", { name: "Tische" })).queryByRole("button")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /abschließen|zusprechen|zurücknehmen/i })).not.toBeInTheDocument();
});

const timer = (over: Partial<MatchTimer> = {}): MatchTimer => ({
  matchId: 7,
  table: null,
  durationMs: 40 * 60_000,
  elapsedMs: 0,
  running: false,
  overtime: false,
  serverNow: "2026-11-20T18:00:00.000Z",
  ...over,
});

test("the judge runs the match timer; everyone else sees it only once it was started", async () => {
  const user = userEvent.setup();
  const playing = view({
    phase: "playing",
    viewer: { role: "judge", side: null, can: ["game"] },
    decks: { a: slots("a"), b: slots("b") },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    tables: seated([[], [], []], [false, false, false], [false, false, false]),
  });
  let state = timer();
  const calls = stub({
    "GET /api/room/7": playing,
    "GET /api/public/match/7/timer": () => state,
    "POST /api/room/7/timer": (body: unknown) => {
      const { action, table } = body as { action: string; table?: number };
      if (action === "start") state = timer({ running: true, table: table ?? null });
      if (action === "pause") state = { ...state, running: false, elapsedMs: 5 * 60_000 };
      if (action === "reset") state = timer();
      return state;
    },
  });
  renderWithProviders(<DraftRoom matchId={7} />);
  const panel = await screen.findByRole("region", { name: "Match-Timer" });
  expect(within(panel).getByRole("timer")).toHaveTextContent("40:00");
  expect(within(panel).queryByRole("button", { name: "Anhalten" })).not.toBeInTheDocument();

  await user.click(within(panel).getByRole("combobox", { name: "Läuft für" }));
  await user.click(await screen.findByRole("option", { name: "Tisch 2" }));
  await user.click(within(panel).getByRole("button", { name: "Starten" }));
  await waitFor(() => expect(posts(calls).at(-1)).toMatchObject({ url: "/api/room/7/timer", body: { action: "start", table: 2 } }));
  expect(await within(panel).findByRole("button", { name: "Anhalten" })).toBeInTheDocument();
  // In the select and, now that it runs for it, next to the title.
  expect(within(panel).getAllByText("Tisch 2")).toHaveLength(2);

  await user.click(within(panel).getByRole("button", { name: "Anhalten" }));
  expect(await within(panel).findByText("Angehalten")).toBeInTheDocument();
  expect(within(panel).getByRole("timer")).toHaveTextContent("35:00");
  expect(within(panel).getByRole("button", { name: "Weiter" })).toBeInTheDocument();
  await user.click(within(panel).getByRole("button", { name: "Zurücksetzen" }));
  await waitFor(() => expect(within(panel).getByRole("timer")).toHaveTextContent("40:00"));
});

test("a team sees a started timer without its controls, in overtime counted up", async () => {
  stub({
    "GET /api/room/7": view({ phase: "playing", viewer: { role: "team", side: "a", can: [] }, decks: { a: slots("a"), b: slots("b") } }),
    "GET /api/public/match/7/timer": timer({ table: 1, elapsedMs: 41 * 60_000 + 5000, overtime: true }),
  });
  renderWithProviders(<DraftRoom matchId={7} />);
  const panel = await screen.findByRole("region", { name: "Match-Timer" });
  expect(within(panel).getByRole("timer", { name: "Overtime seit 01:05" })).toHaveTextContent("+01:05");
  expect(within(panel).getByText("Overtime")).toBeInTheDocument();
  expect(within(panel).queryByRole("button")).not.toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Links" })).not.toBeInTheDocument();
});

test("a spectator sees no timer panel before the judge starts it", async () => {
  stub({ "GET /api/room/7": view(), "GET /api/public/match/7/timer": timer() });
  renderWithProviders(<DraftRoom matchId={7} />);
  await screen.findByRole("list", { name: "Ablauf" });
  expect(screen.queryByRole("region", { name: "Match-Timer" })).not.toBeInTheDocument();
});

test("the judge finds the links to hand out: deck upload per team, the live view and the OBS timer sources", async () => {
  const user = userEvent.setup();
  const writeText = vi.fn(async () => undefined);
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
  stub({ "GET /api/room/7": view({ viewer: { role: "judge", side: null, can: [] } }) });
  renderWithProviders(<DraftRoom matchId={7} />);
  const links = await screen.findByRole("region", { name: "Links" });
  const origin = window.location.origin;
  for (const url of [
    `${origin}/manager/decks/7?team=glimmer-gang`,
    `${origin}/manager/decks/7?team=funkenflug`,
    `${origin}/match/7`,
    `${origin}/overlay/timer?match=7`,
    `${origin}/overlay/timer-zahl?match=7`,
  ]) {
    expect(within(links).getByText(url)).toBeInTheDocument();
  }
  await user.click(within(links).getByRole("button", { name: "Link kopieren: OBS-Browserquelle: Timer, nur die Zahl" }));
  expect(writeText).toHaveBeenCalledWith(`${origin}/overlay/timer-zahl?match=7`);
});

test("a knockout still level after the last table is awarded to a team after confirming", async () => {
  const level = view({
    phase: "review",
    viewer: { role: "judge", side: null, can: ["award"] },
    decks: { a: slots("a"), b: slots("b") },
    roll: { rounds: [{ a: 17, b: 4 }], winner: "a" },
    tables: seated([[game(1, "a", "a", false), game(2, "b", "b", false)], [game(1, "b", "a", false), game(2, "a", "b", false)], [game(1, "a", "draw", true), game(2, "b", "draw", true)]], [true, true, true]),
    score: { a: 1, b: 1 },
  });
  const calls = stub({ "GET /api/room/7": level, "POST /api/room/7/finish": { ...level, seq: 9, phase: "finished", viewer: { ...level.viewer, can: [] } } });
  const user = userEvent.setup();
  renderWithProviders(<DraftRoom matchId={7} />);
  expect(await screen.findByRole("button", { name: "Glimmer Gang zusprechen" })).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Match abschließen" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Funkenflug Hamburg zusprechen" }));
  const dialog = await screen.findByRole("dialog", { name: "Match Funkenflug Hamburg zusprechen?" });
  await user.click(within(dialog).getByRole("button", { name: "Funkenflug Hamburg zusprechen" }));
  expect(posts(calls)).toEqual([{ method: "POST", url: "/api/room/7/finish", body: { award: "b" } }]);
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(screen.queryByRole("button", { name: /zusprechen/ })).not.toBeInTheDocument();
});

test("the judge still checks decks in the roll phase until the first roll", async () => {
  const roll = view({ phase: "roll", viewer: { role: "judge", side: null, can: ["approve", "reject"] }, decks: { a: slots("a", [{ status: "pending" }]), b: slots("b") } });
  stub({ "GET /api/room/7": roll });
  renderWithProviders(<DraftRoom matchId={7} />);
  expect(await screen.findByRole("button", { name: "Deck 1 von Glimmer Gang freigeben" })).toBeInTheDocument();
  act(() => FakeEventSource.last.emit("state", { ...roll, seq: 4, roll: { rounds: [{ a: 9 }], winner: null } }));
  await waitFor(() => expect(screen.queryByRole("region", { name: "Decks" })).not.toBeInTheDocument());
  expect(screen.getByRole("region", { name: "Würfeln" })).toHaveTextContent("9");
});

test("a stream the server refuses is reopened after a pause, and says so meanwhile", async () => {
  const calls = stub({ "GET /api/room/7": view() });
  renderWithProviders(<DraftRoom matchId={7} />);
  await screen.findByRole("region", { name: "Decks" });
  const first = FakeEventSource.last;
  act(() => first.fail());
  expect(screen.getByRole("status")).toHaveTextContent("Verbindung unterbrochen");
  await waitFor(() => expect(FakeEventSource.instances).toHaveLength(2), { timeout: 2500 });
  expect(calls.filter((c) => c.url === "/api/room/7").length).toBeGreaterThanOrEqual(2);
  act(() => FakeEventSource.last.open());
  expect(screen.queryByRole("status")).not.toBeInTheDocument();
});

test("a finished match shows no timer, not even to the judge", async () => {
  stub({
    "GET /api/room/7": view({ phase: "finished", viewer: { role: "judge", side: null, can: [] }, decks: { a: slots("a"), b: slots("b") } }),
    "GET /api/public/match/7/timer": timer({ elapsedMs: 20 * 60_000 }),
  });
  renderWithProviders(<DraftRoom matchId={7} />);
  await screen.findByRole("region", { name: "Links" });
  expect(screen.queryByRole("region", { name: "Match-Timer" })).not.toBeInTheDocument();
});

test("the judge corrects a decklist during the deck check; a team gets no such button", async () => {
  const user = userEvent.setup();
  const checking = (role: "judge" | "team") =>
    view({
      viewer: role === "judge" ? { role, side: null, can: ["approve", "reject"] } : { role, side: "a", can: [] },
      decks: { a: slots("a", [{ status: "approved", list: "4 Goofy - Ghost Huntr" }, {}, {}]), b: slots("b") },
    });
  const calls = stub({
    "GET /api/room/7": checking("judge"),
    "POST /api/room/7/decks/101/correct": (body: unknown) => {
      const { list } = body as { list: string };
      return view({
        seq: 4,
        viewer: { role: "judge", side: null, can: ["approve", "reject"] },
        decks: { a: slots("a", [{ status: "pending", list }, {}, {}]), b: slots("b") },
      });
    },
  });
  const first = renderWithProviders(<DraftRoom matchId={7} />);
  const deck = within(await screen.findByRole("group", { name: "Deck 1 von Glimmer Gang" }));
  await user.click(deck.getByRole("button", { name: "Deck 1 von Glimmer Gang korrigieren" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Deck 1 von Glimmer Gang korrigieren" }));
  const field = dialog.getByLabelText("Deckliste");
  expect(field).toHaveValue("4 Goofy - Ghost Huntr");
  // Nothing to save until the list differs.
  expect(dialog.getByRole("button", { name: "Korrektur speichern" })).toBeDisabled();
  await user.clear(field);
  await user.type(field, "4 Goofy - Ghost Hunter");
  await user.click(dialog.getByRole("button", { name: "Korrektur speichern" }));
  await waitFor(() => expect(posts(calls).at(-1)).toEqual({ method: "POST", url: "/api/room/7/decks/101/correct", body: { list: "4 Goofy - Ghost Hunter" } }));
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  const after = within(screen.getByRole("group", { name: "Deck 1 von Glimmer Gang" }));
  expect(after.getByText("Wartet auf Prüfung")).toBeInTheDocument();
  expect(after.getByText("4 Goofy - Ghost Hunter")).toBeInTheDocument();
  first.unmount();

  stub({ "GET /api/room/7": checking("team") });
  renderWithProviders(<DraftRoom matchId={7} />);
  await screen.findByRole("group", { name: "Deck 1 von Glimmer Gang" });
  expect(screen.queryByRole("button", { name: /korrigieren/ })).not.toBeInTheDocument();
});
