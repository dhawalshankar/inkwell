import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminCommunity, AdminEvent, CalendarEntry, ResultRow } from "../api/adminCommunity";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const event = (over: Partial<AdminEvent> = {}): AdminEvent => ({
  id: 1,
  storeId: 1,
  name: "Donnerstagsrunde",
  startsAt: "2026-10-01T17:00:00Z",
  category: "locals",
  format: "Core Constructed",
  capacity: 16,
  signupUrl: null,
  counted: true,
  excludedReason: null,
  results: 2,
  ...over,
});

const mira: ResultRow = { name: "Mira K.", place: 1, wins: 3, losses: 0, draws: 0, points: null };

function fakeCommunity(results: ResultRow[] = [mira]) {
  const calls: Call[] = [];
  const data: AdminCommunity = {
    stores: [
      { id: 1, name: "Spielwiese am Dom", address: "Tintengasse 1", city: "Köln", state: "NRW", lat: 50.94, lng: 6.95, website: null, events: 1 },
      { id: 2, name: "Drachenhort", address: null, city: "Leipzig", state: "SN", lat: null, lng: null, website: null, events: 0 },
    ],
    events: [event(), event({ id: 2, name: "Probelauf", counted: false, excludedReason: "Test", results: 0 })],
    players: [
      { id: 4, name: "Anton W.", player: { slug: "anton-wolf", name: "Anton Wolf" }, erased: false, events: 3 },
      { id: 5, name: "Gelöschte Person", player: null, erased: true, events: 1 },
    ],
    categories: [],
  };
  const entries: CalendarEntry[] = [{ id: 1, title: "Winterpause", startsOn: "2026-12-21", endsOn: "2027-01-04", kind: "league", location: null, url: null }];
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : init?.body;
      calls.push({ method, url, body });
      switch (`${method} ${url}`) {
        case "GET /api/auth/me":
          return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
        case "GET /api/admin/community":
          return json(data);
        case "GET /api/admin/community/events/1":
          return json({ event: data.events[0], results });
        case "POST /api/admin/community/events/1/results":
          return json({ event: { ...data.events[0], results: body.results.length }, results: body.results });
        case "POST /api/admin/community/stores": {
          data.stores.push({ ...body, id: 3, events: 0 });
          return json(data);
        }
        case "GET /api/admin/calendar-events":
          return json({ entries });
        case "POST /api/admin/calendar-events": {
          entries.push({ ...body, id: 2 });
          return json({ entries });
        }
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });

test("/admin/community lists the events and is in the admin nav", async () => {
  fakeCommunity();
  render("/admin/community");
  const row = (await screen.findByText("Donnerstagsrunde")).closest("tr")!;
  expect(row).toHaveTextContent("Spielwiese am Dom (Köln)");
  expect(row).toHaveTextContent("2 Platzierungen");
  const probe = screen.getByText("Probelauf").closest("tr")!;
  expect(probe).toHaveTextContent("ohne Wertung");
  expect(probe).toHaveTextContent("keine");
  const adminNav = within(screen.getByRole("navigation", { name: "Verwaltung" }));
  expect(adminNav.getByRole("link", { name: "Community" })).toHaveAttribute("aria-current", "page");
});

test("pasted results replace an event's list and are saved", async () => {
  const calls = fakeCommunity();
  const user = userEvent.setup();
  render("/admin/community");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Donnerstagsrunde" }));
  await user.click(await screen.findByRole("menuitem", { name: "Ergebnisse eintragen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Ergebnisse: Donnerstagsrunde" }));
  expect(await dialog.findByText("Mira K.")).toBeInTheDocument();
  const paste = dialog.getByLabelText("Ergebnisse einfügen");
  await user.click(paste);
  await user.paste("Platz;Name;Siege;Niederlagen\n1;Lumen;3;0\n2;Mira K.;2;1\nx;Kaputt;1;1");
  await user.click(dialog.getByRole("button", { name: "Übernehmen" }));
  expect(dialog.getByText("Zeile 4: Platz fehlt oder ist keine Zahl.")).toBeInTheDocument();
  expect(paste).toHaveAccessibleDescription("Zeile 4: Platz fehlt oder ist keine Zahl.");
  expect(dialog.getByText("2 Platzierungen")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Ergebnisse speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    results: [
      { name: "Lumen", place: 1, wins: 3, losses: 0, draws: 0, points: null },
      { name: "Mira K.", place: 2, wins: 2, losses: 1, draws: 0, points: null },
    ],
  });
});

