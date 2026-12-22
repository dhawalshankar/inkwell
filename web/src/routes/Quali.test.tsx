import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { Pairing, Standing, Tournament, TournamentCurrent, TournamentDecks, TournamentTeam } from "../api/quali";
import { renderWithProviders } from "../test/render";
import { fullSite, stubAPI } from "../test/stubAPI";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const tournament: Tournament = {
  id: 1,
  name: "Qualifikation Saison 3",
  slug: "qualifikation-saison-3",
  status: "setup",
  currentRound: 0,
  roundsTotal: 3,
  gamesPerMatch: 6,
  ratingSeasonId: null,
  format: "legacy",
  publicVisible: true,
  timerEndsAt: null,
  decksPublished: false,
  seasonName: "Saison 3",
  startsAt: "2026-12-12T09:00:00Z",
  registrationUntil: "2099-12-05T19:00:00Z",
  registrationOpen: true,
  roundMinutes: 60,
  info: null,
  participants: 2,
};

function standing(id: number, name: string, over: Partial<Standing> = {}): Standing {
  return {
    id,
    name,
    slug: name.toLowerCase().replace(/ /g, "-"),
    seed: id,
    rank: id,
    wins: 0,
    losses: 0,
    draws: 0,
    byes: 0,
    matchPoints: 0,
    omw: 1 / 3,
    gw: 1 / 3,
    ogw: 1 / 3,
    played: 0,
    dropped: false,
    logoUrl: null,
    gamesWon: 0,
    gamesPlayed: 0,
    checkedIn: true,
    ...over,
  };
}

function pairing(id: number, over: Partial<Pairing> = {}): Pairing {
  return {
    reportConflict: false,
    id,
    table: 1,
    teamA: "Wolkenschmiede Würzburg",
    aParticipantId: 1,
    bParticipantId: 2,
    teamB: "Federkiel Freiburg",
    slugA: "wolkenschmiede-wuerzburg",
    slugB: "federkiel-freiburg",
    aGameWins: 0,
    bGameWins: 0,
    intentionalDraw: false,
    resultStatus: "pending",
    outcome: null,
    matchId: null,
    draftPhase: null,
    spectator: null,
    ...over,
  };
}

const setup: TournamentCurrent = {
  tournament,
  standings: [standing(2, "Federkiel Freiburg"), standing(1, "Wolkenschmiede Würzburg")],
  rounds: [],
};

const running: TournamentCurrent = {
  tournament: { ...tournament, status: "running", currentRound: 2, timerEndsAt: Date.parse("2026-12-12T11:30:00Z") },
  standings: [
    standing(1, "Wolkenschmiede Würzburg", { rank: 1, wins: 1, matchPoints: 3, played: 1, omw: 0.5, gw: 0.6667, ogw: 0.4 }),
    standing(2, "Federkiel Freiburg", { rank: 2, losses: 1, played: 1, dropped: true }),
  ],
  rounds: [
    { round: 1, status: "complete", startedAt: "2026-12-12T09:00:00Z", timerEndsAt: null, pairings: [pairing(1, { aGameWins: 4, bGameWins: 2, resultStatus: "confirmed", outcome: "a" })] },
    {
      round: 2,
      status: "running",
      startedAt: "2026-12-12T10:30:00Z",
      timerEndsAt: Date.parse("2026-12-12T11:30:00Z"),
      pairings: [pairing(2, { resultStatus: "conflict", reportConflict: true })],
    },
  ],
};

const render = (route: string) => renderWithProviders(<App />, { route });

test("/qualifikation names no format and no single place under the 2027 concept", async () => {
  stubAPI({ "/api/public/tournament-current": { ...setup, tournament: { ...tournament, format: "dach2027" } } });
  render("/qualifikation");
  expect(await screen.findByText("Plätze in Division 2 der kommenden Saison")).toBeInTheDocument();
  expect(screen.getByText(/Die besten steigen direkt in Division 2 auf/)).toBeInTheDocument();
  expect(screen.getByText("Noch nicht entschieden")).toBeInTheDocument();
  expect(screen.getByText("Wie gespielt wird, hat der Ligarat noch nicht entschieden.")).toBeInTheDocument();
  expect(screen.queryByText(/drei Tische mit je zwei Spielen|Relegationsplatz|Swiss|OMW|60 Minuten/)).not.toBeInTheDocument();
});

test("/quali-turnier names no format before a 2027 qualifier starts", async () => {
  stubAPI({ "/api/public/tournament-current": { ...setup, tournament: { ...tournament, format: "dach2027" } } });
  render("/quali-turnier");
  expect(await screen.findByText("Noch nicht gestartet")).toBeInTheDocument();
  expect(screen.getByText("Wie gespielt wird, hat der Ligarat noch nicht entschieden.")).toBeInTheDocument();
  expect(screen.queryByText(/Swiss|OMW, dann/)).not.toBeInTheDocument();
});

