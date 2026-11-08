import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { managerState } from "./admin";

const t = de.manager;

test.use({ storageState: managerState });

test("the demo manager sees the team's checklist, profile and roster and ticks a step", async ({ page }) => {
  await page.goto("/manager");
  await expect(page.getByRole("heading", { level: 1, name: t.sections.overview })).toBeVisible();
  const checklist = page.getByRole("region", { name: t.onboarding.title });
  await expect(checklist.getByRole("checkbox", { name: t.onboarding.steps.rules })).toBeChecked();
  const discord = checklist.getByRole("checkbox", { name: t.onboarding.steps.discord });
  await expect(discord).not.toBeChecked();
  const before = await checklist.getByText(/von \d+ erledigt/).textContent();
  await discord.check();
  await expect(discord).toBeChecked();
  await expect(checklist.getByText(/von \d+ erledigt/)).not.toHaveText(before ?? "");
  await page.reload();
  await expect(page.getByRole("region", { name: t.onboarding.title }).getByRole("checkbox", { name: t.onboarding.steps.discord })).toBeChecked();
  await expect(page.getByRole("region", { name: t.matches.title })).toBeVisible();

  await page.goto("/manager/profil");
  await expect(page.getByRole("heading", { level: 1, name: t.sections.profile })).toBeVisible();
  await expect(page.getByLabel(t.profile.discordLabel, { exact: true })).toBeVisible();
  await expect(page.getByLabel(t.profile.logoFile, { exact: true })).toBeVisible();

  await page.goto("/manager/kader");
  await expect(page.getByRole("heading", { level: 1, name: t.sections.roster })).toBeVisible();
  await expect(page.getByText(t.roster.next)).toBeVisible();
  await expect(page.getByRole("table")).toBeVisible();
});
