import { expect, test, type Page } from "@playwright/test";
import { de } from "../src/i18n/de";
import { localInBerlin } from "../src/lib/format";
import { adminState } from "./admin";
import { now } from "./clock";

const t = de.admin.contestsAdmin;
const f = de.contests.form;

const hour = 60 * 60 * 1000;
const at = (offset: number) => localInBerlin(new Date(now() + offset).toISOString());

async function rowAction(page: Page, row: string, action: string) {
  await page.getByRole("button", { name: de.admin.actionsFor(row) }).click();
  await page.getByRole("menuitem", { name: action, exact: true }).click();
}

test.describe("contest", () => {
  test.use({ storageState: adminState });

  test("a visitor enters, the admin ends the contest and draws the winner", async ({ page, browser }) => {
    const run = Date.now().toString(36);
    const title = `Losglück ${run}`;

    await page.goto("/admin/gewinnspiele");
    await page.getByRole("button", { name: t.add }).click();
    let dialog = page.getByRole("dialog", { name: t.createTitle });
    await dialog.getByLabel(t.titleLabel, { exact: true }).fill(title);
    const slug = await dialog.getByLabel(t.slugLabel, { exact: true }).inputValue();
    await dialog.getByLabel(t.prizeLabel, { exact: true }).fill("Eine Spielmatte");
    await dialog.getByLabel(t.startsLabel, { exact: true }).fill(at(-hour));
    await dialog.getByLabel(t.endsLabel, { exact: true }).fill(at(24 * hour));
    await dialog.getByLabel(t.publishedLabel).check();
    await dialog.getByRole("button", { name: de.admin.create }).click();
    await expect(page.getByText(t.created, { exact: true })).toBeVisible();
    await expect(dialog).toBeHidden();

    const visitor = await browser.newContext();
    const pub = await visitor.newPage();
    await pub.goto(`/gewinnspiel/${slug}`);
    await expect(pub.getByRole("heading", { level: 1, name: title })).toBeVisible();
    await pub.getByLabel(f.nameLabel, { exact: true }).fill(`Lena Los ${run}`);
    await pub.getByLabel(f.emailLabel, { exact: true }).fill(`lena-${run}@example.org`);
    await pub.getByRole("checkbox").check();
    await pub.getByRole("button", { name: f.send }).click();
    await expect(pub.getByRole("heading", { name: f.sentTitle })).toBeVisible();
    await visitor.close();

    await rowAction(page, title, de.admin.edit);
    dialog = page.getByRole("dialog", { name: t.editTitle });
    await dialog.getByLabel(t.startsLabel, { exact: true }).fill(at(-2 * hour));
    await dialog.getByLabel(t.endsLabel, { exact: true }).fill(at(-hour));
    await dialog.getByRole("button", { name: de.admin.save }).click();
    await expect(page.getByText(t.saved, { exact: true })).toBeVisible();
    await expect(dialog).toBeHidden();

    await rowAction(page, title, t.showEntries);
    await expect(page.getByRole("heading", { name: t.entriesTitle(title) })).toBeVisible();
    await page.getByRole("button", { name: t.draw }).click();
    dialog = page.getByRole("dialog", { name: t.drawConfirm });
    await dialog.getByRole("button", { name: t.draw }).click();
    await expect(page.getByText(t.drawn, { exact: true })).toBeVisible();
    const row = page.getByRole("row").filter({ hasText: `Lena Los ${run}` });
    await expect(row.getByText(t.winner, { exact: true })).toBeVisible();

    await page.goto(`/gewinnspiel/${slug}`);
    await expect(page.getByText(de.contests.closedDrawn)).toBeVisible();
  });
});
