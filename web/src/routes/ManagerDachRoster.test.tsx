import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { DachCandidate, DachMember, DachRoster } from "../api/managerDachRoster";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const member = (id: number, name: string, over: Partial<DachMember> = {}): DachMember => ({
  id,
  membershipId: 100 + id,
  slug: `p${id}`,
  name,
  kind: "initial",
  joinedAt: "2027-02-01T12:00:00Z",
  effective: 0,
  ruling: null,
  leftAt: null,
  photoUrl: null,
  photoConsent: false,
  voided: false,
  attested: true,
  ...over,
});

const candidates: DachCandidate[] = [
  { id: 20, slug: "nora-neu", name: "Nora Neu", nickname: null, lastTeam: null, attested: false },
  { id: 21, slug: "olaf-alt", name: "Olaf Alt", nickname: null, lastTeam: { slug: "x", name: "Funkenflug" }, attested: true },
];

function fake(over: Partial<DachRoster> = {}) {
  const calls: Call[] = [];
  const roster: DachRoster = {
    season: { id: 4, name: "Saison 4" },
    division: 1,
    country: null,
    min: 6,
    max: 12,
    maxAdditions: 2,
    additionsUsed: 1,
    additionsLeft: 1,
    lastMatchday: 11,
    active: [
      member(1, "Anton Wolf"),
      member(2, "Bea Berg", { kind: "addition", effective: 3 }),
      member(3, "Cem Çelik", { kind: "transfer", effective: null }),
      member(4, "Dana Dorn", { kind: "addition", effective: 12, attested: false }),
    ],
    former: [member(5, "Eli Ernst", { leftAt: "2027-03-01T10:00:00Z" })],
    issues: ["below_minimum", "no_country"],
    canEdit: true,
    canSetCountry: true,
    canAttest: false,
    ...over,
  };
  const json = (b: unknown, status = 200) => Response.json(b, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const sent = typeof init?.body === "string" ? JSON.parse(init.body) : init?.body;
      calls.push({ method, url, body: sent });
      if (url === "/api/auth/me") return json({ account: { id: 7, email: "mo@example.org", name: "Mo", roles: ["manager"] } });
      if (url === "/api/manager/teams") return json([{ slug: "glimmer-gang", name: "Glimmer Gang", logoUrl: null }]);
      if (url === "/api/public/logos") return json({ teams: {} });
      if (url === "/api/manager/team/glimmer-gang/roster") return json({ season: roster.season, format: "dach2027", entered: true, players: [] });
      const base = "/api/manager/team/glimmer-gang/dach-roster";
      if (url === base) return json(roster);
      if (url.startsWith(`${base}/candidates?q=`)) return json(candidates);
      if (method !== "POST" || !url.startsWith(base)) return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
      const path = url.slice(base.length);
      if (path === "/join") {
        const c = candidates.find((x) => x.id === sent.player)!;
        roster.active.push(member(c.id, c.name));
      } else if (path === "/players") roster.active.push(member(30, sent.name));
      else if (path === "/country") roster.country = sent.country;
      else if (path.endsWith("/photo")) roster.active.find((x) => `/${x.id}/photo` === path)!.photoUrl = "/media/players/x?v=1";
      else if (path.endsWith("/photo/delete")) roster.active.find((x) => `/${x.id}/photo/delete` === path)!.photoUrl = null;
      else if (path.endsWith("/photo-consent")) {
        if (sent.consent && !sent.over16) return json({ error: { code: "bad_request", message: "Alter fehlt" } }, 400);
        roster.active.find((x) => `/${x.id}/photo-consent` === path)!.photoConsent = sent.consent;
      } else if (path.endsWith("/leave")) {
        const m = roster.active.find((x) => `/${x.id}/leave` === path)!;
        roster.active = roster.active.filter((x) => x !== m);
        roster.former.push({ ...m, leftAt: "2027-03-02T10:00:00Z" });
      }
      return json(roster);
    }),
  );
  return calls;
}

const render = () => renderWithProviders(<App />, { route: "/manager/kader" });

test("an addition the league took back says so among the former entries", async () => {
  fake({ former: [member(6, "Fee Falk", { kind: "addition", leftAt: "2027-03-01T10:00:00Z", voided: true })] });
  render();
  const row = (await screen.findByRole("link", { name: "Fee Falk" })).closest("li");
  expect(row).toHaveTextContent("Fee Falk · Nachnominierung · von der Ligaleitung zurückgenommen, zählt nicht als Nachnominierung");
});

