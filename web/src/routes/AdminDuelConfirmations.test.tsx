import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { DuelAdminConfirmations } from "../api/adminDuelConfirmations";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

function fake(data: DuelAdminConfirmations, roles = ["admin"]) {
  const urls: string[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      urls.push(url);
      if (url === "/api/admin/duel-confirmations") return json(data);
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles } });
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return urls;
}

const crows = { slug: "crows", name: "Soot Crows" };
const badgers = { slug: "badgers", name: "Bramble Badgers" };

test("the history names admin, team, match, revision and reason", async () => {
  fake({
    season: { id: 4, name: "Saison 4" },
    entries: [
      { id: 2, matchId: 10, stage: "regular", matchdayNo: 1, teamA: crows, teamB: badgers, team: badgers, revision: 3, eventSeq: 40, adminId: 1, admin: "Kim", reason: "Manager telefonisch bestätigt", confirmedAt: "2027-02-20T12:00:00Z" },
      { id: 1, matchId: 13, stage: "final", matchdayNo: null, teamA: crows, teamB: badgers, team: crows, revision: 1, eventSeq: 9, adminId: 7, admin: "", reason: "Team offline", confirmedAt: "2027-02-19T12:00:00Z" },
    ],
  });
  renderWithProviders(<App />, { route: "/admin/admin-bestaetigungen" });
  expect(await screen.findByText("Manager telefonisch bestätigt")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Admin-Bestätigungen" })).toHaveAttribute("aria-current", "page");
  const rows = screen.getAllByRole("row").slice(1);
  expect(within(rows[0]).getByText("Spieltag 1 · Stand 3")).toBeInTheDocument();
  expect(within(rows[0]).getByText("Bramble Badgers")).toBeInTheDocument();
  expect(within(rows[0]).getByText("Kim")).toBeInTheDocument();
  expect(within(rows[1]).getByText("Finale · Stand 1")).toBeInTheDocument();
  expect(within(rows[1]).getByText("Konto #7")).toBeInTheDocument();
});

test("an empty season says so", async () => {
  fake({ season: { id: 4, name: "Saison 4" }, entries: [] });
  renderWithProviders(<App />, { route: "/admin/admin-bestaetigungen" });
  expect(await screen.findByText("In dieser Saison hat die Ligaleitung noch kein Ergebnis für ein Team bestätigt.")).toBeInTheDocument();
});

test("a manager doesn't get the history", async () => {
  const urls = fake({ season: null, entries: [] }, ["manager"]);
  renderWithProviders(<App />, { route: "/admin/admin-bestaetigungen" });
  await vi.waitFor(() => expect(urls).toContain("/api/auth/me"));
  await new Promise((r) => setTimeout(r, 50));
  expect(urls).not.toContain("/api/admin/duel-confirmations");
});
