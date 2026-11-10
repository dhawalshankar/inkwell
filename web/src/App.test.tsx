import { act, screen, within } from "@testing-library/react";
import { useEffect } from "react";
import { useNavigate, type NavigateFunction } from "react-router";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "./App";
import { renderWithProviders } from "./test/render";
import { fullSite, stubAPI } from "./test/stubAPI";

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
  delete document.documentElement.dataset.theme;
});

test("the shell carries navigation and the fan-content disclaimer", async () => {
  stubAPI({ "/api/public/site": fullSite });
  const user = userEvent.setup();
  renderWithProviders(<App />);
  const nav = screen.getByRole("navigation", { name: "Hauptnavigation" });
  await user.click(within(nav).getByRole("button", { name: "Liga" }));
  expect(await within(nav).findByRole("link", { name: /^Tabelle/ })).toHaveAttribute("href", "/tabelle");
  expect(within(nav).getByRole("link", { name: /^Teams/ })).toHaveAttribute("href", "/teamuebersicht");
  expect(within(nav).getByRole("link", { name: /^Spieler/ })).toHaveAttribute("href", "/players");
  expect(within(nav).getByRole("link", { name: /^Rückblick/ })).toHaveAttribute("href", "/rueckblick");
  expect(screen.getByRole("contentinfo")).toHaveTextContent("Disney Lorcana ist eine Marke von Disney und Ravensburger");
  const pages = within(screen.getByRole("navigation", { name: "Infoseiten" }));
  expect(await pages.findByRole("link", { name: "Impressum" })).toHaveAttribute("href", "/impressum");
  expect(pages.getByRole("link", { name: "Über uns" })).toHaveAttribute("href", "/ueber-uns");
});

test("unknown paths get the 404 page", () => {
  renderWithProviders(<App />, { route: "/gibt-es-nicht" });
  expect(screen.getByRole("heading", { level: 1, name: "Seite nicht gefunden" })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Zur Startseite" })).toHaveAttribute("href", "/");
  expect(document.title).toBe("Seite nicht gefunden · Inkwell");
});

test("the phone's Mehr sheet opens a sheet and closes on navigation", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ season: null, divisions: [] })));
  const user = userEvent.setup();
  renderWithProviders(<App />);
  await user.click(screen.getByRole("button", { name: "Mehr" }));
  const sheet = await screen.findByRole("dialog", { name: "Mehr" });
  await user.click(within(sheet).getByRole("link", { name: "Tabelle" }));
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  expect(await screen.findByRole("heading", { level: 1, name: "Tabelle" })).toBeInTheDocument();
});

test("the phone's Mehr sheet closes on history navigation too", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ season: null, divisions: [] })));
  let navigate: NavigateFunction = () => {};
  function GrabNavigate() {
    const nav = useNavigate();
    useEffect(() => {
      navigate = nav;
    }, [nav]);
    return null;
  }
  const user = userEvent.setup();
  renderWithProviders(
    <>
      <GrabNavigate />
      <App />
    </>,
    { route: "/tabelle" },
  );
  await user.click(screen.getByRole("button", { name: "Mehr" }));
  await screen.findByRole("dialog", { name: "Mehr" });
  await act(async () => navigate("/"));
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

test("the theme menu pins the colour scheme", async () => {
  const user = userEvent.setup();
  renderWithProviders(<App />);
  await user.click(screen.getByRole("button", { name: "Farbschema" }));
  await user.click(await screen.findByRole("menuitemradio", { name: "Dunkel" }));
  expect(document.documentElement.dataset.theme).toBe("dark");
});
