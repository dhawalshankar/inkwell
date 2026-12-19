import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminTournament, AdminTournamentDetail } from "../api/adminQuali";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

// The February qualifier decides Season 3's relegation and, provisionally,
// counts toward Season 4's ELO.
const tournament: AdminTournament = {
  id: 9,
  slug: "qualifikation-februar-2027",
  name: "Qualifikation Februar 2027",
  seasonId: 3,
  seasonName: "Saison 3",
  ratingSeasonId: null,
  ratingSeasonName: null,
  format: "legacy",
  startsAt: "2027-02-06T09:00:00Z",
  registrationUntil: null,
  registrationOpen: false,
  public: true,
  roundsTotal: 3,
  roundMinutes: 60,
  info: "",
  status: "setup",
  currentRound: 0,
  participants: 0,
  pending: 0,
  createdAt: "2027-01-01T10:00:00Z",
  finishedAt: null,
};

const detail = (over: Partial<AdminTournamentDetail> = {}): AdminTournamentDetail => ({
  tournament,
  participants: [],
  rounds: [],
  standings: [],
  registrations: [],
  rating: { locked: false, assignment: null },
  conflicts: 0,
  canStartRound: false,
  blocked: "too_few",
  canFinish: false,
  ...over,
});

const season = (id: number, name: string, competitionFormat: "legacy" | "dach2027") => ({ id, name, competitionFormat });

function fake(start: AdminTournamentDetail, answer?: (sent: { ratingSeasonId: number | null; reason: string }) => Response) {
  const calls: Call[] = [];
  let state = start;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const sent = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method, url, body: sent });
      if (url === "/api/auth/me") return Response.json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
      if (url === "/api/admin/quali") return Response.json({ tournaments: [state.tournament] });
      if (url === "/api/admin/quali/9") return Response.json(state);
      if (url === "/api/admin/seasons")
        return Response.json({ seasons: [season(3, "Saison 3", "legacy"), season(4, "Saison 4", "dach2027")], sets: [] });
      if (url === "/api/admin/quali/9/rating-season") {
        if (answer) return answer(sent);
        state = {
          ...state,
          tournament: { ...state.tournament, ratingSeasonId: 4, ratingSeasonName: "Saison 4", format: "dach2027" },
          rating: { locked: false, assignment: { reason: sent.reason, at: "2027-01-10T12:00:00Z", by: "Kim" } },
        };
        return Response.json(state);
      }
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  return calls;
}

const render = () => renderWithProviders(<App />, { route: "/admin/qualifikation" });

test("the qualifier shows both season links and an admin assigns Season 4's ELO with a reason", async () => {
  const calls = fake(detail());
  render();
  expect(await screen.findByText("Entscheidet die Relegation von Saison 3")).toBeInTheDocument();
  expect(screen.getByText("Zählt für keine Saison-ELO")).toBeInTheDocument();
  expect(screen.getByText("Regelwerk: Regelwerk bis Saison 3")).toBeInTheDocument();

  await userEvent.click(screen.getByRole("button", { name: "ELO-Saison festlegen" }));
  const dialog = await screen.findByRole("dialog");
  await userEvent.click(screen.getByRole("combobox", { name: "Zählt für die ELO von" }));
  expect(screen.queryByRole("option", { name: "Saison 3" })).not.toBeInTheDocument();
  await userEvent.click(await screen.findByRole("option", { name: "Saison 4" }));
  await userEvent.type(screen.getByLabelText(/Begründung/), "Vorschlag an den Ligarat");
  await userEvent.click(screen.getByRole("button", { name: "Speichern" }));

  expect(await screen.findByText("Zählt für die ELO von Saison 4")).toBeInTheDocument();
  expect(dialog).not.toBeInTheDocument();
  expect(screen.getByText("„Vorschlag an den Ligarat“", { exact: false })).toBeInTheDocument();
  expect(screen.getByText(/von Kim/)).toBeInTheDocument();
  expect(calls.filter((c) => c.method === "POST")).toEqual([
    { method: "POST", url: "/api/admin/quali/9/rating-season", body: { ratingSeasonId: 4, reason: "Vorschlag an den Ligarat" } },
  ]);
});

test("a started qualifier's rating season is locked", async () => {
  fake(detail({ tournament: { ...tournament, status: "running", currentRound: 1, ratingSeasonId: 4, ratingSeasonName: "Saison 4", format: "dach2027" }, rating: { locked: true, assignment: null } }));
  render();
  expect(await screen.findByText("Steht fest, seit das Turnier begonnen hat.")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "ELO-Saison festlegen" })).toBeDisabled();
});

test("the API's refusal shows in the dialog", async () => {
  fake(detail(), () =>
    Response.json({ error: { code: "rating_locked", message: "Die ELO-Saison steht fest, sobald das Turnier begonnen hat.", field: "ratingSeasonId" } }, { status: 409 }),
  );
  render();
  await userEvent.click(await screen.findByRole("button", { name: "ELO-Saison festlegen" }));
  await userEvent.click(await screen.findByRole("combobox", { name: "Zählt für die ELO von" }));
  await userEvent.click(await screen.findByRole("option", { name: "Saison 4" }));
  await userEvent.type(screen.getByLabelText(/Begründung/), "zu spät");
  await userEvent.click(screen.getByRole("button", { name: "Speichern" }));
  expect(await screen.findByText("Die ELO-Saison steht fest, sobald das Turnier begonnen hat.")).toBeInTheDocument();
});
