import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminDachCandidate, AdminDachChange, AdminDachRosters, AdminDachTeam } from "../api/adminDachRosters";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const players = (prefix: string, n: number) => Array.from({ length: n }, (_, i) => ({ id: prefix.charCodeAt(0) * 100 + i, name: `${prefix} ${i + 1}`, attested: true }));

function team(slug: string, division: number, more: Partial<AdminDachTeam> = {}): AdminDachTeam {
  return {
    slug,
    name: `Team ${slug}`,
    division,
    country: "DE",
    active: 8,
    eligible: 8,
    additionsUsed: 0,
    additionsLeft: 2,
    managers: 1,
    issues: [],
    review: false,
    lastDeparture: null,
    players: players(slug, 8),
    ...more,
  };
}

function page(more: Partial<AdminDachRosters> = {}): AdminDachRosters {
  return {
    seasons: [{ id: 4, name: "Saison 4", current: true }],
    season: 4,
    provisional: ["transfer_authority", "departure_below_six"],
    min: 6,
    max: 12,
    maxAdditions: 2,
    minEligible: 4,
    nextSlot: 2,
    lastMatchday: 11,
    teams: [
      team("crows", 1, { active: 5, eligible: 5, issues: ["below_minimum_review"], review: true, lastDeparture: "2027-02-20T12:00:00Z", players: players("crows", 5) }),
      team("badgers", 1, { active: 6, eligible: 6, players: players("badgers", 6) }),
      team("ducks", 2, { active: 12, eligible: 12, players: players("ducks", 12) }),
      team("geese", 2, { active: 4, eligible: 3, issues: ["below_minimum_review"], review: true, players: players("geese", 4) }),
    ],
    pending: [],
    changes: [],
    ...more,
  };
}

const candidate: AdminDachCandidate = {
  id: 9,
  slug: "p9",
  name: "Person 9",
  nickname: null,
  attested: false,
  team: { slug: "badgers", name: "Team badgers" },
  division: 1,
  active: true,
  voided: false,
};

const change: AdminDachChange = {
  membershipId: 40,
  kind: "addition",
  player: { slug: "p7", name: "Person 7" },
  from: null,
  to: { slug: "crows", name: "Team crows" },
  joinedAt: "2027-02-20T12:00:00Z",
  effective: 2,
  earliest: 2,
  ruling: null,
  leftAt: null,
  by: "Kim",
  voidedAt: null,
  voidReason: null,
};