test("a 2027 season shows dated memberships, eligibility and what is missing", async () => {
  fake();
  render();
  expect(await screen.findByText("Der Kader in Saison 4 · Liga 1.")).toBeInTheDocument();
  expect(screen.getByText("4 von 12")).toBeInTheDocument();
  expect(screen.getByText(/Nachnominierungen und Wechsel in dieser Saison: 1 von 2/)).toBeInTheDocument();
  expect(within(screen.getByRole("row", { name: /Dana Dorn/ })).getByText("Altersbestätigung fehlt")).toBeInTheDocument();
  expect(screen.getAllByText("Altersbestätigung fehlt")).toHaveLength(1);
  const issues = within(screen.getByRole("note", { name: "Noch nicht startklar" }));
  expect(issues.getByText(/Mindestens 6 müssen gemeldet sein/)).toBeInTheDocument();
  expect(issues.getByText("Das Land des Teams fehlt.")).toBeInTheDocument();
  expect(within(screen.getByRole("note", { name: "Vorläufig" })).getByText(/Ligarats/)).toBeInTheDocument();

  expect(within(screen.getByText("Anton Wolf").closest("tr")!).getByText("ab Saisonstart")).toBeInTheDocument();
  expect(within(screen.getByText("Bea Berg").closest("tr")!).getByText("ab Spieltag 3")).toBeInTheDocument();
  expect(within(screen.getByText("Cem Çelik").closest("tr")!).getByText("Entscheidung der Ligaleitung offen")).toBeInTheDocument();
  expect(within(screen.getByText("Dana Dorn").closest("tr")!).getByText("ab der Finalrunde")).toBeInTheDocument();
  expect(screen.getByText("Eli Ernst").closest("li")).toHaveTextContent("ausgetragen am");
});

test("registering an unattested player needs the age confirmation, sent with the registration", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("button", { name: "Person aufnehmen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Person aufnehmen" }));
  await user.type(dialog.getByRole("combobox", { name: "Person" }), "no");
  await user.click(await screen.findByRole("option", { name: /Nora Neu/ }));
  const submit = dialog.getByRole("button", { name: "Aufnehmen" });
  expect(submit).toBeDisabled();
  await user.click(dialog.getByLabelText(/Ich bestätige, dass Nora Neu mindestens 13 Jahre alt ist/));
  await user.click(submit);
  expect(await screen.findByText("Nora Neu ist im Kader")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/dach-roster/join"))?.body).toEqual({ player: 20, attestMinAge: true, departing: null });
});

test("an attested player is registered without a new attestation, and a full roster names who leaves", async () => {
  const calls = fake({ max: 4 });
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("button", { name: "Person aufnehmen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Person aufnehmen" }));
  await user.type(dialog.getByRole("combobox", { name: "Person" }), "ol");
  await user.click(await screen.findByRole("option", { name: /Olaf Alt/ }));
  expect(dialog.getByText("Das Mindestalter ist bereits bestätigt.")).toBeInTheDocument();
  expect(dialog.getByRole("button", { name: "Aufnehmen" })).toBeDisabled();
  await user.click(dialog.getByRole("combobox", { name: "Wer geht dafür?" }));
  await user.click(await screen.findByRole("option", { name: "Bea Berg" }));
  await user.click(dialog.getByRole("button", { name: "Aufnehmen" }));
  expect(await screen.findByText("Olaf Alt ist im Kader")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/dach-roster/join"))?.body).toEqual({ player: 21, attestMinAge: false, departing: 2 });
});

