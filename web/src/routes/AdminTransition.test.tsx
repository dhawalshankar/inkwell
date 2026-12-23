import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminTransition, AdminTransitionPage, TransitionTie } from "../api/adminTransition";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const seasons = [
  { id: 4, name: "Saison 4", current: false, format: "dach2027" },
  { id: 3, name: "Saison 3", current: true, format: "legacy" },
];

const rows = (prefix: string) =>
  Array.from({ length: 10 }, (_, i) => ({
    rank: i + 1,
    slug: `${prefix}${i + 1}`,
    name: `Team ${prefix}${i + 1}`,
    played: 9,
    points: 27 - 3 * i,
    gameWins: 0,
    gameLosses: 0,
  }));

const place = (level: "division1" | "division2" | "qualifier", position: number, slug: string) => ({ level, position, slug, name: `Team ${slug}` });

const ties: TransitionTie[] = [
  { id: "division1_division2", upper: place("division1", 10, "a10"), lower: place("division2", 3, "b3"), result: null },
  { id: "division2_qualifier", upper: place("division2", 10, "b10"), lower: place("qualifier", 5, "q5"), result: null },
];

function transition(more: Partial<AdminTransition> = {}): AdminTransition {
  return {
    id: 7,
    kind: "expansion_2027",
    from: seasons[1],
    to: seasons[0],
    frozenAt: "2026-12-19T10:00:00Z",
    division1: rows("a"),
    division2: rows("b"),
    qualifier: [],
    needed: 5,
    finalizedAt: null,
    preview: null,
    result: null,
    conflicts: [],
    blockers: ["qualifier"],
    publishedAt: null,
    stale: null,
    fixtures: [],
    ...more,
  };
}

const candidates = [1, 2, 3, 4, 5, 6].map((i) => ({ slug: `q${i}`, name: `Team q${i}` }));

function fake(data: AdminTransitionPage) {
  const calls: Call[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (method === "GET" && url.startsWith("/api/admin/transition")) return json(data);
      if (method === "POST" && url.endsWith("/publish")) return json({ entered: 24, kept: 0, transition: data.transition });
      if (method === "POST" && url.startsWith("/api/admin/transition")) return json(data.transition);
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = () => renderWithProviders(<App />, { route: "/admin/uebergang" });

test("a complete season is frozen into the next one", async () => {
  const calls = fake({ seasons, season: 3, transition: null, candidates });
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Tabelle einfrieren")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Saisonübergang" })).toHaveAttribute("aria-current", "page");
  await user.click(screen.getByRole("combobox", { name: "Nächste Saison" }));
  await user.click(await screen.findByRole("option", { name: "Saison 4" }));
  await user.click(screen.getByRole("button", { name: "Einfrieren" }));
  await vi.waitFor(() => expect(calls.find((c) => c.method === "POST")).toBeDefined());
  expect(calls.find((c) => c.method === "POST")).toEqual({ method: "POST", url: "/api/admin/transition", body: { from: 3, to: 4 } });
});

test("the qualifier ranking needs every rank before it can be finalized", async () => {
  const calls = fake({ seasons, season: 3, transition: transition(), candidates });
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("1. Team a1 · 27 Punkte")).toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "Division 1" })).toBeInTheDocument();
  expect(screen.queryByRole("heading", { name: "Liga 1" })).toBeNull();
  expect(screen.getByText("Die Quali-Platzierung ist noch nicht festgeschrieben.")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Veröffentlichen" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Festschreiben" })).toBeDisabled();
  for (let i = 1; i <= 5; i++) {
    await user.click(screen.getByRole("combobox", { name: `Platz ${i}` }));
    await user.click(await screen.findByRole("option", { name: `Team q${i}` }));
  }
  await user.click(screen.getByRole("button", { name: "Festschreiben" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/transition/7/qualifier",
    body: { teams: ["q1", "q2", "q3", "q4", "q5"], finalize: true },
  });
});