function fake(data: AdminDachRosters, found = candidate) {
  const calls: Call[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (method === "GET" && url.startsWith("/api/admin/dach-rosters/candidates")) return json([found]);
      if (url.startsWith("/api/admin/dach-rosters")) return json(data);
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = () => renderWithProviders(<App />, { route: "/admin/kader" });

test("pending council decisions are labelled and short rosters are listed for review", async () => {
  fake(page());
  render();
  expect(await screen.findByText("Vorläufig – Entscheidung des Ligarats steht aus")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Kader & Wechsel" })).toHaveAttribute("aria-current", "page");
  expect(screen.getByText(/Die Ligaleitung trägt jeden Wechsel ein/)).toBeInTheDocument();
  expect(screen.getByText(/Ein kurzer Kader allein sperrt keine Begegnung/)).toBeInTheDocument();

  const review = within(screen.getByRole("list", { name: "Zur Prüfung" }));
  expect(review.getAllByRole("listitem")).toHaveLength(2);
  expect(review.getByText("Team crows")).toBeInTheDocument();
  expect(review.getAllByText("5 an Spieltag 2")).toHaveLength(1);
  expect(review.getByText("Weniger als 4 spielberechtigt")).toBeInTheDocument();
  expect(within(screen.getByRole("table", { name: "Alle Kader" })).getAllByText("Startklar")).toHaveLength(2);
});

test("a transfer goes to a team of the other division, naming who leaves a full roster", async () => {
  const calls = fake(page());
  const user = userEvent.setup();
  render();
  await user.type(await screen.findByRole("combobox", { name: "Person" }), "Pers");
  await user.click(await screen.findByRole("option", { name: /Person 9/ }));
  expect(screen.getByText("Steht im Kader von Team badgers (Liga 1).")).toBeInTheDocument();

  await user.click(screen.getByRole("combobox", { name: "Aufnehmendes Team" }));
  expect(screen.queryByRole("option", { name: /Team crows/ })).not.toBeInTheDocument();
  await user.click(await screen.findByRole("option", { name: /Team ducks/ }));
  expect(screen.getByText(/Team badgers fällt damit unter 6 Personen/)).toBeInTheDocument();

  const submit = screen.getByRole("button", { name: "Wechsel eintragen" });
  expect(submit).toBeDisabled();
  await user.click(screen.getByRole("combobox", { name: "Wer geht dafür?" }));
  await user.click(await screen.findByRole("option", { name: "ducks 3" }));
  expect(submit).toBeDisabled();
  await user.click(screen.getByLabelText(/Person 9 mindestens 13 Jahre alt/));
  await user.click(submit);

  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/dach-rosters/transfers",
    body: { season: 4, player: 9, team: "ducks", departing: players("ducks", 12)[2].id, attestMinAge: true },
  });
  expect(await screen.findByText("Person 9 wechselt zu Team ducks")).toBeInTheDocument();
});

test("an open eligibility needs a matchday and a reason", async () => {
  const calls = fake(
    page({
      pending: [
        {
          team: { slug: "ducks", name: "Team ducks" },
          member: { id: 9, membershipId: 31, slug: "p9", name: "Person 9", kind: "transfer", joinedAt: "2027-03-10T12:00:00Z", effective: null, ruling: null, leftAt: null, photoUrl: null, photoConsent: false, attested: true, voided: false },
        },
      ],
      changes: [
        {
          ...change,
          membershipId: 31,
          player: { slug: "p9", name: "Person 9" },
          from: { slug: "badgers", name: "Team badgers" },
          to: { slug: "ducks", name: "Team ducks" },
          joinedAt: "2027-03-10T12:00:00Z",
          effective: null,
          ruling: null,
          leftAt: null,
          by: "admin@example.org",
        },
      ],
    }),
  );
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Person 9: Team badgers → Team ducks")).toBeInTheDocument();
  const submit = screen.getByRole("button", { name: "Entscheiden" });
  expect(submit).toBeDisabled();
  await user.click(screen.getByRole("combobox", { name: "Spielberechtigt" }));
  expect(screen.queryByRole("option", { name: "ab Spieltag 1" })).not.toBeInTheDocument();
  await user.click(await screen.findByRole("option", { name: "ab der Finalrunde" }));
  expect(submit).toBeDisabled();
  await user.type(screen.getByLabelText("Begründung"), "Meldung im letzten Spieltag");
  await user.click(submit);
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/dach-rosters/memberships/31/ruling",
    body: { season: 4, slot: 12, ruling: "Meldung im letzten Spieltag" },
  });
});

test("a wrong start is corrected within what the registration day allows", async () => {
  const calls = fake(page({ changes: [change] }));
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Person 7: neu bei Team crows")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Beginn von Person 7 ändern" }));
  const dialog = within(await screen.findByRole("dialog"));
  const submit = dialog.getByRole("button", { name: "Beginn ändern" });
  await user.click(dialog.getByRole("combobox", { name: "Spielberechtigt" }));
  expect(screen.queryByRole("option", { name: "ab Spieltag 1" })).not.toBeInTheDocument();
  expect(screen.queryByRole("option", { name: "ab Spieltag 2" })).not.toBeInTheDocument();
  await user.click(await screen.findByRole("option", { name: "ab Spieltag 3" }));
  expect(submit).toBeDisabled();
  await user.type(dialog.getByLabelText("Grund"), "Falscher Spieltag");
  await user.click(submit);
  expect(await screen.findByText("Beginn für Person 7 geändert")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/dach-rosters/memberships/40/start",
    body: { season: 4, slot: 3, reason: "Falscher Spieltag" },
  });
});

