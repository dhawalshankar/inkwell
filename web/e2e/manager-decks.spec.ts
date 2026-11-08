import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { managerState } from "./admin";

const t = de.manager.decks;

// 60 cards of testdata/lorcast, Amber and Steel, legal in the core format.
const list = `Characters
4 Higgins - Undercover Officer
4 Goofy - Ghost Hunter
4 Simba - King in the Making
4 Gosalyn Mallard - The Quiverwing Quack
4 Bullseye - Loyal Horse
4 Dale - Excited Friend
4 Dolores Madrigal - Hears Everything
4 Isabela Madrigal - Kind Cultivator
4 Inspector Tezuka - Resolute Officer
4 Hudson - Determined Reader
4 Zeus - Missing His Spark
Actions
4 Mother Will Protect You
4 Besties, Assemble!
Items
4 Powhatan's Staff
Locations
4 Atlantica - Concert Hall`;

test.use({ storageState: managerState });

test("the manager hands in a deck for match 132 and gets its PDF", async ({ page }) => {
  await page.goto("/manager/decks/132");
  await expect(page.getByRole("heading", { level: 1, name: de.manager.sections.decks })).toBeVisible();
  const own = page.getByRole("region", { name: t.ownTitle });
  const before = await own.getByRole("link", { name: /als PDF/ }).count();
  await own.getByRole("button", { name: t.submit }).first().click();

  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(t.player).click();
  await page.getByRole("option").first().click();
  await dialog.getByLabel(t.list).fill(list);
  await expect(dialog.getByRole("status").getByText(t.valid, { exact: true })).toBeVisible();
  await expect(dialog.getByRole("status").getByText(t.checkCards(60))).toBeVisible();
  await dialog.getByRole("button", { name: t.save }).click();
  await expect(page.getByText(t.saved, { exact: true })).toBeVisible();

  const links = own.getByRole("link", { name: /als PDF/ });
  await expect(links).toHaveCount(before + 1);
  const href = await links.last().getAttribute("href");
  const pdf = await page.request.get(href!);
  expect(pdf.status()).toBe(200);
  expect(pdf.headers()["content-type"]).toBe("application/pdf");
  expect((await pdf.body()).subarray(0, 4).toString()).toBe("%PDF");
});
