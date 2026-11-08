import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminWarnings, Warning, WarningCategory } from "../api/adminWarnings";
import { renderWithProviders } from "../test/render";
import { activeCounts } from "./admin/Warnings";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const categories: WarningCategory[] = [
  { id: 1, name: "Verspätung", description: "Nicht rechtzeitig spielbereit.", penalty: "warning", points: null, sortOrder: 10, active: true, uses: 2 },
  { id: 6, name: "Punktabzug", description: "", penalty: "point_deduction", points: 2, sortOrder: 60, active: true, uses: 1 },
  { id: 8, name: "Alt", description: "", penalty: "warning", points: null, sortOrder: 90, active: false, uses: 0 },
];

const warning = (id: number, extra: Partial<Warning> = {}): Warning => ({
  id,
  team: { id: 1, name: "Ink Crows" },
  player: { id: 11, name: "Kim" },
  match: null,
  category: { id: 1, name: "Verspätung" },
  penalty: "warning",
  note: "",
  issuedBy: "Demo-Admin",
  issuedAt: "2026-10-01T18:00:00Z",
  revokedAt: null,
  deduction: null,
  deletable: false,
  ...extra,
});

function state(): AdminWarnings {
  return {
    season: { id: 3, name: "Saison 3", current: true },
    seasons: [{ id: 3, name: "Saison 3", current: true }],
    penalties: ["warning", "game_loss", "match_loss", "point_deduction", "disqualification", "team_ban"],
    categories,
    warnings: [
      warning(3, { team: { id: 2, name: "Lore Owls" }, player: null, category: { id: 6, name: "Punktabzug" }, penalty: "point_deduction", note: "Kader zu spät", deduction: { id: 9, points: 2 }, deletable: true }),
      warning(2, { note: "Tisch 2", match: 40 }),
      warning(1, { revokedAt: "2026-09-02T10:00:00Z" }),
    ],
    deductions: [{ id: 9, team: { id: 2, name: "Lore Owls" }, points: 2, reason: "Kader zu spät", warning: 3, createdBy: "Demo-Admin", createdAt: "2026-10-02T10:00:00Z" }],
    teams: [
      { id: 1, name: "Ink Crows", slug: "ink-crows", division: 1, players: [{ id: 11, name: "Kim" }, { id: 12, name: "Alex" }] },
      { id: 2, name: "Lore Owls", slug: "lore-owls", division: 1, players: [{ id: 21, name: "Sam" }] },
    ],
    matches: [{ id: 40, matchday: 4, stage: "regular", teamA: 1, teamB: 2, scheduledAt: null }],
    deleteHours: 24,
  };
}

