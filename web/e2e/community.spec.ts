import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";

const t = de.community;
const tiles = "tile.openstreetmap.org";

// testdata/demo/013_community.sql
test("hub to store to event to player", async ({ page }) => {
  await page.goto("/community");
  await expect(page.getByRole("heading", { level: 1, name: t.title })).toBeVisible();
  await page.getByRole("region", { name: t.hub.storesTitle }).getByRole("link", { name: /Spielwiese am Dom/ }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Spielwiese am Dom" })).toBeVisible();
  await expect(page).toHaveTitle(/^Spielwiese am Dom/);

  await page.getByRole("region", { name: t.stores.past }).getByRole("link", { name: "Donnerstagsrunde" }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Donnerstagsrunde" })).toBeVisible();
  await page.getByRole("region", { name: t.event.standings }).getByRole("link", { name: "Anton W." }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Anton W." })).toBeVisible();
  await expect(page.getByRole("link", { name: t.leagueLink("Anton Wolf") })).toHaveAttribute("href", "/player/anton-wolf");
});

test("the store map asks before it loads anything from OpenStreetMap", async ({ page }) => {
  const tileRequests: string[] = [];
  page.on("request", (r) => {
    if (new URL(r.url()).hostname === tiles) tileRequests.push(r.url());
  });
  await page.route(`https://${tiles}/**`, (route) => route.fulfill({ status: 204 }));

  await page.goto("/community/stores");
  await expect(page.getByRole("heading", { level: 1, name: t.stores.title })).toBeVisible();
  await page.waitForLoadState("networkidle");
  expect(tileRequests).toEqual([]);

  await page.getByRole("button", { name: t.map.load }).click();
  const map = page.getByRole("region", { name: t.map.label });
  await expect(map).toBeVisible();
  await expect.poll(() => tileRequests.length).toBeGreaterThan(0);
  await expect(map.getByAltText("Spielwiese am Dom")).toBeVisible();
});
