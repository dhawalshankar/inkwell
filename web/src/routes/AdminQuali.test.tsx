import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminPairing, AdminTournament, AdminTournamentDetail } from "../api/adminQuali";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const tournament: AdminTournament = {
  id: 1,
  slug: "qualifikation-saison-3",
  name: "Qualifikation Saison 3",
  seasonId: 2,
  seasonName: "Saison 3",
  startsAt: "2026-12-12T09:00:00Z",
  ratingSeasonId: null,
  ratingSeasonName: null,
  format: "legacy",
  registrationUntil: "2026-12-05T19:00:00Z",
  registrationOpen: true,
  public: true,
  roundsTotal: 3,
  roundMinutes: 60,
  info: "",
  status: "setup",
  currentRound: 0,
  participants: 2,
  pending: 1,
  createdAt: "2026-11-01T10:00:00Z",
  finishedAt: null,
};

const participants = [
  { id: 11, team: { slug: "wolkenschmiede-wuerzburg", name: "Wolkenschmiede Würzburg" }, seed: 1, checkedInAt: "2026-11-07T10:00:00Z", droppedAt: null, droppedAfter: null, players: 5, decks: 3 },
  { id: 12, team: { slug: "federkiel-freiburg", name: "Federkiel Freiburg" }, seed: 2, checkedInAt: null, droppedAt: null, droppedAfter: null, players: 5, decks: 3 },
];

function detail(over: Partial<AdminTournamentDetail> = {}): AdminTournamentDetail {
  return {
    tournament,
    participants,
    rounds: [],
    standings: [],
    registrations: [
      {
        id: 7,
        teamName: "Funkelfeder Fulda",
        email: "funkelfeder@example.org",
        managerName: "Fee Funkel",
        discord: "feefunkel",
        players: [
          { name: "Jakob Feder", nickname: "Jojo" },
          { name: "Lina Licht", nickname: null },
        ],
        status: "pending",
        createdAt: "2026-11-05T10:00:00Z",
        decidedAt: null,
        team: null,
      },
    ],
    rating: { locked: false, assignment: null },
    conflicts: 0,
    canStartRound: true,
    blocked: null,
    canFinish: false,
    ...over,
  };
}

const conflict: AdminPairing = {
  reportConflict: true,
  id: 31,
  table: 1,
  teamA: "Wolkenschmiede Würzburg",
  aParticipantId: 11,
  bParticipantId: 12,
  teamB: "Federkiel Freiburg",
  slugA: "wolkenschmiede-wuerzburg",
  slugB: "federkiel-freiburg",
  aGameWins: 0,
  bGameWins: 0,
  intentionalDraw: false,
  resultStatus: "conflict",
  outcome: null,
  matchId: null,
  draftPhase: null,
  spectator: null,
  reportA: { gamesA: 4, gamesB: 2, intentionalDraw: false, at: "2026-12-12T10:00:00Z" },
  reportB: { gamesA: 2, gamesB: 4, intentionalDraw: false, at: "2026-12-12T10:01:00Z" },
};

const player = (id: number, name: string, over: object = {}) => ({
  id, slug: `p${id}`, name, nickname: null, discord: null, photo: null, photoConsent: false, imported: false, aliases: [], erased: false,
  seasons: 1, games: 0, decks: 0, roster: null, seasonGames: 0, seasonPlayed: 0, ...over,
});
const players = [
  player(41, "Lina Licht", { roster: { teamId: 5, team: "Glimmer Gang", role: "player" } }),
  player(42, "Jakob Federmann", { nickname: "Jojo" }),
  player(43, "Jakob Feder", { erased: true }),
];
const teams = [
  { id: 5, slug: "glimmer-gang", name: "Glimmer Gang" },
  { id: 6, slug: "federkiel-freiburg", name: "Federkiel Freiburg" },
];

