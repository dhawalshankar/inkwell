import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState } from "./admin";

test.use({ storageState: adminState });

test("a dialog opened from a row menu returns focus to the menu button", async ({ page }) => {
  const team = "Tintenfische Köln";
  await page.goto("/admin/teams");
  const menuButton = page.getByRole("button", { name: de.admin.actionsFor(team) });
  await menuButton.focus();
  await page.keyboard.press("Enter");
  const edit = page.getByRole("menuitem", { name: de.admin.edit, exact: true });
  await expect(edit).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("menuitem", { name: de.admin.teams.editLogo })).toBeFocused();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: de.admin.teams.logoTitle(team) });
  await expect(dialog).toBeVisible();
  await expect.poll(() => dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true);
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(menuButton).toBeFocused();
});
