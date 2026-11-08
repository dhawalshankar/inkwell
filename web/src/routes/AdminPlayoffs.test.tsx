import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminKnockout, AdminPlayoffs, PlayoffDivision } from "../api/adminPlayoffs";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];

const team = (slug: string, name: string) => ({ slug, name });
const seeds = [
  { rank: 1, ...team("nachtfalter", "Nachtfalter"), points: 21 },
  { rank: 2, ...team("funkenflug", "Funkenflug"), points: 18 },
  { rank: 3, ...team("mondlicht", "Mondlicht"), points: 15 },
  { rank: 4, ...team("laternen", "Laternen"), points: 12 },
];

function knockout(id: number, stage: AdminKnockout["stage"], a: number, b: number, more: Partial<AdminKnockout> = {}): AdminKnockout {
  return {
    id,
    stage,
    teamA: team(seeds[a].slug, seeds[a].name),
    teamB: team(seeds[b].slug, seeds[b].name),
    scheduledAt: null,
    localDate: null,
    isLive: false,
    hasResult: false,
    published: false,
    scoreA: null,
    scoreB: null,
    winner: null,
    deciders: 0,
    games: 0,
    imported: false,
    blocked: null,
    ...more,
  };
}

const played = { hasResult: true, published: true, scoreA: 4, scoreB: 2, winner: "a" as const, games: 6, blocked: "result" as const };

function division(more: Partial<PlayoffDivision> = {}): PlayoffDivision {
  return { division: 1, complete: true, openMatches: 0, seeds, semi1: null, semi2: null, final: null, third: null, canSeed: true, canAdvance: false, advanceBlocked: null, ...more };
}

function playoffs(divisions: PlayoffDivision[], relegation: Partial<AdminPlayoffs["relegation"]> = {}): AdminPlayoffs {
  return {
    season: seasons[0],
    seasons,
    divisions,
    relegation: {
      available: true,
      complete: true,
      openMatches: 0,
      directMoves: 2,
      div1: { upper: { rank: 8, ...team("schatten", "Schattenweber"), points: 7 }, lower: { rank: 3, ...team("rubin", "Rubinrot"), points: 16 }, match: null, canCreate: true },
      qualifier: { team: { rank: 8, ...team("kobolde", "Kartenkobolde"), points: 6 }, qualifiers: [], match: null, canCreate: false },
      ...relegation,
    },
  };
}

function fakePlayoffs(data: AdminPlayoffs) {
  const calls: Call[] = [];
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (method === "GET" && url.startsWith("/api/admin/playoffs")) return json(data);
      if (method === "POST" && url.startsWith("/api/admin/playoffs/")) {
        if (url.endsWith("/delete")) return new Response(null, { status: 204 });
        return json(data);
      }
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route = "/admin/playoffs") => renderWithProviders(<App />, { route });

