import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeAll, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminMatchday, AuditEntry, MatchdayImport } from "../api/admin";
import { nextMatchday } from "./admin/Matchdays";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

// Radix Select opens on pointer events jsdom only half implements.
beforeAll(() => {
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.releasePointerCapture ??= () => {};
  Element.prototype.scrollIntoView ??= () => {};
});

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
function fakeMatchdays(audit: AuditEntry[] = []) {
  const calls: Call[] = [];
  const matchdays: Record<number, AdminMatchday[]> = {
    3: [
      { id: 1, no: 1, dateFrom: "2026-09-07", dateTo: "2026-09-20", setNo: 10, imported: false, matches: 10 },
      { id: 2, no: 2, dateFrom: "2026-09-21", dateTo: "2026-10-04", setNo: 10, imported: false, matches: 0 },
    ],
    2: [{ id: 7, no: 1, dateFrom: "2025-09-08", dateTo: "2025-09-21", setNo: 8, imported: true, matches: 10 }],
  };
  const plan: MatchdayImport = {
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
          const added: AdminMatchday = { id: 20, ...settings, imported: false, matches: 0 };
          matchdays[season].push(added);
          return json(added);
        }
        case "POST /api/admin/matchdays/import":
          if (body.text.includes("kaputt")) return json({ error: { code: "bad_request", message: "Zeile 1: „kaputt“ ist keine Spieltagsnummer." } }, 400);
          return json({ ...plan, applied: !body.dryRun });
        case "GET /api/admin/audit":
          return json({ entries: audit, next: null });
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });

test("nextMatchday follows the last matchday", () => {
  expect(nextMatchday([])).toEqual({ no: 1, dateFrom: "", dateTo: "", setNo: null });
  const last: AdminMatchday = { id: 1, no: 4, dateFrom: "2026-10-19", dateTo: "2026-11-01", setNo: 10, imported: false, matches: 0 };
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
  expect(await screen.findByRole("menuitem", { name: /löschen geht nicht mehr/ })).toHaveAttribute("aria-disabled", "true");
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

test("the calendar import shows a preview before it applies", async () => {
  const calls = fakeMatchdays();
  const user = userEvent.setup();
  render("/admin/spieltage");
  await user.click(await screen.findByRole("button", { name: "Kalender importieren" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Kalender für Saison 3 importieren" }));

  await user.type(dialog.getByLabelText("Kalender"), "kaputt");
  await user.click(dialog.getByRole("button", { name: "Vorschau" }));
  expect(await dialog.findByText(/Zeile 1: „kaputt“/)).toBeInTheDocument();

  await user.clear(dialog.getByLabelText("Kalender"));
  await user.type(dialog.getByLabelText("Kalender"), "2;21.9.2026;3.10.2026;10{enter}3;5.10.2026;18.10.2026");
  await user.click(dialog.getByRole("button", { name: "Vorschau" }));
  expect(await dialog.findByText("1 neu, 1 geändert.")).toBeInTheDocument();
  expect(dialog.getByText("21.09.–04.10.2026")).toBeInTheDocument();
  expect(dialog.getByText("neu")).toBeInTheDocument();
  expect(calls.filter((c) => c.url === "/api/admin/matchdays/import").map((c) => (c.body as { dryRun: boolean }).dryRun)).toEqual([true, true]);

  await user.click(dialog.getByRole("button", { name: "Übernehmen" }));
  expect(await screen.findByText("Kalender übernommen: 1 neu, 1 geändert")).toBeInTheDocument();
  expect(calls.filter((c) => c.url === "/api/admin/matchdays/import").at(-1)?.body).toEqual({ season: 3, text: "2;21.9.2026;3.10.2026;10\n3;5.10.2026;18.10.2026", dryRun: false });
});

test("the activity log spells out matchday changes", async () => {
  fakeMatchdays([
    { id: 2, at: "2026-11-06T09:00:00Z", actor: { id: 1, email: "kim@example.org", name: "Kim" }, action: "matchday.update", target: "Saison 3, Spieltag 1", detail: { from: { dateTo: "2026-09-20" }, to: { dateTo: "2026-09-19" } } },
    { id: 1, at: "2026-11-05T09:00:00Z", actor: { id: 1, email: "kim@example.org", name: "Kim" }, action: "matchday.import", target: "Saison 3", detail: { created: 9, updated: 0 } },
  ]);
  render("/admin/aktivitaet");
  expect(await screen.findByText("Ende: 2026-09-20 → 2026-09-19")).toBeInTheDocument();
  expect(screen.getByText("neu: 9, geändert: 0")).toBeInTheDocument();
  expect(screen.getByText("hat einen Kalender importiert")).toBeInTheDocument();
});
