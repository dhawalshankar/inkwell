import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { ManagerRoster, ManagerRosterPlayer, RosterCandidate } from "../api/managerRoster";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const member = (id: number, slug: string, name: string, over: Partial<ManagerRosterPlayer> = {}): ManagerRosterPlayer => ({
  id,
  slug,
  name,
  nickname: null,
  discord: null,
  photoUrl: null,
  photoConsent: false,
  role: "player",
  played: false,
  canRemove: true,
  ...over,
});

const candidates: RosterCandidate[] = [{ id: 9, slug: "eva-ernst", name: "Eva Ernst", nickname: "Evi", lastTeam: { slug: "funkenflug", name: "Funkenflug Hamburg" } }];

function fakeRoster(over: Partial<ManagerRoster> = {}) {
  const calls: Call[] = [];
  const roster: ManagerRoster = {
    season: { id: 3, name: "Saison 3" },
    entered: true,
    locked: false,
    lockedSince: null,
    captainChangeUsed: false,
    min: 5,
    max: 8,
    players: [
      member(1, "anton-wolf", "Anton Wolf", { role: "captain", discord: "anton.w" }),
      member(2, "bea-berg", "Bea Berg", { nickname: "Bee" }),
      member(3, "cem-celik", "Cem Çelik", { role: "sub", played: true, canRemove: false }),
    ],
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
      const base = "/api/manager/team/glimmer-gang/roster";
      if (url === base) return json(roster);
      if (url.startsWith(`${base}/candidates?q=`)) return json(candidates);
      if (method !== "POST" || !url.startsWith(base)) return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
      const path = url.slice(base.length);
      if (path === "/players") roster.players.push(member(10, "neu", sent.name, sent));
      else if (path === "/add") roster.players.push(member(sent.player, "eva-ernst", "Eva Ernst", { role: sent.role }));
      else if (path.endsWith("/remove")) roster.players = roster.players.filter((p) => `/${p.id}/remove` !== path);
      else {
        const p = roster.players.find((x) => `/${x.id}` === path)!;
        Object.assign(p, sent);
      }
      return json(roster);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });

test("the roster lists the season's players with their roles and size", async () => {
  fakeRoster();
  render("/manager/kader");
  const row = (await screen.findByText("Anton Wolf")).closest("tr")!;
  expect(within(row).getByText("Captain")).toBeInTheDocument();
  expect(within(row).getByText("anton.w")).toBeInTheDocument();
  expect(within(screen.getByText("Cem Çelik").closest("tr")!).getByText("Ersatz")).toBeInTheDocument();
  expect(screen.getByText("Der Kader in Saison 3.")).toBeInTheDocument();
  expect(screen.getByText("3 von 8")).toBeInTheDocument();
});

test("a new player is created and added through the dialog", async () => {
  const calls = fakeRoster();
  const user = userEvent.setup();
  render("/manager/kader");
  await user.click(await screen.findByRole("button", { name: "Neue Person" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Neue Person" }));
  expect(dialog.getByText(/ab 18 mit Wohnsitz in Deutschland/)).toBeInTheDocument();
  await user.type(dialog.getByLabelText("Name"), "Dana Dorn");
  await user.type(dialog.getByLabelText("Discord-Name"), "dana.d");
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  expect(await screen.findByText("Person angelegt und im Kader")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/roster/players"))?.body).toEqual({ name: "Dana Dorn", nickname: null, discord: "dana.d", role: "player" });
  expect(await screen.findByText("Dana Dorn")).toBeInTheDocument();
});

test("an existing player is found by the server search and added", async () => {
  const calls = fakeRoster();
  const user = userEvent.setup();
  render("/manager/kader");
  const search = await screen.findByRole("combobox", { name: "Person aufnehmen" });
  await user.type(search, "e");
  expect(screen.getByText("Mindestens zwei Buchstaben eingeben.")).toBeInTheDocument();
  await user.type(search, "vi");
  await user.click(await screen.findByRole("option", { name: /Eva Ernst/ }));
  expect(await screen.findByText("Eva Ernst ist im Kader")).toBeInTheDocument();
  expect(calls.some((c) => c.url === "/api/manager/team/glimmer-gang/roster/candidates?q=evi")).toBe(true);
  expect(calls.find((c) => c.url.endsWith("/roster/add"))?.body).toEqual({ player: 9, role: "player" });
});

test("a player's details and role are edited", async () => {
  const calls = fakeRoster();
  const user = userEvent.setup();
  render("/manager/kader");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Bea Berg" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Bea Berg bearbeiten" }));
  await user.clear(dialog.getByLabelText("Spitzname"));
  await user.type(dialog.getByLabelText("Spitzname"), "Biene");
  await user.click(dialog.getByRole("combobox", { name: "Rolle" }));
  await user.click(await screen.findByRole("option", { name: "Captain" }));
  expect(dialog.getByText("Anton Wolf ist dann nicht mehr Kapitän, sondern Spieler.")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  expect(await screen.findByText("Gespeichert")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/roster/2"))?.body).toEqual({ name: "Bea Berg", nickname: "Biene", discord: null, role: "captain" });
});

test("removing asks first and says what follows", async () => {
  const calls = fakeRoster();
  const user = userEvent.setup();
  render("/manager/kader");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Bea Berg" }));
  await user.click(await screen.findByRole("menuitem", { name: "Aus dem Kader nehmen" }));
  const confirm = within(await screen.findByRole("dialog", { name: "Bea Berg aus dem Kader nehmen?" }));
  expect(confirm.getByText(/nicht mehr im Kader für Saison 3/)).toBeInTheDocument();
  expect(calls.some((c) => c.url.endsWith("/remove"))).toBe(false);
  await user.click(confirm.getByRole("button", { name: "Aus dem Kader nehmen" }));
  expect(await screen.findByText("Bea Berg ist nicht mehr im Kader")).toBeInTheDocument();
  await vi.waitFor(() => expect(screen.queryByRole("button", { name: "Aktionen für Bea Berg" })).not.toBeInTheDocument());

  // Someone who has played stays.
  await user.click(screen.getByRole("button", { name: "Aktionen für Cem Çelik" }));
  expect(await screen.findByRole("menuitem", { name: /Aus dem Kader nehmen/ })).toHaveAttribute("aria-disabled", "true");
});

test("a locked roster says why and offers no adding or removing", async () => {
  fakeRoster({ locked: true, lockedSince: "2026-09-14", captainChangeUsed: true });
  const user = userEvent.setup();
  render("/manager/kader");
  const note = within(await screen.findByRole("note", { name: "Die Saison läuft" }));
  expect(note.getByText(/Seit dem 14. September 2026 sind Kaderänderungen unzulässig/)).toBeInTheDocument();
  expect(note.getByText(/schon genutzt/)).toBeInTheDocument();
  expect(screen.queryByRole("combobox", { name: "Person aufnehmen" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Neue Person" })).not.toBeInTheDocument();

  await user.click(screen.getByRole("button", { name: "Aktionen für Bea Berg" }));
  expect(await screen.findByRole("menuitem", { name: "Bearbeiten" })).toBeInTheDocument();
  expect(screen.queryByRole("menuitem", { name: /Aus dem Kader nehmen/ })).not.toBeInTheDocument();
  await user.click(screen.getByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Bea Berg bearbeiten" }));
  await user.click(dialog.getByRole("combobox", { name: "Rolle" }));
  expect(screen.queryByRole("option", { name: "Captain" })).not.toBeInTheDocument();
  expect(screen.getByRole("option", { name: "Ersatz" })).toBeInTheDocument();
});
