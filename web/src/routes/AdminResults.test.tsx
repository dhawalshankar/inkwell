import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminResult, AdminResults, ResultRow } from "../api/adminResults";
import { renderWithProviders } from "../test/render";
import { canAddDecider, emptyTable, fromMatch, score } from "./admin/results/form";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];

const drachen = { id: 1, name: "Drachen", slug: "drachen" };
const eulen = { id: 2, name: "Eulen", slug: "eulen" };

const row = (r: Partial<ResultRow> & Pick<ResultRow, "id">): ResultRow => ({
  stage: "regular",
  stageLabel: null,
  matchdayNo: 1,
  division: 1,
  teamA: drachen,
  teamB: eulen,
  scheduledAt: "2026-09-10T17:30:00Z",
  published: false,
  hasResult: false,
  isLive: false,
  imported: false,
  gamesA: 0,
  gamesB: 0,
  official: false,
  todo: null,
  ...r,
});

const match = (m: Partial<AdminResult> = {}): AdminResult => ({
  id: 1,
  season: { id: 3, name: "Saison 3" },
  stage: "regular",
  stageLabel: null,
  knockout: false,
  matchday: { id: 1, season: 3, no: 1, dateFrom: "2026-09-07", dateTo: "2026-09-20", setNo: null },
  division: 1,
  scheduledAt: "2026-09-10T17:30:00Z",
  teamA: {
    ...drachen,
    players: [
      { id: 1, name: "Ada", role: "captain" },
      { id: 2, name: "Bo", role: "player" },
      { id: 4, name: "Dana", role: "sub" },
    ],
  },
  teamB: {
    ...eulen,
    players: [
      { id: 5, name: "Eli", role: "captain" },
      { id: 6, name: "Fe", role: "player" },
    ],
  },
  published: false,
  hasResult: false,
  isLive: false,
  imported: false,
  scoreA: null,
  scoreB: null,
  tables: [],
  decks: { a: [{ id: 1, slot: 1, playerId: 1, player: "Ada", name: null, inks: "amber_steel" }], b: [] },
  roomSeated: false,
  followed: false,
  format: "legacy",
  dachRevision: null,
  dachCorrection: false,
  ...m,
});