test("someone whose only entry was taken back can lose their attestation but not transfer", async () => {
  fake(page(), { ...candidate, active: false, voided: true });
  const user = userEvent.setup();
  render();
  await user.type(await screen.findByRole("combobox", { name: "Person für die Altersbestätigung" }), "Pers");
  expect(await screen.findByRole("option", { name: /Person 9/ })).toBeInTheDocument();
  await user.keyboard("{Escape}");
  await user.type(screen.getByRole("combobox", { name: "Person" }), "Pers");
  expect(await screen.findByText(/Niemand gefunden/)).toBeInTheDocument();
  expect(screen.queryByRole("option", { name: /Person 9/ })).not.toBeInTheDocument();
});

test("a mistaken addition is taken back and stays listed", async () => {
  const calls = fake(
    page({
      changes: [
        change,
        { ...change, membershipId: 42, player: { slug: "p6", name: "Person 6" }, effective: 12, earliest: 12 },
        { ...change, membershipId: 41, player: { slug: "p8", name: "Person 8" }, leftAt: "2027-02-21T12:00:00Z", voidedAt: "2027-02-21T12:00:00Z", voidReason: "Verwechselt" },
      ],
    }),
  );
  const user = userEvent.setup();
  render();
  expect(await screen.findByText(/Zurückgenommen am .*: Verwechselt/)).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Meldung von Person 8 zurücknehmen" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Beginn von Person 6 ändern" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Meldung von Person 7 zurücknehmen" }));
  const dialog = within(await screen.findByRole("dialog"));
  const submit = dialog.getByRole("button", { name: "Zurücknehmen" });
  expect(submit).toBeDisabled();
  await user.type(dialog.getByLabelText("Grund"), "Falsche Person");
  await user.click(submit);
  expect(await screen.findByText("Meldung von Person 7 zurückgenommen")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/dach-rosters/memberships/40/void",
    body: { season: 4, reason: "Falsche Person" },
  });
});

test("without a dach2027 season the page says so", async () => {
  fake(page({ seasons: [], season: null, teams: [] }));
  render();
  expect(await screen.findByText("Keine Saison spielt nach dem Ligakonzept 2027.")).toBeInTheDocument();
});

test("an admin withdraws a wrong age attestation with a reason", async () => {
  const calls = fake(page(), { ...candidate, attested: true });
  const user = userEvent.setup();
  render();
  await user.type(await screen.findByRole("combobox", { name: "Person für die Altersbestätigung" }), "Pers");
  await user.click(await screen.findByRole("option", { name: /Person 9/ }));
  expect(screen.getByText("Person 9 · Team badgers · Mindestalter bestätigt")).toBeInTheDocument();
  const withdraw = screen.getByRole("button", { name: "Bestätigung zurückziehen" });
  expect(withdraw).toBeDisabled();
  await user.type(screen.getByLabelText("Grund"), "Falsche Person");
  await user.click(withdraw);
  expect(await screen.findByText("Altersbestätigung für Person 9 zurückgezogen")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/dach-rosters/players/9/attest/withdraw",
    body: { season: 4, reason: "Falsche Person" },
  });
});

test("rostered players without an attestation are listed and can get a new one", async () => {
  const calls = fake(page({ teams: [team("crows", 1, { players: [{ id: 5, name: "Ohne Beleg", attested: false }, { id: 6, name: "Mit Beleg", attested: true }] })] }));
  const user = userEvent.setup();
  render();
  const list = within(await screen.findByRole("list", { name: "Ohne Altersbestätigung" }));
  expect(list.getAllByRole("listitem")).toHaveLength(1);
  await user.click(list.getByRole("button", { name: "Alter von Ohne Beleg bestätigen" }));
  const give = screen.getByRole("button", { name: "Neu bestätigen" });
  expect(give).toBeDisabled();
  await user.click(screen.getByRole("checkbox", { name: /Ohne Beleg mindestens 13 Jahre alt/ }));
  await user.click(give);
  await vi.waitFor(() => expect(calls.find((c) => c.method === "POST")).toEqual({ method: "POST", url: "/api/admin/dach-rosters/players/5/attest", body: { season: 4 } }));
});