function fake(start: AdminTournamentDetail = detail()) {
  const calls: Call[] = [];
  let state = start;
  const json = (b: unknown, status = 200) => Response.json(b, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const sent = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method, url, body: sent });
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      if (url === "/api/admin/quali") return json({ tournaments: [state.tournament] });
      if (url === "/api/admin/quali/1") return json(state);
      if (url === "/api/admin/quali/registrations/7/approve") {
        state = { ...state, registrations: state.registrations.map((r) => ({ ...r, status: "approved" as const })) };
        return json({ team: { slug: "funkelfeder-fulda", name: "Funkelfeder Fulda" }, link: "https://liga.example/manager-signup#geheim", mailed: false });
      }
      if (url === "/api/admin/quali/participants/12/checkin") {
        state = { ...state, participants: state.participants.map((p) => (p.id === 12 ? { ...p, checkedInAt: "2026-11-08T10:00:00Z" } : p)) };
        return json(state);
      }
      if (url === "/api/admin/quali/1/rounds") {
        state = { ...state, tournament: { ...state.tournament, status: "running", currentRound: 1 } };
        return json(state);
      }
      if (url === "/api/admin/quali/pairings/31/result") {
        state = { ...state, conflicts: 0, rounds: state.rounds.map((r) => ({ ...r, pairings: r.pairings.map((p) => ({ ...p, resultStatus: "confirmed" as const, aGameWins: sent.gamesA, bGameWins: sent.gamesB })) })) };
        return json(state);
      }
      if (url === "/api/admin/teams") return json({ season: null, seasons: [], teams });
      if (url === "/api/admin/players") return json({ season: null, seasonImported: false, seasons: [], teams: [], minRoster: 3, maxRoster: 8, players });
      if (url === "/api/admin/seasons") return json({ seasons: [], sets: [] });
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });
const posts = (calls: Call[]) => calls.filter((c) => c.method === "POST");

test("/admin/qualifikation shows the tournament, its registrations and teams, under Spielbetrieb", async () => {
  fake();
  render("/admin/qualifikation");
  expect(await screen.findByRole("heading", { name: "Qualifikation Saison 3" })).toBeInTheDocument();
  const reg = screen.getByText("Funkelfeder Fulda").closest("tr")!;
  expect(within(reg).getByText("funkelfeder@example.org")).toBeInTheDocument();
  expect(within(reg).getByText("2 Personen")).toBeInTheDocument();
  expect(within(reg).getByText("Offen")).toBeInTheDocument();
  const federkiel = screen.getByText("Federkiel Freiburg").closest("tr")!;
  expect(within(federkiel).getByText("Nicht eingecheckt")).toBeInTheDocument();
  const nav = within(screen.getByRole("navigation", { name: "Verwaltung" }));
  expect(nav.getByRole("link", { name: "Qualifikation" })).toHaveAttribute("aria-current", "page");
});

test("approving a registration asks first and then shows the manager invite link", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render("/admin/qualifikation");
  await user.click(await screen.findByRole("button", { name: "Aktionen für die Anmeldung von Funkelfeder Fulda" }));
  await user.click(await screen.findByRole("menuitem", { name: "Annehmen" }));
  const confirm = within(await screen.findByRole("dialog", { name: "Funkelfeder Fulda annehmen?" }));
  await user.click(await confirm.findByRole("button", { name: "Annehmen" }));
  const invite = within(await screen.findByRole("dialog", { name: "Einladung als Manager" }));
  expect(invite.getByLabelText("Einladungslink")).toHaveValue("https://liga.example/manager-signup#geheim");
  expect(invite.getByText(/Ohne Mailversand/)).toBeInTheDocument();
  expect(posts(calls).map((c) => [c.url, c.body])).toEqual([["/api/admin/quali/registrations/7/approve", { teamId: null, players: [null, 41] }]]);
});

