import { expect, test as setup } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState, demoAdmin, demoJudge, demoManager, demoManager2, demoStreamer, judgeState, manager2State, managerState, streamerState } from "./admin";

setup("log in as the demo admin", async ({ page }) => {
  await page.goto("/admin");
  await expect(page).toHaveURL(/\/login\?next=%2Fadmin$/);
  await page.getByLabel(de.auth.email, { exact: true }).fill(demoAdmin.email);
  await page.getByLabel(de.auth.password, { exact: true }).fill(demoAdmin.password);
  await page.getByRole("button", { name: de.auth.login }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await expect(page.getByRole("heading", { level: 1, name: de.admin.sections.overview })).toBeVisible();
  await page.context().storageState({ path: adminState });
});

setup("log in as the demo manager", async ({ page }) => {
  await page.goto("/manager");
  await expect(page).toHaveURL(/\/login\?next=%2Fmanager$/);
  await page.getByLabel(de.auth.email, { exact: true }).fill(demoManager.email);
  await page.getByLabel(de.auth.password, { exact: true }).fill(demoManager.password);
  await page.getByRole("button", { name: de.auth.login }).click();
  await expect(page).toHaveURL(/\/manager$/);
  await expect(page.getByRole("heading", { level: 1, name: de.manager.sections.overview })).toBeVisible();
  await page.context().storageState({ path: managerState });
});

for (const [name, account, state] of [
  ["judge", demoJudge, judgeState],
  ["second manager", demoManager2, manager2State],
] as const) {
  setup(`log in as the demo ${name}`, async ({ page }) => {
    await page.goto("/login?next=%2Fmatch%2F126");
    await page.getByLabel(de.auth.email, { exact: true }).fill(account.email);
    await page.getByLabel(de.auth.password, { exact: true }).fill(account.password);
    await page.getByRole("button", { name: de.auth.login }).click();
    await expect(page).toHaveURL(/\/match\/126$/);
    await expect(page.getByRole("heading", { level: 2, name: new RegExp(`^${de.room.title}`) })).toBeVisible();
    await page.context().storageState({ path: state });
  });
}

setup("log in as the demo streamer", async ({ page }) => {
  await page.goto("/streamer");
  await expect(page).toHaveURL(/\/login\?next=%2Fstreamer$/);
  await page.getByLabel(de.auth.email, { exact: true }).fill(demoStreamer.email);
  await page.getByLabel(de.auth.password, { exact: true }).fill(demoStreamer.password);
  await page.getByRole("button", { name: de.auth.login }).click();
  await expect(page).toHaveURL(/\/streamer$/);
  await expect(page.getByRole("heading", { level: 1, name: de.streamer.sections.overview })).toBeVisible();
  await page.context().storageState({ path: streamerState });
});
