import { expect, test } from "@playwright/test";
import { adminPages, adminState } from "./admin";

test.use({ storageState: adminState, viewport: { width: 375, height: 800 } });

// Wide lists scroll inside their card.
for (const { path, title } of adminPages) {
  test(`${path} doesn't scroll sideways on a phone`, async ({ page }) => {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  });
}
