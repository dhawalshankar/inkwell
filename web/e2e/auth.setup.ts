import { expect, test as setup } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState, demoAdmin, demoManager, managerState } from "./admin";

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
