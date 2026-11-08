import { expect, test, type Browser } from "@playwright/test";
import { de } from "../src/i18n/de";
import { adminState } from "./admin";

const q = de.quali;
const a = de.admin.quali;
const m = de.manager.quali;

// testdata/demo/012_tournaments.sql: the managers of the two checked-in teams.
const wolke = { email: "quali@example.org", password: "inkwell-demo-quali", team: "Wolkenschmiede Würzburg" };
const feder = { email: "quali2@example.org", password: "inkwell-demo-quali2", team: "Federkiel Freiburg" };

async function asManager(browser: Browser, account: typeof wolke) {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto("/login?next=%2Fmanager%2Fquali");
  await page.getByLabel(de.auth.email, { exact: true }).fill(account.email);
  await page.getByLabel(de.auth.password, { exact: true }).fill(account.password);
  await page.getByRole("button", { name: de.auth.login }).click();
  await expect(page.getByRole("heading", { level: 1, name: m.section })).toBeVisible();
  return { context, page };
}

test("a team registers, the admin approves it and pairs round 1, both managers report, the standings show it", async ({ page, browser }) => {
  const team = `Testfeder ${Date.now() % 1_000_000}`;
  const admin = await browser.newContext({ storageState: adminState });
  const adminPage = await admin.newPage();

  // The demo deadline is a fixed date; without it the registration stays open.
  await adminPage.goto("/admin/qualifikation");
  await expect(adminPage.getByRole("heading", { name: "Qualifikation Saison 3" })).toBeVisible();
  await adminPage.getByRole("button", { name: a.settingsTitle, exact: true }).click();
  await adminPage.getByRole("menuitem", { name: a.edit }).click();
  const settings = adminPage.getByRole("dialog", { name: a.dialog.editTitle });
  await settings.getByLabel(a.dialog.registrationUntil).fill("");
  await settings.getByRole("button", { name: de.admin.save }).click();
  await expect(adminPage.getByText(a.dialog.saved, { exact: true })).toBeVisible();

  await page.goto("/qualifikation");
  await page.getByRole("link", { name: q.info.register }).click();
  await page.getByLabel(q.register.teamName).fill(team);
  await page.getByLabel(q.register.managerName).fill("Tessa Test");
  await page.getByLabel(q.register.email).fill(`testfeder-${Date.now()}@example.org`);
  for (let i = 1; i <= 5; i++) await page.getByLabel(q.register.playerName(i), { exact: true }).fill(`Testperson ${i}`);
  await page.getByRole("button", { name: q.register.submit }).click();
  await expect(page.getByText(q.register.sentTitle)).toBeVisible();

  await adminPage.reload();
  await adminPage.getByRole("button", { name: a.registrationActions(team) }).click();
  await adminPage.getByRole("menuitem", { name: a.approve }).click();
  await adminPage.getByRole("dialog", { name: a.approveTitle(team) }).getByRole("button", { name: a.approve }).click();
  const invite = adminPage.getByRole("dialog", { name: a.inviteTitle });
  await expect(invite.getByLabel(a.inviteLink)).toHaveValue(/\/manager-signup#/);
  await invite.getByRole("button", { name: de.admin.done }).click();

  await adminPage.getByRole("button", { name: a.participantActions(team) }).click();
  await adminPage.getByRole("menuitem", { name: a.checkIn }).click();
  await expect(adminPage.getByRole("row").filter({ hasText: team }).getByText(a.checkedIn)).toBeVisible();

  await adminPage.getByRole("button", { name: a.startRound(1) }).click();
  await adminPage.getByRole("dialog", { name: a.startRoundTitle(1) }).getByRole("button", { name: a.startRound(1) }).click();
  await expect(adminPage.getByText(a.roundStarted(1), { exact: true })).toBeVisible();
  await expect(adminPage.getByRole("row").filter({ hasText: `${team} · ${a.bye}` })).toBeVisible();

  for (const [account, won, lost] of [
    [wolke, "4", "2"],
    [feder, "2", "4"],
  ] as const) {
    const { context, page: manager } = await asManager(browser, account);
    const report = manager.getByRole("region", { name: m.matchesTitle });
    await report.getByLabel(m.gamesFor).fill(won);
    await report.getByLabel(m.gamesAgainst).fill(lost);
    await report.getByRole("button", { name: m.report }).click();
    await expect(manager.getByText(m.reported, { exact: true })).toBeVisible();
    await context.close();
  }

  await page.goto("/quali-turnier");
  const standings = page.getByRole("region", { name: q.live.standingsTitle });
  const first = standings.getByRole("row").filter({ hasText: wolke.team });
  await expect(first).toContainText("1-0-0");
  await expect(standings.getByRole("row").filter({ hasText: feder.team })).toContainText("0-0-1");
  await expect(standings.getByRole("row").filter({ hasText: team })).toContainText("1-0-0");
  await expect(page.getByRole("region", { name: q.live.roundsTitle }).getByText("4:2")).toBeVisible();
  await admin.close();
});