test("a level tie asks for the league's ruling instead of a captain decider", async () => {
  const calls = fake({
    seasons,
    season: 3,
    transition: transition({
      qualifier: candidates.slice(0, 5),
      finalizedAt: "2027-02-06T20:00:00Z",
      preview: { division1: [], division2: [], out: [], ties },
      blockers: ["ties"],
    }),
    candidates,
  });
  const user = userEvent.setup();
  render();
  const section = within((await screen.findByRole("heading", { name: /^Liga 1 gegen Liga 2/ })).closest("section")!);
  expect(section.getByText(/keinen automatischen Captain-Bo1/)).toBeInTheDocument();
  expect(section.getByRole("button", { name: "Ergebnis speichern" })).toBeDisabled();
  for (const [label, value] of [
    ["Tische Team a10", "2"],
    ["Tische Team b3", "2"],
    ["Spiele Team a10", "5"],
    ["Spiele Team b3", "5"],
  ]) {
    await user.clear(section.getByLabelText(label));
    await user.type(section.getByLabelText(label), value);
  }
  await user.click(section.getByRole("combobox", { name: "Sieger laut Ligaleitung" }));
  await user.click(await screen.findByRole("option", { name: "Team b3" }));
  await user.type(section.getByLabelText("Begründung der Entscheidung"), "Beschluss der Ligaleitung");
  await user.click(section.getByRole("button", { name: "Ergebnis speichern" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/transition/7/ties/division1_division2",
    body: { tablesUpper: 2, tablesLower: 2, gamesUpper: 5, gamesLower: 5, ruling: { winner: "b3", reason: "Beschluss der Ligaleitung" } },
  });
});

test("publishing asks for the season's name and happens once", async () => {
  const resolved = { ...ties[0], result: { tablesUpper: 3, tablesLower: 1, gamesUpper: 6, gamesLower: 2, winner: "a10", ruling: null, recordedAt: "" } };
  const calls = fake({
    seasons,
    season: 3,
    transition: transition({
      qualifier: candidates.slice(0, 5),
      finalizedAt: "2027-02-06T20:00:00Z",
      preview: { division1: [], division2: [], out: [], ties: [resolved, ties[1]] },
      result: { division1: [{ slug: "a1", name: "Team a1" }], division2: [{ slug: "b4", name: "Team b4" }], out: [{ slug: "b10", name: "Team b10" }] },
      blockers: [],
    }),
    candidates,
  });
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Sieger: Team a10")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Veröffentlichen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Ligen für Saison 4 veröffentlichen?" }));
  const confirm = dialog.getByRole("button", { name: "Veröffentlichen" });
  expect(confirm).toBeDisabled();
  await user.type(dialog.getByLabelText(/Namen der nächsten Saison/), "Saison 4");
  await user.click(confirm);
  await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/publish"))).toBe(true));
  expect(await screen.findByText("24 Teams eingetragen")).toBeInTheDocument();
});

test("a stale frozen table warns and points to discarding and refreezing", async () => {
  const calls = fake({
    seasons,
    season: 3,
    transition: transition({ stale: { reason: "changed", teams: ["Team a5"] }, blockers: ["qualifier", "stale"] }),
    candidates,
  });
  const user = userEvent.setup();
  render();
  const title = await screen.findByText("Die eingefrorene Tabelle ist veraltet");
  const alert = within(title.closest<HTMLElement>("[role=alert]")!);
  expect(alert.getByText(/Punktabzug\. Betroffen: Team a5\./)).toBeInTheDocument();
  expect(alert.getByText(/Verwirf ihn und friere die Tabelle neu ein/)).toBeInTheDocument();
  await user.click(alert.getByRole("button", { name: "Verwerfen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Übergang verwerfen?" }));
  await user.click(dialog.getByRole("button", { name: "Verwerfen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/transition/7/discard")).toBe(true));
});

