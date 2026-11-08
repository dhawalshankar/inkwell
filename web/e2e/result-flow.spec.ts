import { expect, test, type APIRequestContext } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState } from "./admin";

const t = de.admin.results;

test.use({ storageState: adminState });

async function points(request: APIRequestContext, team: string) {
  for (const division of [1, 2]) {
    const { rows }: { rows: { team: string; points: number }[] } = await (await request.get(`/api/table/${division}`)).json();
    const row = rows.find((r) => r.team === team);
    if (row) return row.points;
  }
  throw new Error(`${team} is in no table`);
}

test("a result entered and published counts in the public table", async ({ page }) => {
  await page.goto("/admin/ergebnisse?status=offen");
  const link = page.getByRole("link", { name: / bearbeiten$/ }).first();
  const label = (await link.getAttribute("aria-label"))!;
  const [teamA] = label.replace(/ bearbeiten$/, "").split(" – ");
  const before = await points(page.request, teamA);

  await link.click();
  await expect(page).toHaveURL(/\/admin\/ergebnisse\/\d+$/);
  for (const table of [1, 2, 3]) {
    const section = page.getByRole("region", { name: t.table(table) });
    for (const game of [1, 2]) {
      await section.getByRole("radiogroup", { name: t.winnerLabel(game) }).getByText(teamA, { exact: true }).click();
    }
  }
  await expect(page.getByRole("status", { name: t.score })).toHaveText("6:0");
  await page.getByRole("checkbox", { name: new RegExp(t.complete) }).check();
  await page.getByRole("button", { name: de.admin.save }).click();
  await expect(page.getByText(t.saved, { exact: true })).toBeVisible();

  // Some demo matches are published ahead of their result; the others need it now.
  await expect(page.getByText(t.state.incomplete, { exact: true })).toHaveCount(0);
  const publish = page.getByRole("button", { name: t.publish, exact: true });
  if (await publish.isVisible()) await publish.click();
  await expect(page.getByText(t.state.published, { exact: true })).toBeVisible();

  expect(await points(page.request, teamA)).toBe(before + 3);
});
