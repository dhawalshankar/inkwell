import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { Analytics } from "../api/adminAnalytics";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

function analytics(days: number): Analytics {
  const first = Date.parse("2026-11-30") - (days - 1) * 86_400_000;
  const perDay = Array.from({ length: days }, (_, i) => ({ day: new Date(first + i * 86_400_000).toISOString().slice(0, 10), count: i === 2 ? 40 : 2 }));
  const total = perDay.reduce((n, d) => n + d.count, 0);
  return {
    days,
    from: perDay[0].day,
    to: perDay[days - 1].day,
    total,
    perDay,
    top: [
      { path: "/tabelle", count: 30, share: 30 / total },
      { path: "/team/soot-crows", count: 12, share: 12 / total },
      { path: "(andere)", count: 3, share: 3 / total },
    ],
    areas: [
      { area: "players", pages: 200, count: 53, share: 53 / total },
      { area: "table", pages: 1, count: 30, share: 30 / total },
      { area: "teams", pages: 1, count: 12, share: 12 / total },
      { area: "capped", pages: 1, count: 3, share: 3 / total },
    ],
  };
}

function fakeAnalytics(empty = false) {
  const urls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      urls.push(url);
      if (url === "/api/auth/me") return Response.json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      const m = url.match(/^\/api\/admin\/analytics\?days=(\d+)$/);
      if (m) return Response.json(empty ? { ...analytics(Number(m[1])), total: 0, top: [], areas: [] } : analytics(Number(m[1])));
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  return urls;
}

test("/admin/analyse shows the views per day and the most viewed pages", async () => {
  const urls = fakeAnalytics();
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/admin/analyse" });
  const chart = await screen.findByRole("img", { name: /Aufrufe pro Tag in den letzten 30 Tagen: 98 insgesamt, am meisten am 03\.11\.2026 mit 40/ });
  expect(chart.querySelectorAll("rect")).toHaveLength(30);
  expect(urls).toContain("/api/admin/analytics?days=30");
  expect(screen.getAllByRole("definition").map((d) => d.textContent)).toEqual(["98", "3", "40"]);

  const areas = screen.getByRole("columnheader", { name: "Bereich" }).closest("table")!;
  expect(within(areas).getAllByRole("row").slice(1).map((r) => within(r).getAllByRole("cell").map((c) => c.textContent))).toEqual([
    ["Spieler", "200", "53", "54,1 %"],
    ["Tabelle", "1", "30", "30,6 %"],
    ["Teams", "1", "12", "12,2 %"],
    ["Nicht zugeordnet", "–", "3", "3,1 %"],
  ]);

  const top = screen.getByRole("link", { name: "/tabelle" }).closest("table")!;
  expect(within(top).getByRole("link", { name: "/team/soot-crows" })).toHaveAttribute("href", "/team/soot-crows");
  expect(within(top).getByText("Weitere Seiten")).toBeInTheDocument();
  expect(within(top).getByText("30,6 %")).toBeInTheDocument();

  await user.click(screen.getByText("Als Tabelle"));
  expect(screen.getByRole("cell", { name: "40" })).toBeVisible();

  await user.click(screen.getByLabelText("Zeitraum"));
  await user.click(await screen.findByRole("option", { name: "90 Tage" }));
  expect(await screen.findByRole("img", { name: /letzten 90 Tagen/ })).toBeInTheDocument();
  expect(urls).toContain("/api/admin/analytics?days=90");
});

test("?tage= picks the range, and an empty one says so", async () => {
  const urls = fakeAnalytics(true);
  renderWithProviders(<App />, { route: "/admin/analyse?tage=365" });
  expect(await screen.findByText(/noch niemand eine Seite aufgerufen/)).toBeInTheDocument();
  expect(urls).toContain("/api/admin/analytics?days=365");
  expect(screen.getByLabelText("Zeitraum")).toHaveTextContent("Ein Jahr");
});