test("a draft result is marked unpublished and names placements a ruling decided", async () => {
  const ruled = {
    ...ties[0],
    result: { tablesUpper: 2, tablesLower: 2, gamesUpper: 5, gamesLower: 5, winner: "b3", ruling: "Beschluss vom 1. März", recordedAt: "" },
  };
  fake({
    seasons,
    season: 3,
    transition: transition({
      qualifier: candidates.slice(0, 5),
      finalizedAt: "2027-02-06T20:00:00Z",
      preview: { division1: [], division2: [], out: [], ties: [ruled, ties[1]] },
      result: { division1: [{ slug: "b3", name: "Team b3" }], division2: [{ slug: "a10", name: "Team a10" }], out: [] },
      blockers: [],
    }),
    candidates,
  });
  render();
  expect(await screen.findByText("Entwurf, nicht veröffentlicht")).toBeInTheDocument();
  expect(screen.getByText(/erst mit der Veröffentlichung/)).toBeInTheDocument();
  expect(screen.getByText("Entscheidung der Ligaleitung")).toBeInTheDocument();
  expect(screen.getByText("Begründung: Beschluss vom 1. März")).toBeInTheDocument();
  expect(screen.getAllByText(/per Entscheidung der Ligaleitung \(Liga 1 gegen Liga 2\)/)).toHaveLength(2);
});

const finalized = (tieList: TransitionTie[], more: Partial<AdminTransition> = {}) =>
  transition({
    qualifier: candidates.slice(0, 5),
    finalizedAt: "2027-02-06T20:00:00Z",
    preview: { division1: [], division2: [], out: [], ties: tieList },
    blockers: ["ties"],
    ...more,
  });

test("a manual tie keeps its form while a level duel asks the league for its ruling", async () => {
  const awaiting = { ...ties[1], match: { id: 901, format: "dach2027", revision: 2, state: "ruling" as const, stale: false } };
  const calls = fake({ seasons, season: 3, transition: finalized([{ ...ties[0], match: null }, awaiting]), candidates });
  const user = userEvent.setup();
  render();
  const manual = within((await screen.findByRole("heading", { name: /^Liga 1 gegen Liga 2/ })).closest("section")!);
  expect(manual.getByLabelText("Tische Team a10")).toBeInTheDocument();
  const duel = within(screen.getByRole("heading", { name: /^Liga 2 gegen Quali/ }).closest("section")!);
  expect(duel.getByText("Spiel #901, Ergebnisstand 2")).toBeInTheDocument();
  expect(duel.getByText("Wartet auf Entscheidung")).toBeInTheDocument();
  expect(duel.queryByLabelText("Tische Team b10")).not.toBeInTheDocument();
  expect(duel.queryByRole("button", { name: "Ergebnis des Spiels übernehmen" })).not.toBeInTheDocument();
  const submit = duel.getByRole("button", { name: "Entscheidung eintragen" });
  expect(submit).toBeDisabled();
  await user.click(duel.getByRole("combobox", { name: "Sieger laut Ligaleitung" }));
  await user.click(await screen.findByRole("option", { name: "Team q5" }));
  await user.type(duel.getByLabelText("Begründung"), "Ratsbeschluss 7.2.");
  await user.click(submit);
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: "/api/admin/transition/7/ties/division2_qualifier/ruling",
    body: { revision: 2, winner: "q5", note: "Ratsbeschluss 7.2." },
  });
});

