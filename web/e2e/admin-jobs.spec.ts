import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState } from "./admin";

const t = de.admin.jobs;

test.use({ storageState: adminState });

test("an admin runs the backup by hand and sees how it went", async ({ page }) => {
  await page.goto("/admin/jobs");
  const backup = page.getByRole("listitem").filter({ has: page.getByRole("heading", { name: t.names.backup }) });
  await expect(backup.getByText(t.nightly)).toBeVisible();
  await backup.getByRole("button", { name: t.runNowFor(t.names.backup) }).click();
  await expect(page.getByText(t.started(t.names.backup), { exact: true })).toBeVisible();
  await expect(backup.getByText(/^inkwell-\d{8}T\d{6}Z\.db geschrieben/).first()).toBeVisible({ timeout: 15_000 });
  await expect(backup.getByText(/^von Hand gestartet/).first()).toBeVisible();

  await page.goto("/admin/aktivitaet");
  await expect(page.getByText(de.admin.activity.actions["job.run"]).first()).toBeVisible();
});
