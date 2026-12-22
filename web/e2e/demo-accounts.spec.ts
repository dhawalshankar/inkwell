import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { seriousViolations } from "./axe";

test("demo accounts: log in and switch with one click", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByRole("heading", { name: de.auth.demoLogins })).toBeVisible();
  expect(await seriousViolations(page)).toEqual([]);
  await page.getByRole("button", { name: "Demo-Admin" }).click();
  await expect(page).toHaveURL(/\/admin$/);

  const switchTo = async (from: string, to: string) => {
    await page.getByRole("button", { name: de.auth.accountMenu(from) }).click();
    await page.getByRole("menuitem", { name: to, exact: true }).click();
    await expect(page.getByRole("button", { name: de.auth.accountMenu(to) })).toBeVisible();
  };
  await switchTo("Demo-Admin", "Demo-Judge");
  await expect(page).toHaveURL(/\/judge$/);
  await page.goto("/match/126");
  await switchTo("Demo-Judge", "Demo-Manager 2");
  await expect(page).toHaveURL(/\/match\/126$/);
});
