import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, test } from "vitest";
import { MemoryRouter, useLocation } from "react-router";
import { inSeason, SeasonPicker, useSeasonParam } from "./SeasonPicker";

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];

function Page({ resets }: { resets?: string[] }) {
  const season = useSeasonParam();
  const { search } = useLocation();
  return (
    <>
      <SeasonPicker seasons={seasons} value={season ?? 3} resets={resets} />
      <p>Gelesen: {season ?? "keine"}</p>
      <p>Adresse: {search || "leer"}</p>
    </>
  );
}

const renderAt = (route: string, resets?: string[]) =>
  render(
    <MemoryRouter initialEntries={[route]}>
      <Page resets={resets} />
    </MemoryRouter>,
  );

async function pick(name: string) {
  const user = userEvent.setup();
  await user.click(screen.getByRole("combobox", { name: "Saison" }));
  await user.click(await screen.findByRole("option", { name }));
}

test("?saison= is read as a season id, anything else as none", () => {
  renderAt("/x?saison=2");
  expect(screen.getByText("Gelesen: 2")).toBeInTheDocument();
  expect(screen.getByRole("combobox", { name: "Saison" })).toHaveTextContent("Saison 2");
});

test.each(["/x?saison=abc", "/x?saison=0", "/x?saison=-1", "/x"])("%s reads as no season", (route) => {
  renderAt(route);
  expect(screen.getByText("Gelesen: keine")).toBeInTheDocument();
});

test("the current season is marked in the list", async () => {
  renderAt("/x");
  const user = userEvent.setup();
  await user.click(screen.getByRole("combobox", { name: "Saison" }));
  expect(await screen.findByRole("option", { name: "Saison 3 (Aktuell)" })).toBeInTheDocument();
});

test("picking an older season puts it in the address, keeping the other parameters", async () => {
  renderAt("/x?q=kim");
  await pick("Saison 2");
  expect(screen.getByText("Adresse: ?q=kim&saison=2")).toBeInTheDocument();
  expect(screen.getByText("Gelesen: 2")).toBeInTheDocument();
});

test("picking the current season takes ?saison= out", async () => {
  renderAt("/x?saison=2&q=kim");
  await pick("Saison 3 (Aktuell)");
  expect(screen.getByText("Adresse: ?q=kim")).toBeInTheDocument();
});

test("a season change drops the parameters that belong to one season", async () => {
  renderAt("/x?team=glimmer&q=kim", ["team"]);
  await pick("Saison 2");
  expect(screen.getByText("Adresse: ?q=kim&saison=2")).toBeInTheDocument();
});

test("inSeason keeps a season that isn't the current one in a link", () => {
  expect(inSeason("/admin/teams", { id: 2, current: false })).toBe("/admin/teams?saison=2");
  expect(inSeason("/admin/teams", { id: 3, current: true })).toBe("/admin/teams");
  expect(inSeason("/admin/teams", null)).toBe("/admin/teams");
  expect(inSeason("/admin/spieler", { id: 2, current: false }, { team: "glimmer" })).toBe("/admin/spieler?team=glimmer&saison=2");
});