// fakeWarnings answers the auth and warnings API and records every call; post
// answers POSTs that need more than an empty success.
function fakeWarnings(post: (url: string, body: unknown) => Response | undefined = () => undefined) {
  const calls: Call[] = [];
  const data = state();
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (method === "GET" && url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      if (method === "GET" && url.startsWith("/api/admin/warnings")) return json(data);
      if (method === "GET" && url === "/api/public/logos") return json({ teams: {}, scales: {} });
      if (method === "POST") {
        const answer = post(url, body);
        if (answer) return answer;
        if (url.endsWith("/delete")) return new Response(null, { status: 204 });
        return json({});
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });

test("activeCounts counts only active warnings, per player and per team", () => {
  const counts = activeCounts(state().warnings);
  expect(counts.players).toEqual([{ id: 11, name: "Kim", team: "Ink Crows", count: 1 }]);
  expect(counts.teams.map((x) => [x.name, x.count, x.teamOnly])).toEqual([
    ["Ink Crows", 1, 0],
    ["Lore Owls", 1, 1],
  ]);
});

test("/admin/verwarnungen lists the season's warnings, revoked ones marked, and filters by team", async () => {
  fakeWarnings();
  const user = userEvent.setup();
  render("/admin/verwarnungen");
  const owls = (await screen.findByText("Kader zu spät", { selector: "td" })).closest("tr")!;
  expect(within(owls).getByText("−2 Pkt.")).toBeInTheDocument();
  expect(within(owls).getByText("ganzes Team")).toBeInTheDocument();
  const rows = screen.getAllByRole("row").slice(1);
  expect(rows).toHaveLength(3);
  expect(within(rows[1]).getByText("Spieltag 4: Ink Crows – Lore Owls")).toBeInTheDocument();
  expect(rows[2]).toHaveClass("opacity-60");
  expect(within(rows[2]).getByText("Zurückgezogen")).toBeInTheDocument();
  expect(within(screen.getByRole("list", { name: "Je Person" })).getByText("Kim (Ink Crows)").nextSibling).toHaveTextContent("1");
  expect(screen.getByRole("link", { name: "Verwarnungen" })).toHaveAttribute("aria-current", "page");

  await user.click(screen.getByLabelText("Team"));
  await user.click(await screen.findByRole("option", { name: "Lore Owls" }));
  expect(screen.getAllByRole("row")).toHaveLength(2);
});

test("a warning in a deduction category takes its points in the same step", async () => {
  const calls = fakeWarnings();
  const user = userEvent.setup();
  render("/admin/verwarnungen");
  await user.click(await screen.findByRole("button", { name: "Neue Verwarnung" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Neue Verwarnung" }));
  expect(dialog.getByRole("button", { name: "Anlegen" })).toBeDisabled();

  await user.click(dialog.getByLabelText("Team"));
  await user.click(await screen.findByRole("option", { name: "Ink Crows" }));
  await user.click(dialog.getByLabelText("Person"));
  await user.click(await screen.findByRole("option", { name: "Kim" }));
  expect(dialog.getByText("Schon 1 aktive Verwarnung in dieser Saison.")).toBeInTheDocument();
  await user.click(dialog.getByLabelText("Kategorie"));
  expect(screen.queryByRole("option", { name: /^Alt/ })).not.toBeInTheDocument();
  await user.click(await screen.findByRole("option", { name: "Punktabzug (S4 Punktabzug)" }));
  expect(dialog.getByLabelText("Punkte")).toHaveValue(2);
  await user.type(dialog.getByLabelText("Grund"), "wiederholt");
  await user.type(dialog.getByLabelText("Notiz"), "zweimal zu spät");
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/warnings",
    body: { season: 3, team: 1, player: 11, match: null, category: 6, note: "zweimal zu spät", deduction: { points: 2, reason: "wiederholt" } },
  });
});

test("the server's complaint shows at the field it is about", async () => {
  fakeWarnings((url) =>
    url === "/api/admin/warnings/2"
      ? Response.json({ error: { code: "bad_request", message: "Diese Person steht in der Saison nicht im Kader des Teams.", field: "player" } }, { status: 400 })
      : undefined,
  );
  const user = userEvent.setup();
  render("/admin/verwarnungen");
  const [kim] = await screen.findAllByRole("button", { name: "Aktionen für die Verwarnung an Kim (Ink Crows)" });
  await user.click(kim);
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Verwarnung bearbeiten" }));
  expect(dialog.getByLabelText("Notiz")).toHaveValue("Tisch 2");
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  const message = await dialog.findByText("Diese Person steht in der Saison nicht im Kader des Teams.");
  expect(message.previousElementSibling).toContainElement(dialog.getByRole("combobox", { name: "Person" }));
});

test("revoking asks whether the deduction goes too; an old warning can't be deleted", async () => {
  const calls = fakeWarnings();
  const user = userEvent.setup();
  render("/admin/verwarnungen");
  await user.click(await screen.findByRole("button", { name: "Aktionen für die Verwarnung an Lore Owls" }));
  await user.click(await screen.findByRole("menuitem", { name: "Zurückziehen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Verwarnung zurückziehen?" }));
  const drop = dialog.getByLabelText("Den Punktabzug (2 Punkte) auch entfernen");
  expect(drop).toBeChecked();
  await user.click(drop);
  await user.click(dialog.getByRole("button", { name: "Zurückziehen" }));
  await vi.waitFor(() => expect(calls.find((c) => c.url === "/api/admin/warnings/3/revoke")?.body).toEqual({ withDeduction: false }));

  const [kim] = screen.getAllByRole("button", { name: "Aktionen für die Verwarnung an Kim (Ink Crows)" });
  await user.click(kim);
  expect(await screen.findByRole("menuitem", { name: /^Löschen.*24 Stunden/ })).toHaveAttribute("aria-disabled", "true");
});

test("categories: one in use can only be switched off", async () => {
  const calls = fakeWarnings();
  const user = userEvent.setup();
  render("/admin/verwarnungen?ansicht=kategorien");
  const row = (await screen.findByText("Nicht rechtzeitig spielbereit.")).closest("tr")!;
  expect(within(row).getAllByText("S1 Verwarnung").length).toBeGreaterThan(0);
  await user.click(screen.getByRole("button", { name: "Aktionen für Verspätung" }));
  expect(await screen.findByRole("menuitem", { name: /^Löschen.*abschalten/ })).toHaveAttribute("aria-disabled", "true");
  await user.click(screen.getByRole("menuitem", { name: "Abschalten" }));
  await vi.waitFor(() =>
    expect(calls.find((c) => c.url === "/api/admin/warning-categories/1")?.body).toEqual({
      name: "Verspätung",
      description: "Nicht rechtzeitig spielbereit.",
      penalty: "warning",
      points: null,
      sortOrder: 10,
      active: false,
    }),
  );
});

test("deductions list each team's total", async () => {
  fakeWarnings();
  render("/admin/verwarnungen?ansicht=abzuege");
  const totals = await screen.findByRole("list", { name: "Abzug je Team" });
  expect(within(totals).getByText("−2 Punkte")).toBeInTheDocument();
  expect(screen.getByText(/zu einer Verwarnung/)).toBeInTheDocument();
});