// fakeResults answers the auth and results API and records every call; a
// save fails with saveError when one is given.
function fakeResults({
  saveError,
  reopenError,
  initial,
}: { saveError?: { message: string; field: string }; reopenError?: { message: string; field: string }; initial?: Partial<AdminResult> } = {}) {
  const calls: Call[] = [];
  const current = match(initial);
  const list: AdminResults = {
    season: seasons[0],
    seasons,
    status: "alle",
    counts: { open: 1, unpublished: 1, all: 3 },
    matches: [
      row({ id: 1, todo: "open" }),
      row({ id: 3, todo: "unpublished", hasResult: true, gamesA: 4, gamesB: 2, matchdayNo: 2 }),
      row({ id: 2, stage: "final", stageLabel: "Finale", matchdayNo: null, scheduledAt: "2026-12-01T18:30:00Z" }),
    ],
  };
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      const path = url.replace(/\?.*/, "");
      if (path === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      if (method === "GET" && path === "/api/admin/results") {
        const status = new URL(url, "http://x").searchParams.get("status");
        if (status === "offen") return json({ ...list, status, matches: list.matches.filter((m) => m.todo === "open") });
        return json(list);
      }
      if (method === "GET" && path === "/api/admin/results/1") return json(current);
      if (method === "POST" && path === "/api/admin/results/1/live") {
        Object.assign(current, { isLive: body.live, published: body.live || current.hasResult ? current.published : false });
        return json(current);
      }
      if (method === "POST" && path === "/api/admin/results/1/reopen") {
        if (reopenError) {
          Object.assign(current, { dachRevision: 2 });
          return json({ error: { code: "conflict", ...reopenError } }, 409);
        }
        Object.assign(current, { hasResult: false, published: false, dachRevision: null, dachCorrection: false });
        return json(current);
      }
      if (method === "POST" && path === "/api/admin/results/1") {
        if (saveError) return json({ error: { code: "bad_request", ...saveError } }, 400);
        Object.assign(current, { tables: body.tables, scoreA: body.scoreA, scoreB: body.scoreB, hasResult: body.complete });
        return json(current);
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });

async function pick(user: ReturnType<typeof userEvent.setup>, scope: ReturnType<typeof within>, label: string, option: string) {
  await user.click(scope.getByLabelText(label));
  await user.click(await screen.findByRole("option", { name: option }));
}

test("/admin/ergebnisse lists what needs doing first and filters in the URL", async () => {
  const calls = fakeResults();
  const user = userEvent.setup();
  render("/admin/ergebnisse");
  const rows = (await screen.findAllByRole("link", { name: /bearbeiten$/ })).map((a) => a.closest("tr")!);
  expect(rows).toHaveLength(3);
  expect(within(rows[0]).getByText("Ergebnis fehlt")).toBeInTheDocument();
  expect(within(rows[1]).getByText("Nicht veröffentlicht")).toBeInTheDocument();
  expect(within(rows[1]).getByText("4:2")).toBeInTheDocument();
  expect(within(rows[2]).getByText(/Finale/)).toBeInTheDocument();
  expect(within(rows[0]).getByRole("link")).toHaveAttribute("href", "/admin/ergebnisse/1");

  await user.click(screen.getByLabelText("Zeigen"));
  await user.click(await screen.findByRole("option", { name: "Ohne Ergebnis (1)" }));
  await vi.waitFor(() => expect(screen.getAllByRole("link", { name: /bearbeiten$/ })).toHaveLength(1));
  expect(calls.some((c) => c.url === "/api/admin/results?status=offen")).toBe(true);
});

test("filling a table and saving sends the whole result", async () => {
  const calls = fakeResults();
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  const table = within(await screen.findByRole("region", { name: "Tisch 1" }));

  // The deck brings its player and inks along.
  await pick(user, table, "Deck Drachen", "1. Ada · Amber / Steel");
  expect(table.getByLabelText("Spieler Drachen")).toHaveTextContent("Ada (Captain)");
  await pick(user, table, "Spieler Eulen", "Eli (Captain)");
  await user.click(within(table.getByRole("group", { name: /Farben Eulen/ })).getByRole("button", { name: "Ruby" }));
  await user.click(within(table.getByRole("radiogroup", { name: "Sieger Game 1" })).getByRole("radio", { name: "Drachen" }));
  await user.click(within(table.getByRole("radiogroup", { name: "Sieger Game 2" })).getByRole("radio", { name: "Unentschieden" }));
  expect(screen.getByRole("status", { name: "Stand" })).toHaveTextContent("1:0");
  expect(screen.getByText("Ungespeicherte Änderungen")).toBeInTheDocument();
  await user.click(screen.getByRole("checkbox", { name: /Ergebnis vollständig/ }));
  await user.click(screen.getByRole("button", { name: "Speichern" }));

  expect(await screen.findByText("Ergebnis gespeichert")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    tables: [
      {
        tableNo: 1,
        playerA: 1,
        playerB: 5,
        inkA: "amber_steel",
        inkB: "ruby",
        deckA: 1,
        deckB: null,
        games: [
          { gameNo: 1, winner: "a", overtime: false, awarded: false, aOnPlay: null },
          { gameNo: 2, winner: "draw", overtime: true, awarded: false, aOnPlay: null },
        ],
      },
    ],
    scoreA: null,
    scoreB: null,
    complete: true,
  });
  await vi.waitFor(() => expect(screen.queryByText("Ungespeicherte Änderungen")).not.toBeInTheDocument());
});

test("another player drops a deck that isn't theirs, as the server refuses that pair", async () => {
  fakeResults();
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  const table = within(await screen.findByRole("region", { name: "Tisch 1" }));
  await pick(user, table, "Deck Drachen", "1. Ada · Amber / Steel");
  await pick(user, table, "Spieler Drachen", "Bo");
  expect(table.getByLabelText("Deck Drachen")).toHaveTextContent("Kein Deck");
});

test("a server error about a field shows under it, in the right table", async () => {
  fakeResults({ saveError: { message: "Diese Person steht nicht im Kader dieses Teams.", field: "tables.0.playerB" } });
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  // Table 1 stays empty, so table 2 is the first one sent.
  const table2 = within(await screen.findByRole("region", { name: "Tisch 2" }));
  await pick(user, table2, "Spieler Eulen", "Fe");
  await user.click(screen.getByRole("button", { name: "Speichern" }));
  expect(await table2.findByText("Diese Person steht nicht im Kader dieses Teams.")).toBeInTheDocument();
  expect(within(screen.getByRole("region", { name: "Tisch 1" })).queryByRole("alert")).not.toBeInTheDocument();
});

