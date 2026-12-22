import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { ManagerBilling, ManagerSurvey } from "../api/managerSurveys";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const open: ManagerSurvey = {
  id: 1,
  title: "Streaming",
  intro: "Kurze Umfrage.",
  state: "open",
  closesAt: null,
  answers: null,
  submittedAt: null,
  questions: [
    { id: "q1", kind: "text", label: "Wie läuft es?", options: [], required: true },
    { id: "q2", kind: "choice", label: "Wann spielt ihr?", options: ["Unter der Woche", "Am Wochenende"], required: false },
    { id: "q3", kind: "multi", label: "Plattformen", options: ["Twitch", "YouTube"], required: false },
    { id: "q4", kind: "yesno", label: "Streamt ihr selbst?", options: [], required: true },
  ],
};

const closed: ManagerSurvey = {
  ...open,
  id: 2,
  title: "Alt",
  state: "closed",
  answers: { q1: "gut", q4: true, q3: ["Twitch"] },
  submittedAt: "2026-10-05T10:00:00Z",
};

const fee: ManagerBilling = {
  season: { id: 3, name: "Saison 3" },
  format: "legacy",
  division: 1,
  status: "invoiced",
  amountCents: 20000,
  paidOn: null,
  note: "Rechnung kommt per Mail.",
  dueOn: "2026-11-09",
  overdue: true,
};

const dashboard = {
  team: { slug: "glimmer-gang", name: "Glimmer Gang", short: null, discord: "", founded: "", logoUrl: null, logoScale: 1 },
  season: { id: 3, name: "Saison 3" },
  division: 1,
  roster: [],
  matches: [],
  onboarding: [],
};

function fakeManager(surveys: ManagerSurvey[], billing: ManagerBilling = fee) {
  const calls: Call[] = [];
  const json = (b: unknown, status = 200) => Response.json(b, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method, url, body });
      if (url === "/api/auth/me") return json({ account: { id: 7, email: "mo@example.org", name: "Mo", roles: ["manager"] } });
      if (url === "/api/manager/teams") return json([{ slug: "glimmer-gang", name: "Glimmer Gang", logoUrl: null }]);
      if (url === "/api/public/logos") return json({ teams: {} });
      if (url === "/api/manager/team/glimmer-gang") return json(dashboard);
      if (url === "/api/manager/team/glimmer-gang/surveys") return json({ surveys });
      if (url === "/api/manager/team/glimmer-gang/billing") return json(billing);
      if (method === "POST" && url === "/api/manager/team/glimmer-gang/surveys/1") {
        if (!body.answers.q1) return json({ error: { code: "bad_request", message: "Diese Frage braucht eine Antwort.", field: "q1" } }, 400);
        return json({ ...open, answers: body.answers, submittedAt: "2026-11-08T12:00:00Z" });
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

test("a manager answers an open survey; a missing required answer shows at its question", async () => {
  const calls = fakeManager([open]);
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/manager/umfragen" });
  const card = within(await screen.findByRole("region", { name: "Streaming" }));
  expect(card.getByText("Noch offen")).toBeInTheDocument();

  await user.click(card.getByRole("button", { name: "Antworten speichern" }));
  expect(await card.findByText("Diese Frage braucht eine Antwort.")).toBeInTheDocument();

  await user.type(card.getByLabelText("Wie läuft es?"), "gut");
  await user.click(card.getByRole("radio", { name: "Am Wochenende" }));
  await user.click(card.getByRole("checkbox", { name: "Twitch" }));
  await user.click(card.getByRole("checkbox", { name: "YouTube" }));
  await user.click(card.getByRole("checkbox", { name: "Twitch" }));
  await user.click(card.getByRole("radio", { name: "Nein" }));
  await user.click(card.getByRole("button", { name: "Antworten speichern" }));
  await vi.waitFor(() => expect(calls.filter((c) => c.method === "POST")).toHaveLength(2));
  expect(calls.filter((c) => c.method === "POST")[1].body).toEqual({ answers: { q1: "gut", q2: "Am Wochenende", q3: ["YouTube"], q4: false } });
});

test("a closed survey shows the team's answers and no form", async () => {
  fakeManager([closed]);
  renderWithProviders(<App />, { route: "/manager/umfragen" });
  const card = within(await screen.findByRole("region", { name: "Alt" }));
  expect(card.getByText("Geschlossen")).toBeInTheDocument();
  expect(card.getByText("Twitch")).toBeInTheDocument();
  expect(card.getByText("Ja")).toBeInTheDocument();
  expect(card.getAllByText("Keine Antwort")).toHaveLength(1);
  expect(card.queryByRole("button")).not.toBeInTheDocument();
});

test("without a survey the page says so", async () => {
  fakeManager([]);
  renderWithProviders(<App />, { route: "/manager/umfragen" });
  expect(await screen.findByText("Gerade gibt es keine Umfrage für euer Team.")).toBeInTheDocument();
});

test("/manager/beitrag shows the fee, its status, the due day and the admin's note", async () => {
  fakeManager([]);
  renderWithProviders(<App />, { route: "/manager/beitrag" });
  const card = within(await screen.findByRole("region", { name: "Beitrag Saison 3" }));
  expect(card.getByText("In Rechnung gestellt")).toBeInTheDocument();
  expect(card.getByText("Überfällig")).toBeInTheDocument();
  expect(card.getByText(/200,00/)).toBeInTheDocument();
  expect(card.getByText("9. November 2026")).toBeInTheDocument();
  expect(card.getByText("Rechnung kommt per Mail.")).toBeInTheDocument();
  expect(card.getByText(/ist nicht spielberechtigt/)).toBeInTheDocument();
  expect(screen.getByText(/Regelwerk §1.2/)).toBeInTheDocument();
});

test("/manager/beitrag quotes no old rules in a season under the 2027 concept", async () => {
  fakeManager([], { ...fee, season: { id: 4, name: "Saison 4" }, format: "dach2027" });
  renderWithProviders(<App />, { route: "/manager/beitrag" });
  await screen.findByRole("region", { name: "Beitrag Saison 4" });
  expect(screen.getByText(/entschieden ist das noch nicht/)).toBeInTheDocument();
  expect(screen.queryByText(/Regelwerk §|nicht spielberechtigt/)).not.toBeInTheDocument();
});

test("a team that isn't entered sees that instead of a fee", async () => {
  fakeManager([], { ...fee, division: null, status: null, amountCents: null, dueOn: null, note: null, overdue: false });
  renderWithProviders(<App />, { route: "/manager/beitrag" });
  expect(await screen.findByText("Euer Team ist für die Saison 3 nicht gemeldet.")).toBeInTheDocument();
});

test("the overview points to the fee and to a survey that waits", async () => {
  fakeManager([open]);
  renderWithProviders(<App />, { route: "/manager" });
  const panel = within(await screen.findByRole("region", { name: "Beitrag und Umfragen" }));
  expect(await panel.findByText(/Beitrag: In Rechnung gestellt, 200,00/)).toBeInTheDocument();
  expect(panel.getByText("Überfällig")).toBeInTheDocument();
  expect(await panel.findByText("Eine Umfrage wartet auf eure Antwort.")).toBeInTheDocument();
  expect(panel.getByRole("link", { name: "Zu den Umfragen" })).toHaveAttribute("href", "/manager/umfragen");
});