test("the admin picks a known team and says who each name is", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render("/admin/qualifikation");
  await user.click(await screen.findByRole("button", { name: "Aktionen für die Anmeldung von Funkelfeder Fulda" }));
  await user.click(await screen.findByRole("menuitem", { name: "Annehmen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Funkelfeder Fulda annehmen?" }));

  await user.click(await dialog.findByRole("combobox", { name: "Team" }));
  expect(screen.queryByRole("option", { name: "Federkiel Freiburg" })).not.toBeInTheDocument();
  await user.click(await screen.findByRole("option", { name: "Glimmer Gang" }));
  expect(dialog.getByText(/alles verwalten, was zu diesem Team gehört/)).toBeInTheDocument();

  expect(dialog.getByText("Ist Lina Licht")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Lina Licht doch neu anlegen" }));
  expect(dialog.queryByText("Ist Lina Licht")).not.toBeInTheDocument();

  await user.type(dialog.getByRole("combobox", { name: "Jakob Feder zuordnen" }), "jojo");
  await user.click(await dialog.findByRole("option", { name: "Jakob Federmann" }));
  expect(dialog.getByText("Ist Jakob Federmann")).toBeInTheDocument();

  await user.click(dialog.getByRole("button", { name: "Annehmen" }));
  expect(await screen.findByRole("dialog", { name: "Einladung als Manager" })).toBeInTheDocument();
  expect(posts(calls).map((c) => c.body)).toEqual([{ teamId: 5, players: [42, null] }]);
});

test("a team whose name only looks alike is pointed out, not picked", async () => {
  const start = detail();
  const calls = fake({ ...start, registrations: [{ ...start.registrations[0], teamName: "Glímmer Gang" }] });
  const user = userEvent.setup();
  render("/admin/qualifikation");
  await user.click(await screen.findByRole("button", { name: "Aktionen für die Anmeldung von Glímmer Gang" }));
  await user.click(await screen.findByRole("menuitem", { name: "Annehmen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Glímmer Gang annehmen?" }));
  expect(await dialog.findByText(/Team mit ähnlichem Namen: Glimmer Gang/)).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Annehmen" }));
  expect(await screen.findByRole("dialog", { name: "Einladung als Manager" })).toBeInTheDocument();
  expect(posts(calls).map((c) => c.body)).toEqual([{ teamId: null, players: [null, 41] }]);
});

test("an admin checks a team in and pairs the first round", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render("/admin/qualifikation");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Federkiel Freiburg" }));
  await user.click(await screen.findByRole("menuitem", { name: "Einchecken" }));
  expect(await within(screen.getByText("Federkiel Freiburg").closest("tr")!).findByText("Eingecheckt")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Runde 1 paaren" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Runde 1 paaren?" }));
  expect(dialog.getByText(/nicht eingecheckt sind/)).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Runde 1 paaren" }));
  expect(await screen.findByText("Runde 1 gepaart.")).toBeInTheDocument();
  expect(posts(calls).map((c) => [c.url, c.body])).toEqual([
    ["/api/admin/quali/participants/12/checkin", { checkedIn: true }],
    ["/api/admin/quali/1/rounds", {}],
  ]);
});

test("a conflict shows both reports, and the admin's result settles it", async () => {
  const calls = fake(
    detail({
      tournament: { ...tournament, status: "running", currentRound: 1 },
      rounds: [{ round: 1, status: "running", startedAt: "2026-12-12T09:00:00Z", timerEndsAt: null, pairings: [conflict] }],
      conflicts: 1,
      canStartRound: false,
      blocked: "open",
    }),
  );
  const user = userEvent.setup();
  render("/admin/qualifikation");
  expect(await screen.findByText("1 Ergebnis braucht eine Entscheidung.")).toBeInTheDocument();
  expect(screen.getByText("In der laufenden Runde fehlen noch Ergebnisse.")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Runde 2 paaren" })).toBeDisabled();
  expect(screen.getByText("Wolkenschmiede Würzburg: 4:2 · Federkiel Freiburg: 2:4")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Aktionen für Wolkenschmiede Würzburg gegen Federkiel Freiburg" }));
  await user.click(await screen.findByRole("menuitem", { name: "Ergebnis eintragen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Wolkenschmiede Würzburg gegen Federkiel Freiburg" }));
  expect(dialog.getByLabelText("Spiele Wolkenschmiede Würzburg")).toHaveValue(4);
  await user.clear(dialog.getByLabelText("Spiele Federkiel Freiburg"));
  await user.type(dialog.getByLabelText("Spiele Federkiel Freiburg"), "1");
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  expect(await screen.findByText("Ergebnis gespeichert.")).toBeInTheDocument();
  expect(posts(calls).at(-1)).toEqual({ method: "POST", url: "/api/admin/quali/pairings/31/result", body: { gamesA: 4, gamesB: 1, intentionalDraw: false } });
});