test("a running season can be seeded provisionally; the final waits for the semis", async () => {
  const calls = fakePlayoffs(playoffs([division({ complete: false, openMatches: 12 })]));
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("1. Nachtfalter · 21 Punkte")).toBeInTheDocument();
  expect(screen.getByText(/12 Spiele haben noch kein veröffentlichtes Ergebnis/)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Playoffs" })).toHaveAttribute("aria-current", "page");
  expect(screen.getByRole("button", { name: "Finale und Spiel um Platz 3 setzen" })).toBeDisabled();

  await user.click(screen.getByRole("button", { name: "Halbfinale setzen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Halbfinale in Division 1 setzen?" }));
  expect(dialog.getByText("Halbfinale 1: Nachtfalter – Laternen")).toBeInTheDocument();
  expect(dialog.getByText("Halbfinale 2: Funkenflug – Mondlicht")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Halbfinale setzen" }));
  await vi.waitFor(() => expect(calls.find((c) => c.method === "POST")).toBeDefined());
  expect(calls.find((c) => c.method === "POST")).toEqual({ method: "POST", url: "/api/admin/playoffs/seed", body: { season: 3, division: 1 } });
  expect(await screen.findByText("Halbfinale gesetzt")).toBeInTheDocument();
});

test("played semis lead to the final; their results are entered elsewhere and they stay", async () => {
  const calls = fakePlayoffs(
    playoffs([
      division({
        semi1: knockout(11, "semi1", 0, 3, { ...played, blocked: "result" }),
        semi2: knockout(12, "semi2", 1, 2, { ...played, winner: "b", scoreA: 3, scoreB: 4, deciders: 1 }),
        canSeed: false,
        canAdvance: true,
      }),
    ]),
  );
  const user = userEvent.setup();
  render();
  expect(await screen.findByRole("button", { name: "Halbfinale setzen" })).toBeDisabled();
  expect(screen.getByText("4:2")).toBeInTheDocument();
  expect(screen.getByText("mit Entscheidungstisch")).toBeInTheDocument();
  const links = screen.getAllByRole("link", { name: "Ergebnis eintragen" });
  expect(links[0]).toHaveAttribute("href", "/admin/ergebnisse/11");

  await user.click(screen.getByRole("button", { name: "Aktionen für Halbfinale 1" }));
  expect(await screen.findByRole("menuitem", { name: /^Löschen.*schon Spiele/ })).toHaveAttribute("aria-disabled", "true");
  await user.keyboard("{Escape}");

  await user.click(screen.getByRole("button", { name: "Finale und Spiel um Platz 3 setzen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/playoffs/advance")).toBe(true));
  expect(calls.find((c) => c.url === "/api/admin/playoffs/advance")?.body).toEqual({ season: 3, division: 1 });
});

test("the final waits until both semis' results are published", async () => {
  fakePlayoffs(
    playoffs([
      division({
        semi1: knockout(11, "semi1", 0, 3, played),
        semi2: knockout(12, "semi2", 1, 2, { ...played, published: false }),
        canSeed: false,
        advanceBlocked: "unpublished",
      }),
    ]),
  );
  render();
  expect(await screen.findByRole("button", { name: "Finale und Spiel um Platz 3 setzen" })).toBeDisabled();
  expect(screen.getByText("Beide Halbfinals brauchen ein veröffentlichtes Ergebnis.")).toBeInTheDocument();
});

test("an unplayed match gets a date and can be deleted", async () => {
  const calls = fakePlayoffs(playoffs([division({ semi1: knockout(11, "semi1", 0, 3), semi2: knockout(12, "semi2", 1, 2, { localDate: "2027-01-10T19:30", scheduledAt: "2027-01-10T18:30:00Z" }), canSeed: false })]));
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("button", { name: "Aktionen für Halbfinale 1" }));
  await user.click(await screen.findByRole("menuitem", { name: "Termin setzen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Termin für Halbfinale 1" }));
  await user.type(dialog.getByLabelText("Datum und Uhrzeit"), "2027-01-11T19:30");
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/playoffs/11")).toBe(true));
  expect(calls.find((c) => c.url === "/api/admin/playoffs/11")?.body).toEqual({ scheduledAt: "2027-01-11T19:30" });

  await user.click(screen.getByRole("button", { name: "Aktionen für Halbfinale 2" }));
  await user.click(await screen.findByRole("menuitem", { name: "Löschen" }));
  await user.click(within(await screen.findByRole("dialog", { name: "Halbfinale 2 löschen?" })).getByRole("button", { name: "Löschen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/playoffs/12/delete")).toBe(true));
});

test("relegation follows the plan and asks for a qualifier team", async () => {
  const calls = fakePlayoffs(playoffs([division()]));
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Schattenweber (Division 1, Platz 8)")).toBeInTheDocument();
  expect(screen.getByText("Rubinrot (Division 2, Platz 3)")).toBeInTheDocument();
  expect(screen.getByText("Noch kein Quali-Team eingetragen.")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Quali-Team unter Teams eintragen" })).toHaveAttribute("href", "/admin/teams");
  expect(screen.getByRole("button", { name: "Quali-Relegation ansetzen" })).toBeDisabled();

  await user.click(screen.getByRole("button", { name: "Relegation ansetzen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/playoffs/relegation")).toBe(true));
  expect(calls.find((c) => c.url === "/api/admin/playoffs/relegation")?.body).toEqual({ season: 3, kind: "div1" });
});