test("an erased player's result stays through paste, clear and save", async () => {
  const erased: ResultRow = { name: "Gelöschte Person", place: 2, wins: 2, losses: 1, draws: 0, points: null, erased: true };
  const calls = fakeCommunity([mira, erased]);
  const user = userEvent.setup();
  render("/admin/community");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Donnerstagsrunde" }));
  await user.click(await screen.findByRole("menuitem", { name: "Ergebnisse eintragen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Ergebnisse: Donnerstagsrunde" }));
  expect(await dialog.findByText("Gelöschte Person")).toBeInTheDocument();
  expect(dialog.queryByRole("button", { name: "Gelöschte Person entfernen" })).not.toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Alle entfernen" }));
  expect(dialog.queryByText("Mira K.")).not.toBeInTheDocument();
  expect(dialog.getByText("Gelöschte Person")).toBeInTheDocument();
  await user.click(dialog.getByLabelText("Ergebnisse einfügen"));
  await user.paste("Platz;Name;Siege;Niederlagen\n1;Lumen;3;0\n3;Mira K.;1;2");
  await user.click(dialog.getByRole("button", { name: "Übernehmen" }));
  expect(dialog.getByText("3 Platzierungen")).toBeInTheDocument();
  expect(dialog.getByText("Gelöschte Person")).toBeInTheDocument();
  await user.click(dialog.getByRole("button", { name: "Ergebnisse speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    results: [
      { name: "Lumen", place: 1, wins: 3, losses: 0, draws: 0, points: null },
      { name: "Mira K.", place: 3, wins: 1, losses: 2, draws: 0, points: null },
    ],
  });
});

test("a store with events can't be deleted, a new one can be added", async () => {
  const calls = fakeCommunity();
  const user = userEvent.setup();
  render("/admin/community?ansicht=laeden");
  const row = (await screen.findByText("Spielwiese am Dom")).closest("tr")!;
  expect(row).toHaveTextContent("auf der Karte");
  expect(screen.getByText("Drachenhort").closest("tr")).toHaveTextContent("ohne Position");
  await user.click(within(row).getByRole("button", { name: "Aktionen für Spielwiese am Dom" }));
  expect(await screen.findByRole("menuitem", { name: /Löschen/ })).toHaveAttribute("aria-disabled", "true");
  await user.keyboard("{Escape}");

  await user.click(screen.getByRole("button", { name: "Laden anlegen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Laden anlegen" }));
  await user.type(dialog.getByLabelText("Name"), "Würfelturm");
  await user.type(dialog.getByLabelText("Ort"), "Hamburg");
  await user.type(dialog.getByLabelText("Breite"), "53,54");
  await user.type(dialog.getByLabelText("Länge"), "9.96");
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    name: "Würfelturm",
    address: null,
    city: "Hamburg",
    state: null,
    lat: 53.54,
    lng: 9.96,
    website: null,
  });
  expect(await screen.findByText("Würfelturm")).toBeInTheDocument();
});

test("community players show their league link and erased ones can't be edited", async () => {
  fakeCommunity();
  const user = userEvent.setup();
  render("/admin/community?ansicht=personen");
  const anton = (await screen.findByText("Anton W.")).closest("tr")!;
  expect(anton).toHaveTextContent("Anton Wolf");
  const erased = screen.getByText("Gelöschte Person").closest("tr")!;
  await user.click(within(erased).getByRole("button", { name: "Aktionen für Gelöschte Person" }));
  expect(await screen.findByRole("menuitem", { name: "Bearbeiten" })).toHaveAttribute("aria-disabled", "true");
});

test("calendar entries are listed and added", async () => {
  const calls = fakeCommunity();
  const user = userEvent.setup();
  render("/admin/community?ansicht=termine");
  expect((await screen.findByText("Winterpause")).closest("tr")).toHaveTextContent("Liga");
  await user.click(screen.getByRole("button", { name: "Termin anlegen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Termin anlegen" }));
  await user.type(dialog.getByLabelText("Titel"), "Neues Set erscheint");
  await user.type(dialog.getByLabelText("Erster Tag"), "2027-02-20");
  await user.type(dialog.getByLabelText("Link"), "/community/termine");
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    title: "Neues Set erscheint",
    startsOn: "2027-02-20",
    endsOn: null,
    kind: "league",
    location: null,
    url: "/community/termine",
  });
  expect(await screen.findByText("Neues Set erscheint")).toBeInTheDocument();
});
