import { screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import type { TableResponse } from "../api/table";
import { renderWithProviders } from "../test/render";
import Tabelle from "./Tabelle";

afterEach(() => vi.unstubAllGlobals());

function stubFetch(body: unknown, status = 200) {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json(body, { status })));
}

test("renders a division's standings", async () => {
  stubFetch({
    season: { id: 1, name: "Saison 1" },
    divisions: [
      {
        division: 1,
        rows: [
          { rank: 1, team: { slug: "crows", name: "Ink Crows" }, played: 1, wins: 1, draws: 0, losses: 0, gameWins: 4, gameLosses: 2, points: 3 },
        ],
      },
    ],
  } satisfies TableResponse);
  renderWithProviders(<Tabelle />);
  expect(await screen.findByText("Ink Crows")).toBeInTheDocument();
  expect(screen.getByText("4:2")).toBeInTheDocument();
  expect(screen.getByText("Saison 1")).toBeInTheDocument();
  expect(screen.getByText("Division 1")).toBeInTheDocument();
});

test("says so when there is no season yet", async () => {
  stubFetch({ season: null, divisions: [] });
  renderWithProviders(<Tabelle />);
  expect(await screen.findByText("Noch keine Saison angelegt.")).toBeInTheDocument();
});

test("tells an empty season apart from no season", async () => {
  stubFetch({ season: { id: 2, name: "Saison 2" }, divisions: [] });
  renderWithProviders(<Tabelle />);
  expect(await screen.findByText("Noch keine Teams in dieser Saison.")).toBeInTheDocument();
});

test("shows the server's error and offers a retry", async () => {
  stubFetch({ error: { code: "internal", message: "Interner Fehler" } }, 500);
  renderWithProviders(<Tabelle />);
  expect(await screen.findByRole("alert")).toHaveTextContent("Interner Fehler");
  expect(screen.getByRole("button", { name: "Erneut versuchen" })).toBeInTheDocument();
});
