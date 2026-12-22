import { screen } from "@testing-library/react";
import { expect, test } from "vitest";
import App from "../App";
import { de } from "../i18n/de";
import { renderWithProviders } from "../test/render";

const t = de.oldLink;

test.each(Object.entries(t.kinds))("/alter-link/%s says where to go now", async (kind, link) => {
  renderWithProviders(<App />, { route: `/alter-link/${kind}` });
  expect(await screen.findByRole("heading", { level: 1, name: t.title })).toBeInTheDocument();
  expect(screen.getByText(link!.hint, { exact: false })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: link!.action })).toHaveAttribute("href", link!.to);
});

test("an unknown kind is not found", async () => {
  renderWithProviders(<App />, { route: "/alter-link/constructor" });
  expect(await screen.findByRole("heading", { level: 1, name: de.notFound.title })).toBeInTheDocument();
  expect(document.title).toContain(de.notFound.title);
});
