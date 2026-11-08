import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { Survey, SurveyResponses } from "../api/adminSurveys";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];

const questions: Survey["questions"] = [
  { id: "q1", kind: "choice", label: "Wann spielt ihr?", options: ["Unter der Woche", "Am Wochenende"], required: true },
  { id: "q2", kind: "yesno", label: "Streamt ihr selbst?", options: [], required: false },
  { id: "q3", kind: "multi", label: "Plattformen", options: ["Twitch", "YouTube"], required: false },
];

const survey = (over: Partial<Survey>): Survey => ({
  id: 1,
  season: { id: 3, name: "Saison 3" },
  title: "Streaming",
  intro: "",
  questions,
  opensAt: "2026-11-02T10:00:00Z",
  closesAt: null,
  state: "open",
  responses: 1,
  audience: 4,
  ...over,
});

const responses: SurveyResponses = {
  survey: survey({}),
  responses: [
    {
      team: { slug: "glimmer-gang", name: "Glimmer Gang" },
      submittedAt: "2026-11-05T10:30:00Z",
      submittedBy: "Mo",
      answers: { q1: "Am Wochenende", q2: false, q3: ["Twitch", "YouTube"] },
    },
  ],
  missing: [
    { slug: "funkenflug", name: "Funkenflug Hamburg" },
    { slug: "kartenkobolde", name: "Kartenkobolde" },
  ],
};

