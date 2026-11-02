import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import Tabelle from "./Tabelle";
import type { TableResponse } from "../api";

afterEach(() => vi.unstubAllGlobals());

function stubFetch(body: TableResponse) {
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify(body))));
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
  });
  render(<Tabelle />, { wrapper: MemoryRouter });
  expect(await screen.findByText("Ink Crows")).toBeInTheDocument();
  expect(screen.getByText("4:2")).toBeInTheDocument();
  expect(screen.getByText("Saison 1")).toBeInTheDocument();
});

test("says so when there is no season yet", async () => {
  stubFetch({ season: null, divisions: [] });
  render(<Tabelle />, { wrapper: MemoryRouter });
  expect(await screen.findByText("Noch keine Saison angelegt.")).toBeInTheDocument();
});

test("tells an empty season apart from no season", async () => {
  stubFetch({ season: { id: 2, name: "Saison 2" }, divisions: [] });
  render(<Tabelle />, { wrapper: MemoryRouter });
  expect(await screen.findByText("Noch keine Teams in dieser Saison.")).toBeInTheDocument();
});
