import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminMatchday, AuditEntry, CalendarPlan, CalendarRequest, MatchdayImport } from "../api/admin";
import { nextMatchday } from "./admin/Matchdays";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];
const sets = [
  { no: 9, name: "Fabled" },
  { no: 10, name: "Whispers in the Well" },
];

// fakeMatchdays answers the auth and matchday API from a little state and records every call.
function fakeMatchdays(audit: AuditEntry[] = [], layout: CalendarPlan = calendarPlan) {
  const calls: Call[] = [];
  const matchdays: Record<number, AdminMatchday[]> = {
    3: [
      { id: 1, no: 1, dateFrom: "2026-09-07", dateTo: "2026-09-20", setNo: 10, imported: false, matches: 10, reportBy: "", extensions: [] },
      { id: 2, no: 2, dateFrom: "2026-09-21", dateTo: "2026-10-04", setNo: 10, imported: false, matches: 0, reportBy: "", extensions: [] },
    ],
    2: [{ id: 7, no: 1, dateFrom: "2025-09-08", dateTo: "2025-09-21", setNo: 8, imported: true, matches: 10, reportBy: "", extensions: [] }],
  };
  const plan: MatchdayImport = {
    original: 3,
    originals: [3, 4],
    applied: false,
    changes: [
      { no: 2, action: "update", from: { dateFrom: "2026-09-21", dateTo: "2026-10-04", setNo: 10 }, to: { dateFrom: "2026-09-21", dateTo: "2026-10-03", setNo: 10 } },
      { no: 3, action: "create", from: null, to: { dateFrom: "2026-10-05", dateTo: "2026-10-18", setNo: null } },
    ],
  };
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      const m = url.match(/^\/api\/admin\/matchdays\/(\d+)(?:\/(\w+))?$/);
      if (method === "POST" && m) {
        const list = Object.values(matchdays).find((l) => l.some((md) => md.id === Number(m[1])))!;
        const md = list.find((x) => x.id === Number(m[1]))!;
        if (m[2] === "delete") {
          list.splice(list.indexOf(md), 1);
          return new Response(null, { status: 204 });
        }
        Object.assign(md, body);
        return json(md);
      }
      if (method === "GET" && url.startsWith("/api/admin/matchdays")) {
        const season = Number(new URL(url, "http://x").searchParams.get("season") ?? 3);
        return json({ season: seasons.find((s) => s.id === season), seasons, matchdays: matchdays[season], sets });
      }
      switch (`${method} ${url.replace(/\?.*/, "")}`) {
        case "GET /api/auth/me":
          return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
        case "POST /api/admin/matchdays": {
          const { season, ...settings } = body;
          const added: AdminMatchday = { id: 20, ...settings, imported: false, matches: 0, reportBy: "", extensions: [] };
          matchdays[season].push(added);
          return json(added);
        }
        case "POST /api/admin/matchdays/import":
          // The original's calendar only has Saison 3 and 4; this season is Saison 3.
          if ((body.original ?? body.season) === 2) return json({ original: 2, originals: [3, 4], changes: [], applied: false });
          return json({ ...plan, applied: !body.dryRun });
        case "GET /api/admin/seasons/3/calendar":
          return json({ season: 3, competitionFormat: "dach2027", events: [], matchdays: matchdays[3], presets: { dach2027: preset } });
        case "POST /api/admin/seasons/3/calendar":
          return json({ ...layout, applied: !body.dryRun });
        case "GET /api/admin/audit":
          return json({ entries: audit, next: null });
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const preset: CalendarRequest = {
  start: "2027-02-15",
  matchdays: 2,
  baseWeeks: 3,
  events: [{ kind: "extension", name: "DLC Turin", dateFrom: "2027-03-05", dateTo: "2027-03-07" }],
};

const calendarPlan: CalendarPlan = {
  windows: [
    {
      no: 1,
      action: "update",
      from: { dateFrom: "2026-09-07", dateTo: "2026-09-20", setNo: 10 },
      to: { dateFrom: "2027-02-15", dateTo: "2027-03-14", setNo: 10 },
      reportBy: "2027-02-21",
      weeks: 4,
      extensions: [{ name: "DLC Turin", from: "2027-03-01", to: "2027-03-07" }],
      started: false,
      matches: 10,
      suggestedSetNo: null,
      stranded: [],
    },
    {
      no: 2,
      action: "update",
      from: { dateFrom: "2026-09-21", dateTo: "2026-10-04", setNo: 10 },
      to: { dateFrom: "2027-03-15", dateTo: "2027-04-04", setNo: 10 },
      reportBy: "2027-03-21",
      weeks: 3,
      extensions: [],
      started: false,
      matches: 0,
      suggestedSetNo: null,
      stranded: [],
    },
  ],
  events: preset.events,
  eventsChanged: true,
  kept: [],
  applied: false,
};

const render = (route: string) => renderWithProviders(<App />, { route });

test("the season calendar is laid out from the 2027 preset after a preview", async () => {
  const calls = fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage");
  await user.click(await screen.findByRole("button", { name: "Saisonkalender" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Saisonkalender für Saison 3" }));
  expect(await dialog.findByDisplayValue("DLC Turin")).toBeInTheDocument();
  expect(dialog.getByRole("button", { name: "Übernehmen" })).toBeDisabled();

  await user.click(dialog.getByRole("button", { name: "Vorschau" }));
  expect(await dialog.findByText("0 neu, 2 geändert.")).toBeInTheDocument();
  expect(dialog.getByText("Termin melden bis 21. Februar 2027 · verlängert: DLC Turin")).toBeInTheDocument();
  expect(calls.find((c) => c.url === "/api/admin/seasons/3/calendar" && c.method === "POST")?.body).toEqual({ ...preset, dryRun: true });

  // Changing the form after the preview asks for a new one.
  await user.clear(dialog.getByLabelText("Spieltage"));
  await user.type(dialog.getByLabelText("Spieltage"), "3");
  expect(dialog.getByRole("button", { name: "Übernehmen" })).toBeDisabled();
  await user.clear(dialog.getByLabelText("Spieltage"));
  await user.type(dialog.getByLabelText("Spieltage"), "2");

  await user.click(dialog.getByRole("button", { name: "Übernehmen" }));
  expect(await screen.findByText("Kalender angelegt: 0 neu, 2 geändert")).toBeInTheDocument();
  expect(calls.filter((c) => c.url === "/api/admin/seasons/3/calendar").map((c) => c.body)).toContainEqual({ ...preset, dryRun: false });
});

test("a calendar that would strand an agreed date can't be applied; a kept set can be replaced", async () => {
  const [first, second] = calendarPlan.windows;
  const plan: CalendarPlan = {
    ...calendarPlan,
    windows: [
      { ...first, stranded: [{ id: 7, matchday: 1, teamA: "Team A", teamB: "Team B", scheduledAt: "2027-03-10T18:00:00Z" }] },
      { ...second, suggestedSetNo: 11 },
    ],
  };
  const calls = fakeMatchdays([], plan);
  const user = userEvent.setup();
  render("/admin/spieltage");
  await user.click(await screen.findByRole("button", { name: "Saisonkalender" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Saisonkalender für Saison 3" }));
  await dialog.findByDisplayValue("DLC Turin");
  await user.click(dialog.getByRole("button", { name: "Vorschau" }));
  expect(await dialog.findByText(/Ein vereinbarter Termin läge außerhalb seines Spieltags/)).toBeInTheDocument();
  expect(dialog.getByText(/^Team A – Team B am .* läge außerhalb des Fensters$/)).toBeInTheDocument();
  expect(dialog.getByText(/Der Kalender würde Set 11 .*wählen\./)).toBeInTheDocument();
  expect(dialog.getByRole("button", { name: "Übernehmen" })).toBeDisabled();

  await user.click(dialog.getByLabelText(/Sets der noch nicht begonnenen Spieltage/));
  await user.click(dialog.getByRole("button", { name: "Vorschau" }));
  await vi.waitFor(() =>
    expect(calls.filter((c) => c.url === "/api/admin/seasons/3/calendar" && c.method === "POST").at(-1)?.body).toEqual({
      ...preset,
      overrideSets: true,
      dryRun: true,
    }),
  );
});

test("nextMatchday follows the last matchday", () => {
  expect(nextMatchday([])).toEqual({ no: 1, dateFrom: "", dateTo: "", setNo: null });
  const last: AdminMatchday = { id: 1, no: 4, dateFrom: "2026-10-19", dateTo: "2026-11-01", setNo: 10, imported: false, matches: 0, reportBy: "", extensions: [] };
  expect(nextMatchday([last])).toEqual({ no: 5, dateFrom: "2026-11-02", dateTo: "2026-11-15", setNo: 10 });
});

test("/admin/spieltage lists the current season's matchdays and switches seasons", async () => {
  const calls = fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage");
  const row = (await screen.findByText("Spieltag 1")).closest("tr")!;
  expect(within(row).getAllByText("Set 10 · Whispers in the Well").length).toBeGreaterThan(0);
  expect(within(row).getByText("07.09.–20.09.2026")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Spieltage" })).toHaveAttribute("aria-current", "page");

  await user.click(screen.getByLabelText("Saison"));
  await user.click(await screen.findByRole("option", { name: "Saison 2" }));
  expect(await screen.findByText("Importiert")).toBeInTheDocument();
  expect(calls.some((c) => c.url === "/api/admin/matchdays?season=2")).toBe(true);
});

test("a new matchday is suggested after the last one; one with matches can't be deleted", async () => {
  const calls = fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage");
  await user.click(await screen.findByRole("button", { name: "Neuer Spieltag" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Neuer Spieltag" }));
  expect(dialog.getByLabelText("Nummer")).toHaveValue(3);
  expect(dialog.getByLabelText("Beginn")).toHaveValue("2026-10-05");
  expect(dialog.getByLabelText("Ende")).toHaveValue("2026-10-18");
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({ season: 3, no: 3, dateFrom: "2026-10-05", dateTo: "2026-10-18", setNo: 10 });

  await user.click(screen.getByRole("button", { name: "Aktionen für Spieltag 1" }));
  expect(await screen.findByRole("menuitem", { name: /^Löschen.*schon Spiele/ })).toHaveAttribute("aria-disabled", "true");
  await user.keyboard("{Escape}");
  await user.click(screen.getByRole("button", { name: "Aktionen für Spieltag 2" }));
  await user.click(await screen.findByRole("menuitem", { name: "Löschen" }));
  await user.click(within(await screen.findByRole("dialog", { name: "Spieltag 2 löschen?" })).getByRole("button", { name: "Löschen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/matchdays/2/delete")).toBe(true));
});

test("editing a matchday sends its new set", async () => {
  const calls = fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Spieltag 2" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Spieltag 2 bearbeiten" }));
  await user.click(dialog.getByLabelText("Set"));
  await user.click(await screen.findByRole("option", { name: "Kein Set" }));
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.url === "/api/admin/matchdays/2")?.body).toEqual({ no: 2, dateFrom: "2026-09-21", dateTo: "2026-10-04", setNo: null });
});

test("the original's calendar is previewed before it is applied", async () => {
  const calls = fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage");
  await user.click(await screen.findByRole("button", { name: "Kalender der alten Seite" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Kalender für Saison 3 übernehmen" }));

  // The preview loads on opening; the server picks the original's season.
  expect(await dialog.findByText("Aus Saison 3 der alten Seite: 1 neu, 1 geändert.")).toBeInTheDocument();
  expect(dialog.getByText("21.09.–04.10.2026")).toBeInTheDocument();
  expect(dialog.getByText("neu")).toBeInTheDocument();
  expect(calls.find((c) => c.url === "/api/admin/matchdays/import")?.body).toEqual({ season: 3, dryRun: true });

  // Another season of the original's can be read instead.
  await user.click(dialog.getByLabelText("Saison der alten Seite"));
  expect(await screen.findByRole("option", { name: "Saison 4" })).toBeInTheDocument();
  await user.keyboard("{Escape}");

  await user.click(await dialog.findByRole("button", { name: "Übernehmen" }));
  expect(await screen.findByText("Kalender übernommen: 1 neu, 1 geändert")).toBeInTheDocument();
  expect(calls.filter((c) => c.url === "/api/admin/matchdays/import").map((c) => c.body)).toContainEqual({ season: 3, original: 3, dryRun: false });
});

test("a season the original's calendar lacks has nothing to apply", async () => {
  fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage?saison=2");
  await user.click(await screen.findByRole("button", { name: "Kalender der alten Seite" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Kalender für Saison 2 übernehmen" }));
  expect(await dialog.findByText(/keinen Kalender für Saison 2/)).toBeInTheDocument();
  expect(dialog.getByRole("button", { name: "Übernehmen" })).toBeDisabled();
  expect(dialog.getByRole("combobox", { name: "Saison der alten Seite" })).toHaveTextContent("Saison 2");

  // Picking one the calendar has shows its changes.
  await user.click(dialog.getByLabelText("Saison der alten Seite"));
  await user.click(await screen.findByRole("option", { name: "Saison 3" }));
  expect(await dialog.findByText("Aus Saison 3 der alten Seite: 1 neu, 1 geändert.")).toBeInTheDocument();
});

test("the activity log spells out matchday changes", async () => {
  fakeMatchdays([
    { id: 2, at: "2026-11-06T09:00:00Z", actor: { id: 1, email: "kim@example.org", name: "Kim" }, action: "matchday.update", target: "Saison 3, Spieltag 1", detail: { from: { dateTo: "2026-09-20" }, to: { dateTo: "2026-09-19" } } },
    { id: 1, at: "2026-11-05T09:00:00Z", actor: { id: 1, email: "kim@example.org", name: "Kim" }, action: "matchday.import", target: "Saison 3", detail: { original: 3, created: 9, updated: 0 } },
  ]);
  render("/admin/aktivitaet");
  expect(await screen.findByText("Ende: 2026-09-20 → 2026-09-19")).toBeInTheDocument();
  expect(screen.getByText("Saison der alten Seite: 3, neu: 9, geändert: 0")).toBeInTheDocument();
  expect(screen.getByText("hat den Kalender der alten Seite übernommen")).toBeInTheDocument();
});
