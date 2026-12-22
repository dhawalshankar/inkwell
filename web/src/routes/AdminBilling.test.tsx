import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminBilling, TeamBilling } from "../api/adminBilling";
import { formatEuro, parseEuro } from "../lib/money";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];

const row = (id: number, name: string, over: Partial<TeamBilling> = {}): TeamBilling => ({
  team: { id, slug: name.toLowerCase(), name },
  division: 1,
  status: "open",
  amountCents: 20000,
  defaultAmountCents: 20000,
  amountSetCents: null,
  paidOn: null,
  note: null,
  updatedAt: null,
  overdue: false,
  ...over,
});

function fakeBilling(over: Partial<AdminBilling> = {}) {
  const calls: Call[] = [];
  const data: AdminBilling = {
    season: seasons[0],
    format: "legacy",
    seasons,
    dueOn: "2026-11-09",
    teams: [
      row(1, "Glimmer", { overdue: true }),
      row(2, "Funken", { status: "paid", paidOn: "2026-11-01", note: "Überwiesen" }),
      row(3, "Kobolde", { division: 2, amountCents: 6000, defaultAmountCents: 6000 }),
    ],
    ...over,
  };
  const json = (b: unknown, status = 200) => Response.json(b, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method, url, body });
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      if (method === "GET" && url.startsWith("/api/admin/billing")) return json(data);
      if (method === "POST" && url === "/api/admin/billing/3/1") return json(row(1, "Glimmer", { ...body, amountSetCents: body.amountCents }));
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

test("euros are German and read back as cents", () => {
  expect(formatEuro(20000).replace(/\s/g, " ")).toBe("200,00 €");
  expect(parseEuro("200")).toBe(20000);
  expect(parseEuro("60,5")).toBe(6050);
  expect(parseEuro("1.200,00 €")).toBe(120000);
  expect(parseEuro("viel")).toBeNull();
  expect(parseEuro("-5")).toBeNull();
});

test("/admin/beitraege shows each team's fee by division, the due day and overdue ones", async () => {
  fakeBilling();
  renderWithProviders(<App />, { route: "/admin/beitraege" });
  const glimmer = (await screen.findByText("Glimmer")).closest("tr")!;
  expect(within(glimmer).getByText("Offen")).toBeInTheDocument();
  expect(within(glimmer).getByText("Überfällig")).toBeInTheDocument();
  expect(within(glimmer).getByText(/200,00/)).toBeInTheDocument();
  const funken = screen.getByText("Funken").closest("tr")!;
  expect(within(funken).getByText("Bezahlt")).toBeInTheDocument();
  expect(within(funken).getByText("am 1. November 2026")).toBeInTheDocument();
  expect(screen.getByText("Kobolde").closest("tr")).toHaveTextContent("60,00");
  expect(screen.getByText("Fällig vor dem ersten Spieltag, 9. November 2026.")).toBeInTheDocument();
});

test("a season under the 2027 concept has no due day and quotes no old rules", async () => {
  fakeBilling({ format: "dach2027", dueOn: null });
  renderWithProviders(<App />, { route: "/admin/beitraege" });
  expect(await screen.findByText(/entschieden ist das noch nicht/)).toBeInTheDocument();
  expect(screen.queryByText(/Regelwerk §1.2|erste Spieltag/)).not.toBeInTheDocument();
});

test("the status dialog saves status, amount, payment day and note", async () => {
  const calls = fakeBilling();
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/admin/beitraege" });
  const glimmer = (await screen.findByText("Glimmer")).closest("tr")!;
  await user.click(within(glimmer).getByRole("button", { name: "Aktionen für Glimmer" }));
  await user.click(await screen.findByRole("menuitem", { name: "Status ändern" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Beitrag von Glimmer" }));
  expect(dialog.queryByLabelText("Bezahlt am")).not.toBeInTheDocument();
  await user.click(dialog.getByLabelText("Status"));
  await user.click(await screen.findByRole("option", { name: "Bezahlt" }));
  await user.type(dialog.getByLabelText("Bezahlt am"), "2026-11-07");
  await user.type(dialog.getByLabelText("Betrag in Euro"), "150,5");
  await user.type(dialog.getByLabelText("Notiz"), "Rabatt");
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/billing/3/1",
    body: { status: "paid", amountCents: 15050, paidOn: "2026-11-07", note: "Rabatt" },
  });
});

test("an amount that isn't one is refused before it is sent", async () => {
  const calls = fakeBilling();
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/admin/beitraege" });
  const glimmer = (await screen.findByText("Glimmer")).closest("tr")!;
  await user.click(within(glimmer).getByRole("button", { name: "Aktionen für Glimmer" }));
  await user.click(await screen.findByRole("menuitem", { name: "Status ändern" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Beitrag von Glimmer" }));
  await user.type(dialog.getByLabelText("Betrag in Euro"), "viel");
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  expect(await dialog.findByText("Bitte gib einen Betrag wie 200 oder 60,50 an.")).toBeInTheDocument();
  expect(calls.some((c) => c.method === "POST")).toBe(false);
});
