import { expect, test, type Page } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState } from "./admin";

const t = de.admin.teams;
const p = de.admin.players;
const season = "Saison 2";

test.use({ storageState: adminState });

async function rowAction(page: Page, row: string, action: string) {
  await page.getByRole("button", { name: de.admin.actionsFor(row) }).click();
  await page.getByRole("menuitem", { name: action, exact: true }).click();
}

test("a new team with logo and roster shows on the public pages", async ({ page, browser }) => {
  const run = Date.now().toString(36);
  const team = `Eulen ${run}`;
  const player = `Ella Eule ${run}`;

  await page.goto("/admin/teams");
  await page.getByRole("button", { name: t.add }).click();
  let dialog = page.getByRole("dialog", { name: t.createTitle });
  await dialog.getByLabel(t.nameLabel, { exact: true }).fill(team);
  const teamSlug = await dialog.getByLabel(t.slugLabel, { exact: true }).inputValue();
  expect(teamSlug).toBe(`eulen-${run}`);
  await dialog.getByRole("button", { name: de.admin.create }).click();
  await expect(page.getByText(t.created, { exact: true })).toBeVisible();
  await expect(dialog).toBeHidden();

  await rowAction(page, team, t.editLogo);
  dialog = page.getByRole("dialog", { name: t.logoTitle(team) });
  await dialog.getByLabel(t.logoFile, { exact: true }).setInputFiles("e2e/fixtures/logo.png");
  await expect(dialog.getByRole("img", { name: t.logoPreview })).toBeVisible();
  await dialog.getByRole("button", { name: t.logoUpload }).click();
  await expect(page.getByText(t.logoSaved, { exact: true })).toBeVisible();
  await expect(dialog).toBeHidden();

  await rowAction(page, team, t.enter(season));
  dialog = page.getByRole("dialog", { name: t.entryTitle(team, season) });
  await dialog.getByLabel(de.levels(false).one, { exact: true }).fill("2");
  await dialog.getByRole("button", { name: t.enter(season) }).click();
  await expect(page.getByText(t.entered, { exact: true })).toBeVisible();
  await expect(dialog).toBeHidden();

  await rowAction(page, team, t.roster);
  await expect(page).toHaveURL(new RegExp(`/admin/spieler\\?.*team=${teamSlug}`));
  const panel = page.getByRole("region", { name: p.rosterOf(team, season) });
  await expect(panel.getByText(p.rosterSize(0))).toBeVisible();

  await page.getByRole("button", { name: p.add }).click();
  dialog = page.getByRole("dialog", { name: p.createTitle });
  await dialog.getByLabel(p.nameLabel, { exact: true }).fill(player);
  const playerSlug = await dialog.getByLabel(p.slugLabel, { exact: true }).inputValue();
  await dialog.getByRole("button", { name: de.admin.create }).click();
  await expect(page.getByText(p.created, { exact: true })).toBeVisible();
  await expect(dialog).toBeHidden();

  await panel.getByRole("combobox", { name: p.addLabel }).fill(player);
  await panel.getByRole("option", { name: player }).click();
  await expect(page.getByText(p.added(player), { exact: true })).toBeVisible();
  await expect(panel.getByText(p.rosterSize(1))).toBeVisible();

  const visitor = await browser.newContext();
  const pub = await visitor.newPage();
  await pub.goto(`/team/${teamSlug}`);
  await expect(pub.getByRole("heading", { level: 1, name: team })).toBeVisible();
  const logo = pub.locator(`img[src^="/media/teams/${teamSlug}?"]`);
  await expect(logo).toBeVisible();
  await expect.poll(() => logo.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  await expect(pub.getByRole("link", { name: player })).toHaveAttribute("href", `/player/${playerSlug}`);

  await pub.goto("/teamuebersicht");
  await expect(pub.locator(`a[href="/team/${teamSlug}"] img[src^="/media/teams/${teamSlug}?"]`)).toBeVisible();
  await visitor.close();
});