test("/qualifikation shows dates, status and the teams, and links to the registration while it's open", async () => {
  stubAPI({ "/api/public/tournament-current": setup });
  render("/qualifikation");
  expect(await screen.findByRole("heading", { name: "Qualifikation Saison 3" })).toBeInTheDocument();
  expect(screen.getByText("Anmeldung & Vorbereitung")).toBeInTheDocument();
  expect(screen.getByText("Swiss über 3 Runden")).toBeInTheDocument();
  expect(screen.getByText("60 Minuten")).toBeInTheDocument();
  expect(screen.getByText("den Relegationsplatz in Saison 3")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Zur Anmeldung" })).toHaveAttribute("href", "/qualifikation/anmelden");
  const teams = within(screen.getByRole("heading", { name: "Angemeldete Teams" }).parentElement!);
  expect(teams.getAllByRole("link").map((l) => l.textContent)).toEqual(["Wolkenschmiede Würzburg", "Federkiel Freiburg"]);
});

test("/qualifikation without a tournament says so, and the registration is closed past the deadline", async () => {
  stubAPI({ "/api/public/tournament-current": { tournament: null, standings: [], rounds: [] } });
  render("/qualifikation");
  expect(await screen.findByText("Gerade ist kein Qualifikationsturnier geplant.")).toBeInTheDocument();
  vi.unstubAllGlobals();
  stubAPI({ "/api/public/tournament-current": { ...setup, tournament: { ...tournament, registrationUntil: "2020-01-01T00:00:00Z" } } });
  render("/qualifikation/anmelden");
  expect(await screen.findByText("Für das Turnier kann sich gerade kein Team anmelden.")).toBeInTheDocument();
});

test("the registration sends team, contact and 5 to 8 players, and shows the API's field errors", async () => {
  const user = userEvent.setup();
  const sent: unknown[] = [];
  let fail = true;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === "/api/public/tournament-current") return Response.json(setup);
      if (url === "/api/quali/register") {
        sent.push(JSON.parse(String(init?.body)));
        if (fail) {
          fail = false;
          return Response.json({ error: { code: "bad_request", message: "Gib einen Namen an.", field: "players.4.name" } }, { status: 400 });
        }
        return Response.json({ ok: true });
      }
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  render("/qualifikation/anmelden");
  const fill = async (el: HTMLElement, text: string) => {
    await user.click(el);
    await user.paste(text);
  };
  await fill(await screen.findByLabelText("Teamname"), "Funkelfeder Fulda");
  await fill(screen.getByLabelText("Name der Kontaktperson"), "Jo Beispiel");
  await fill(screen.getByLabelText("E-Mail-Adresse"), "jo@example.org");
  expect(screen.getAllByLabelText(/^Name \d$/)).toHaveLength(5);
  expect(screen.getByRole("button", { name: "Person 1 entfernen" })).toBeDisabled();
  for (let i = 1; i <= 4; i++) await fill(screen.getByLabelText(`Name ${i}`), `Person ${i}`);
  await fill(screen.getByLabelText("Spitzname 1 (optional)"), "Eins");
  await user.click(screen.getByRole("button", { name: "Anmeldung absenden" }));
  expect(await screen.findByText("Gib einen Namen an.")).toBeInTheDocument();

  await user.click(screen.getByRole("button", { name: "Person hinzufügen" }));
  await fill(screen.getByLabelText("Name 5"), "Person 5");
  await fill(screen.getByLabelText("Name 6"), "Person 6");
  await user.click(screen.getByRole("button", { name: "Anmeldung absenden" }));
  expect(await screen.findByText("Anmeldung eingegangen")).toBeInTheDocument();
  expect(sent[1]).toEqual({
    teamName: "Funkelfeder Fulda",
    managerName: "Jo Beispiel",
    email: "jo@example.org",
    discordUsername: "",
    website: "",
    players: [
      { name: "Person 1", nickname: "Eins" },
      { name: "Person 2", nickname: null },
      { name: "Person 3", nickname: null },
      { name: "Person 4", nickname: null },
      { name: "Person 5", nickname: null },
      { name: "Person 6", nickname: null },
    ],
  });
});