function fakeSurveys(list: Survey[]) {
  const calls: Call[] = [];
  const json = (b: unknown, status = 200) => Response.json(b, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method, url, body });
      switch (`${method} ${url}`) {
        case "GET /api/auth/me":
          return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
        case "GET /api/admin/surveys":
          return json({ surveys: list, seasons });
        case "POST /api/admin/surveys":
          return json(survey({ id: 9, ...body, state: "draft", responses: 0, opensAt: null }));
        case "GET /api/admin/surveys/1/responses":
          return json(responses);
        case "POST /api/admin/surveys/2/open":
          return json(survey({ id: 2, state: "open" }));
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = () => renderWithProviders(<App />, { route: "/admin/umfragen" });

test("/admin/umfragen lists the surveys with state, audience and answers", async () => {
  fakeSurveys([survey({}), survey({ id: 2, title: "Entwurf", state: "draft", season: null, responses: 0, opensAt: null })]);
  render();
  const row = (await screen.findByText("Streaming")).closest("tr")!;
  expect(within(row).getByText("Offen")).toBeInTheDocument();
  expect(within(row).getByText("Teams der Saison 3 · 3 Fragen")).toBeInTheDocument();
  expect(within(row).getByText("1 von 4")).toBeInTheDocument();
  const draft = screen.getByText("Entwurf", { selector: "div" }).closest("tr")!;
  expect(within(draft).getByText("Entwurf", { selector: "span" })).toBeInTheDocument();
  expect(within(draft).getByText("Alle aktiven Teams · 3 Fragen")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Umfragen" })).toHaveAttribute("aria-current", "page");
});

test("the question builder adds, reorders and removes questions and sends their options", async () => {
  const calls = fakeSurveys([]);
  const user = userEvent.setup();
  render();
  await user.click(await screen.findByRole("button", { name: "Neue Umfrage" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Neue Umfrage" }));
  await user.type(dialog.getByLabelText("Titel"), "Termine");

  await user.click(dialog.getByRole("button", { name: "Frage hinzufügen" }));
  await user.type(dialog.getByLabelText("Fragetext (1)"), "Was ist los?");
  await user.click(dialog.getByRole("button", { name: "Frage hinzufügen" }));
  await user.type(dialog.getByLabelText("Fragetext (2)"), "Welcher Tag?");
  await user.click(dialog.getByLabelText("Art (2)"));
  await user.click(await screen.findByRole("option", { name: "Eine Antwort" }));
  await user.type(dialog.getByLabelText("Antworten (2)"), "Montag{Enter}Dienstag{Enter}{Enter}Mittwoch");
  await user.click(dialog.getByLabelText("Pflichtfrage (2)"));
  expect(dialog.getByRole("button", { name: "Frage 1 nach oben" })).toBeDisabled();
  expect(dialog.getByRole("button", { name: "Frage 2 nach unten" })).toBeDisabled();

  await user.click(dialog.getByRole("button", { name: "Frage 2 nach oben" }));
  expect(dialog.getByLabelText("Fragetext (1)")).toHaveValue("Welcher Tag?");
  expect(dialog.getByLabelText("Fragetext (2)")).toHaveValue("Was ist los?");

  await user.click(dialog.getByRole("button", { name: "Frage hinzufügen" }));
  await user.click(dialog.getByRole("button", { name: "Frage 3 entfernen" }));
  expect(dialog.queryByLabelText("Fragetext (3)")).not.toBeInTheDocument();

  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  await vi.waitFor(() => expect(calls.find((c) => c.method === "POST")).toBeDefined());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    season: null,
    title: "Termine",
    intro: "",
    closesAt: null,
    questions: [
      { kind: "choice", label: "Welcher Tag?", options: ["Montag", "Dienstag", "Mittwoch"], required: true },
      { kind: "text", label: "Was ist los?", options: [], required: false },
    ],
  });
});

test("questions are read-only once there are answers", async () => {
  fakeSurveys([survey({})]);
  const user = userEvent.setup();
  render();
  const row = (await screen.findByText("Streaming")).closest("tr")!;
  await user.click(within(row).getByRole("button", { name: "Aktionen für Streaming" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Streaming bearbeiten" }));
  expect(dialog.getByText("Es gibt schon Antworten. Die Fragen bleiben, wie sie sind.")).toBeInTheDocument();
  expect(dialog.getByLabelText("Fragetext (1)")).toBeDisabled();
  expect(dialog.queryByRole("button", { name: "Frage hinzufügen" })).not.toBeInTheDocument();
  expect(dialog.queryByRole("button", { name: "Frage 1 nach oben" })).not.toBeInTheDocument();
  expect(dialog.getByLabelText("Titel")).toBeEnabled();
});

test("the responses show each team's answers, who is missing and the CSV link", async () => {
  fakeSurveys([survey({})]);
  const user = userEvent.setup();
  render();
  const row = (await screen.findByText("Streaming")).closest("tr")!;
  await user.click(within(row).getByRole("button", { name: "Aktionen für Streaming" }));
  await user.click(await screen.findByRole("menuitem", { name: "Antworten ansehen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Antworten auf Streaming" }));
  const head = await dialog.findByRole("columnheader", { name: "Wann spielt ihr?" });
  expect(head).toBeInTheDocument();
  const team = dialog.getByRole("cell", { name: "Glimmer Gang" }).closest("tr")!;
  expect(within(team).getByText("Am Wochenende")).toBeInTheDocument();
  expect(within(team).getByText("Nein")).toBeInTheDocument();
  expect(within(team).getByText("Twitch, YouTube")).toBeInTheDocument();
  expect(dialog.getByText("Funkenflug Hamburg, Kartenkobolde")).toBeInTheDocument();
  expect(dialog.getByRole("link", { name: "Als CSV herunterladen" })).toHaveAttribute("href", "/api/admin/surveys/1/responses.csv");
});

test("opening a draft asks first", async () => {
  const calls = fakeSurveys([survey({ id: 2, title: "Entwurf", state: "draft", responses: 0, opensAt: null })]);
  const user = userEvent.setup();
  render();
  const row = (await screen.findByText("Entwurf", { selector: "div" })).closest("tr")!;
  await user.click(within(row).getByRole("button", { name: "Aktionen für Entwurf" }));
  await user.click(await screen.findByRole("menuitem", { name: "Öffnen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Entwurf öffnen?" }));
  await user.click(dialog.getByRole("button", { name: "Öffnen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/surveys/2/open")).toBe(true));
});
