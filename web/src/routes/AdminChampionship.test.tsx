import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminChampionship, ChampionshipKnockout } from "../api/adminChampionship";
import type { AdminPlayoffs } from "../api/adminPlayoffs";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const season = { id: 4, name: "Saison 4", current: true };
const team = (slug: string, name: string) => ({ slug, name });
const teams = [team("eins", "Eins"), team("zwei", "Zwei"), team("drei", "Drei"), team("vier", "Vier"), team("fuenf", "Fünf")];
const table = teams.map((x, i) => ({ ...x, rank: i + 1, played: 4, points: 12 - 3 * i, matchDiff: 16 - 8 * i, gameDiff: 32 - 16 * i, unresolved: false }));

function knockout(id: number, stage: "semi1" | "semi2" | "final", a: number, b: number, more: Partial<ChampionshipKnockout> = {}): ChampionshipKnockout {
  return {
    id,
    stage,
    teamA: teams[a],
    teamB: teams[b],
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
    revision: 0,
    decidedBy: "",
    started: false,
    ...more,
  };
}

function championship(more: Partial<AdminChampionship> = {}): AdminChampionship {
  return {
    seeded: false,
    frozenAt: null,
    semisOn: "2027-11-27",
    finalOn: "2027-11-28",
    makeupsEnd: "2027-11-21",
    table,
    held: 0,
    open: 0,
    proposal: [
      { home: teams[0], away: teams[3] },
      { home: teams[1], away: teams[2] },
    ],
    seedBlock: null,
    semi1: null,
    semi2: null,
    final: null,
    seedingChanged: false,
    finalStale: false,
    advanceBlock: "unseeded",
    canSeed: true,
    canAdvance: false,
    canDiscard: false,
    champion: null,
    ...more,
  };
}

function data(c: AdminChampionship): AdminPlayoffs {
  return {
    season,
    seasons: [season],
    divisions: [],
    relegation: {
      available: false,
      complete: false,
      openMatches: 0,
      directMoves: 0,
      div1: { upper: null, lower: null, match: null, canCreate: false },
      qualifier: { team: null, qualifiers: [], match: null, canCreate: false, winner: null },
      outcome: null,
    },
    championship: c,
  };
}

function fake(body: AdminPlayoffs) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ method, url, body: init?.body ? JSON.parse(init.body as string) : undefined });
      if (url.startsWith("/api/admin/playoffs")) return Response.json(body);
      if (url === "/api/auth/me") return Response.json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  return calls;
}

const render = () => renderWithProviders(<App />, { route: "/admin/playoffs" });

test("a dach2027 season freezes Liga 1 and seeds the semis it was shown, without relegation or third place", async () => {
  const calls = fake(data(championship()));
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Meisterschaft Liga 1")).toBeInTheDocument();
  expect(screen.getByText("Halbfinals am 27. November 2027, Finale am 28. November 2027.")).toBeInTheDocument();
  expect(screen.getByText("1. Eins · 12 Punkte · Matches +16 · Spiele +32")).toBeInTheDocument();
  expect(screen.queryByText("Relegation")).not.toBeInTheDocument();
  expect(screen.queryByText("Spiel um Platz 3")).not.toBeInTheDocument();
  expect(screen.getByText(/Die Relegationen stehen unter Saisonübergang/)).toBeInTheDocument();
  expect(screen.queryByText(/Finale und Spiel um Platz 3 aus den Halbfinals/)).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Finale setzen" })).toBeDisabled();

  await user.click(screen.getByRole("button", { name: "Tabelle einfrieren und Halbfinals setzen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Tabelle einfrieren und Halbfinals setzen?" }));
  expect(dialog.getByText("Halbfinale 1: Eins – Vier")).toBeInTheDocument();
  expect(dialog.getByText("Halbfinale 2: Zwei – Drei")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Tabelle einfrieren und Halbfinals setzen" }));
  await vi.waitFor(() => expect(calls.find((c) => c.method === "POST")).toBeDefined());
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/playoffs/championship/seed",
    body: { season: 4, pairings: [{ home: "eins", away: "vier" }, { home: "zwei", away: "drei" }] },
  });
});

test("seeding waits for the makeup week", async () => {
  fake(data(championship({ seedBlock: "makeups", canSeed: false, proposal: null })));
  render();
  expect(await screen.findByText("Die Tabelle wird erst nach der Nachholwoche eingefroren (bis 21. November 2027).")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Tabelle einfrieren und Halbfinals setzen" })).toBeDisabled();
});

test("the final is drawn from the semis' confirmed revisions", async () => {
  const played = { hasResult: true, published: true, started: true, blocked: "result" as const };
  const calls = fake(
    data(
      championship({
        seeded: true,
        seedBlock: "seeded",
        advanceBlock: null,
        canSeed: false,
        canAdvance: true,
        semi1: knockout(11, "semi1", 0, 3, { ...played, scoreA: 1, scoreB: 3, winner: "b", revision: 2, decidedBy: "tables" }),
        semi2: knockout(12, "semi2", 1, 2, { ...played, scoreA: 2, scoreB: 2, winner: "a", revision: 1, decidedBy: "captain" }),
      }),
    ),
  );
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Kapitäns-Bo1")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Halbfinals zurückziehen" })).toBeDisabled();
  await user.click(screen.getByRole("button", { name: "Finale setzen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Finale setzen?" }));
  expect(dialog.getByText("Finale: Vier – Zwei")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Finale setzen" }));
  await vi.waitFor(() => expect(calls.find((c) => c.method === "POST")).toBeDefined());
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/playoffs/championship/advance",
    body: { season: 4, semi1Revision: 2, semi2Revision: 1 },
  });
});