test("/quali-turnier shows the standings, the latest round, its conflict and the round timer", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, now: Date.parse("2026-12-12T11:00:00Z") });
  stubAPI({ "/api/public/tournament-current": running });
  render("/quali-turnier");
  expect(await screen.findByRole("heading", { name: "Qualifikation Saison 3" })).toBeInTheDocument();
  expect(screen.getByText("Runde 2 von 3")).toBeInTheDocument();
  expect(screen.getByRole("timer")).toHaveTextContent("30:00");
  const table = within(screen.getByRole("region", { name: "Tabelle" }));
  const first = table.getByRole("link", { name: "Wolkenschmiede Würzburg" }).closest("tr")!;
  expect(within(first).getByText("1-0-0")).toBeInTheDocument();
  expect(within(first).getByText("50,0 %")).toBeInTheDocument();
  expect(within(first).getByText("66,7 %")).toBeInTheDocument();
  expect(table.getByText("ausgestiegen")).toBeInTheDocument();
  const rounds = within(screen.getByRole("region", { name: "Paarungen" }));
  expect(rounds.getByText("Klärung")).toBeInTheDocument();
  expect(rounds.queryByText("4:2")).not.toBeInTheDocument();
});

test("the timer reads 'Zeit abgelaufen' once the round's time is up", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, now: Date.parse("2026-12-12T11:31:00Z") });
  stubAPI({ "/api/public/tournament-current": running });
  render("/quali-turnier");
  expect(await screen.findByRole("timer")).toHaveTextContent("Zeit abgelaufen");
});

test("/quali-turnier/team/:name finds the team by name and lists its roster and results", async () => {
  const team: TournamentTeam = {
    team: { slug: "wolkenschmiede-wuerzburg", name: "Wolkenschmiede Würzburg" },
    logoUrl: null,
    players: [{ slug: "wolke-eins", name: "Wolke Eins", nickname: "W1", photoUrl: null }],
  };
  const decks: TournamentDecks = { tournament: { name: tournament.name, slug: tournament.slug }, closed: false, teams: [] };
  stubAPI({
    "/api/public/tournament-current": { ...running, standings: running.standings.map((s) => (s.id === 1 ? { ...s, slug: "wolkenschmiede-wuerzburg" } : s)) },
    "/api/public/tournament-current/team/wolkenschmiede-wuerzburg": team,
    "/api/public/tournament-current/decks": decks,
  });
  render("/quali-turnier/team/wolkenschmiede%20w%C3%BCrzburg");
  expect(await screen.findByRole("heading", { name: "Wolkenschmiede Würzburg", level: 1 })).toBeInTheDocument();
  expect(await screen.findByText("Wolke Eins")).toBeInTheDocument();
  expect(screen.getByText("W1")).toBeInTheDocument();
  const results = within(screen.getByRole("region", { name: "Ergebnisse" }));
  expect(results.getByText("4:2")).toBeInTheDocument();
  expect(results.getByText("S")).toBeInTheDocument();
  expect(results.getByText("Klärung")).toBeInTheDocument();
});

test("an unknown team name says it isn't in the tournament", async () => {
  stubAPI({ "/api/public/tournament-current": running });
  render("/quali-turnier/team/Niemand");
  expect(await screen.findByText("Dieses Team spielt nicht im Turnier.")).toBeInTheDocument();
});

test("/quali-turnier/decklisten shows inks before the finish and full lists after it", async () => {
  const deck = { id: 1, playerName: "Wolke Eins", deckName: "Bernstein", inks: "Amber,Steel", ink: "amber_steel", cardCount: 60, playerSlug: "wolke-eins" };
  const closed: TournamentDecks = {
    tournament: { name: tournament.name, slug: tournament.slug },
    closed: false,
    teams: [{ teamName: "Wolkenschmiede Würzburg", slug: "wolkenschmiede-wuerzburg", decks: [{ ...deck, cards: [] }] }],
  };
  stubAPI({ "/api/public/tournament-current/decks": closed });
  const view = render("/quali-turnier/decklisten");
  expect(await screen.findByText(/sobald das Turnier vorbei ist/)).toBeInTheDocument();
  expect(screen.getByText("Wolke Eins")).toBeInTheDocument();
  expect(screen.queryByText("Mickey Mouse - Brave Little Tailor")).not.toBeInTheDocument();
  view.unmount();

  vi.unstubAllGlobals();
  const open: TournamentDecks = {
    ...closed,
    closed: true,
    teams: [{ ...closed.teams[0], decks: [{ ...deck, cards: [{ cardId: "1", fullName: "Mickey Mouse - Brave Little Tailor", count: 4, ink: "Amber", cost: 8, imageUrl: null }] }] }],
  };
  stubAPI({ "/api/public/tournament-current/decks": open });
  render("/quali-turnier/decklisten");
  expect(await screen.findByText("Mickey Mouse - Brave Little Tailor")).toBeInTheDocument();
  expect(screen.queryByText(/sobald das Turnier vorbei ist/)).not.toBeInTheDocument();
});

test("the main navigation has a Turniere section with the qualifier pages", async () => {
  stubAPI({ "/api/public/tournament-current": setup, "/api/public/site": fullSite });
  render("/qualifikation");
  await screen.findByRole("heading", { name: "Qualifikation Saison 3" });
  expect((await screen.findAllByText("Turniere")).length).toBeGreaterThan(0);
});