test("a tie whose duel changed is marked stale and takes the duel's result again", async () => {
  const stale = {
    ...ties[1],
    result: { tablesUpper: 3, tablesLower: 1, gamesUpper: 6, gamesLower: 2, winner: "b10", ruling: null, recordedAt: "" },
    match: { id: 901, format: "dach2027", revision: 3, state: "decided" as const, stale: true },
  };
  const open = { ...ties[0], match: { id: 900, format: "dach2027", state: "open" as const, stale: false } };
  const calls = fake({ seasons, season: 3, transition: finalized([open, stale], { blockers: ["tie_stale"] }), candidates });
  const user = userEvent.setup();
  render();
  const duel = within((await screen.findByRole("heading", { name: /^Liga 2 gegen Quali/ })).closest("section")!);
  expect(duel.getByText("Veraltet")).toBeInTheDocument();
  expect(duel.getByText(/hat sich geändert, seit die Relegation eingetragen wurde/)).toHaveAttribute("role", "alert");
  expect(screen.getByText(/passt nicht mehr zum Ergebnis ihres Spiels/)).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Veröffentlichen" })).toBeDisabled();
  const first = within(screen.getByRole("heading", { name: /^Liga 1 gegen Liga 2/ }).closest("section")!);
  expect(first.getByText("Spiel offen")).toBeInTheDocument();
  expect(first.queryByRole("button", { name: "Ergebnis des Spiels übernehmen" })).not.toBeInTheDocument();
  await user.click(duel.getByRole("button", { name: "Ergebnis des Spiels übernehmen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")?.url).toBe("/api/admin/transition/7/ties/division2_qualifier/sync");
});

test("a tie without a duel can get one in the next season", async () => {
  const calls = fake({ seasons, season: 3, transition: finalized([{ ...ties[0], match: null, canCreateFixture: true }, { ...ties[1], match: null }]), candidates });
  const user = userEvent.setup();
  render();
  const first = within((await screen.findByRole("heading", { name: /^Liga 1 gegen Liga 2/ })).closest("section")!);
  expect(first.getByText(/mit ihrem Kader für Saison 4, und die Bo3 zählen für deren ELO/)).toBeInTheDocument();
  const second = within(screen.getByRole("heading", { name: /^Liga 2 gegen Quali/ }).closest("section")!);
  expect(second.queryByRole("button", { name: "Relegationsduell anlegen" })).not.toBeInTheDocument();
  await user.click(first.getByRole("button", { name: "Relegationsduell anlegen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({ method: "POST", url: "/api/admin/transition/7/ties/division1_division2/fixture", body: {} });
});

test("a duel left over from an earlier freeze with other teams can be deleted", async () => {
  const fixtures = [
    { tie: "division1_division2" as const, matchId: 41, teamA: { slug: "a9", name: "Team a9" }, teamB: { slug: "b3", name: "Team b3" }, started: false, pairsTie: false },
  ];
  const calls = fake({ seasons, season: 3, transition: finalized([{ ...ties[0], match: { state: "teams", stale: false } }, { ...ties[1], match: null }], { fixtures }), candidates });
  const user = userEvent.setup();
  render();
  expect(await screen.findByText("Relegationsduelle in Saison 4")).toBeInTheDocument();
  expect(screen.getByText("Spiel #41: Team a9 – Team b3")).toBeInTheDocument();
  expect(screen.getByText(/stammt aus einem früheren Einfrieren/)).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Duell löschen" }));
  const dialog = within(await screen.findByRole("dialog"));
  await user.click(dialog.getByRole("button", { name: "Duell löschen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({ method: "POST", url: "/api/admin/transition/7/ties/division1_division2/fixture/delete", body: {} });
});

test("a played duel with other teams is never offered for deletion", async () => {
  const fixtures = [
    { tie: "division2_qualifier" as const, matchId: 42, teamA: { slug: "b10", name: "Team b10" }, teamB: { slug: "q6", name: "Team q6" }, started: true, pairsTie: false },
  ];
  fake({ seasons, season: 3, transition: finalized([{ ...ties[0], match: null }, { ...ties[1], match: { state: "teams", stale: false } }], { fixtures }), candidates });
  render();
  expect(await screen.findByText("Spiel #42: Team b10 – Team q6")).toBeInTheDocument();
  expect(screen.getByText(/Gespielte Duelle werden weder gelöscht noch umgeschrieben/)).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Duell löschen" })).not.toBeInTheDocument();
});