test("a new person is created with the attestation", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("button", { name: "Neue Person" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Neue Person" }));
  await user.type(dialog.getByLabelText("Name"), "Fritz Feld");
  await user.click(dialog.getByLabelText(/Ich bestätige, dass Fritz Feld/));
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  expect(await screen.findByText("Person angelegt und im Kader")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/dach-roster/players"))?.body).toEqual({ name: "Fritz Feld", nickname: null, discord: null, attestMinAge: true, departing: null });
});

test("leaving asks first and keeps the player among former members", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("button", { name: "Aktionen für Bea Berg" }));
  await user.click(await screen.findByRole("menuitem", { name: "Aus dem Kader nehmen" }));
  const confirm = within(await screen.findByRole("dialog", { name: "Bea Berg aus dem Kader nehmen?" }));
  expect(confirm.getByText(/Frühere Aufstellungen bleiben/)).toBeInTheDocument();
  await user.click(confirm.getByRole("button", { name: "Aus dem Kader nehmen" }));
  expect(await screen.findByText("Bea Berg ist nicht mehr im Kader")).toBeInTheDocument();
  expect(calls.some((c) => c.url.endsWith("/dach-roster/2/leave"))).toBe(true);
  await vi.waitFor(() => expect(screen.getByText("Bea Berg").closest("li")).toBeInTheDocument());
});

test("the team's country is set from the page", async () => {
  const calls = fake();
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("combobox", { name: "Land des Teams" }));
  await user.click(await screen.findByRole("option", { name: "Österreich" }));
  expect(await screen.findByText("Land gespeichert")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/dach-roster/country"))?.body).toEqual({ country: "AT" });
});

test("without the roster right the page only shows the roster", async () => {
  fake({ canEdit: false, canSetCountry: false, country: "CH" });
  render();
  expect(await screen.findByText("Land des Teams: Schweiz")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Person aufnehmen" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Aktionen für Bea Berg" })).not.toBeInTheDocument();
});

test("a member's photo goes public only with the consent recorded for that person", async () => {
  const user = userEvent.setup();
  const calls = fake({ active: [member(1, "Anton Wolf", { photoUrl: "/media/players/p1?v=a" }), member(2, "Bea Berg")] });
  render();
  const row = (await screen.findByText("Anton Wolf")).closest("tr")!;
  expect(within(row).getByText("Foto nicht öffentlich")).toBeInTheDocument();
  expect(within(screen.getByText("Bea Berg").closest("tr")!).queryByText(/Foto/)).not.toBeInTheDocument();

  await user.click(within(row).getByRole("button", { name: "Aktionen für Anton Wolf" }));
  await user.click(await screen.findByRole("menuitem", { name: "Foto" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Foto von Anton Wolf" }));
  await user.click(dialog.getByRole("checkbox", { name: /mindestens 16 Jahre alt/ }));
  await user.click(dialog.getByRole("checkbox", { name: /hat mir gegenüber zugestimmt/ }));
  await user.click(dialog.getByRole("button", { name: "Foto freigeben" }));

  expect(await dialog.findByText(/Die Einwilligung ist eingetragen/)).toBeInTheDocument();
  const posts = () => calls.filter((c) => c.method === "POST");
  expect(posts().at(-1)).toMatchObject({ url: "/api/manager/team/glimmer-gang/dach-roster/1/photo-consent", body: { consent: true, over16: true } });
  await user.click(dialog.getByRole("button", { name: "Einwilligung zurückziehen" }));
  expect(await dialog.findByRole("button", { name: "Foto freigeben" })).toBeInTheDocument();
  expect(posts().at(-1)).toMatchObject({ body: { consent: false } });
});

test("a manager uploads and removes a member's photo", async () => {
  vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: () => "blob:x", revokeObjectURL: () => {} }));
  const user = userEvent.setup();
  const calls = fake({ active: [member(1, "Anton Wolf")] });
  render();
  await user.click(await screen.findByRole("button", { name: "Aktionen für Anton Wolf" }));
  await user.click(await screen.findByRole("menuitem", { name: "Foto" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Foto von Anton Wolf" }));
  await user.upload(dialog.getByLabelText("Neues Foto"), new File(["x"], "x.png", { type: "image/png" }));
  await user.click(dialog.getByRole("button", { name: "Hochladen" }));
  await user.click(await dialog.findByRole("button", { name: "Foto entfernen" }));
  await user.click(within(await screen.findByRole("dialog", { name: "Foto von Anton Wolf entfernen?" })).getByRole("button", { name: "Foto entfernen" }));
  expect(await screen.findByText("Foto entfernt")).toBeInTheDocument();
  const base = "/api/manager/team/glimmer-gang/dach-roster/1/photo";
  expect(calls.filter((c) => c.method === "POST").map((c) => c.url)).toEqual([base, `${base}/delete`]);
});