test("ending live without a result says the match is no longer published", async () => {
  const calls = fakeResults({ initial: { isLive: true, published: true } });
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  await user.click(await screen.findByRole("button", { name: "Weitere Aktionen" }));
  await user.click(await screen.findByRole("menuitem", { name: /^Live beenden/ }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/results/1/live")).toBe(true));
  expect(await screen.findByText("Live beendet. Ohne Ergebnis ist das Match nicht mehr veröffentlicht.")).toBeInTheDocument();
});

test("a match the draft room holds, and a semi a final follows, say what the editor can still do", async () => {
  fakeResults({ initial: { isLive: true, published: true, roomSeated: true, followed: true, stage: "semi1", knockout: true } });
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  expect(await screen.findByText(/laufen im Draft-Raum/)).toBeInTheDocument();
  expect(screen.getByText(/deshalb bleibt der Sieger/)).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Weitere Aktionen" }));
  expect(await screen.findByRole("menuitem", { name: /^Ergebnis zurücksetzen/ })).toHaveAttribute("aria-disabled", "true");
});

const duel: Partial<AdminResult> = { format: "dach2027", hasResult: true, published: true, dachRevision: 1, season: { id: 4, name: "Saison 4" } };

test("a duel's result is only reopened, with a reason and the revision the admin saw", async () => {
  const calls = fakeResults({ initial: duel });
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  expect(await screen.findByText(/entsteht im Duell-Raum/)).toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Tisch 1" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Speichern" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Weitere Aktionen" })).not.toBeInTheDocument();

  await user.click(screen.getByRole("button", { name: "Ergebnis wieder öffnen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Ergebnis (Stand 1) wieder öffnen?" }));
  expect(dialog.getByRole("button", { name: "Wieder öffnen" })).toBeDisabled();
  await user.type(dialog.getByLabelText("Grund"), "  Einspruch Team B ");
  await user.click(dialog.getByRole("button", { name: "Wieder öffnen" }));

  expect(await screen.findByText("Ergebnis wieder geöffnet")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/results/1/reopen",
    body: { revision: 1, reason: "Einspruch Team B" },
  });
  await vi.waitFor(() => expect(screen.queryByRole("button", { name: "Ergebnis wieder öffnen" })).not.toBeInTheDocument());
  expect(screen.getByText(/noch ist keins veröffentlicht/)).toBeInTheDocument();
});

test("a reopen refused as outdated shows why and reloads the match", async () => {
  const calls = fakeResults({
    initial: duel,
    reopenError: { message: "Dieser Ergebnisstand ist nicht mehr der aktuelle. Lade die Seite neu.", field: "revision" },
  });
  const user = userEvent.setup();
  render("/admin/ergebnisse/1");
  await user.click(await screen.findByRole("button", { name: "Ergebnis wieder öffnen" }));
  const dialog = within(await screen.findByRole("dialog"));
  await user.type(dialog.getByLabelText("Grund"), "Einspruch");
  await user.click(dialog.getByRole("button", { name: "Wieder öffnen" }));
  expect(await dialog.findByText(/nicht mehr der aktuelle/)).toBeInTheDocument();
  expect(dialog.getByRole("button", { name: "Wieder öffnen" })).toBeDisabled();
  await vi.waitFor(() => expect(calls.filter((c) => c.method === "GET" && c.url === "/api/admin/results/1")).toHaveLength(2));
  expect(await screen.findByText("Stand 2")).toBeInTheDocument();
});

test("the running score and deciders follow the server's rules", () => {
  const form = fromMatch(match({ knockout: true }));
  expect(canAddDecider(form, true)).toBe(false);
  form.tables[0].games[0].winner = "a";
  form.tables[1].games[0].winner = "b";
  expect(score(form)).toEqual({ a: 1, b: 1, official: false });
  expect(canAddDecider(form, true)).toBe(true);
  expect(canAddDecider(form, false)).toBe(false);
  form.tables.push(emptyTable(4));
  expect(form.tables[3].games).toHaveLength(1);
  expect(canAddDecider(form, true)).toBe(false);
  form.scoreA = "3";
  expect(score(form)).toEqual({ a: 1, b: 1, official: false });
  form.scoreB = "0";
  expect(score(form)).toEqual({ a: 3, b: 0, official: true });
});
