import { expect, test, type Browser, type Page } from "@playwright/test";
import type { RoomSide, RoomView } from "../src/api/room";
import { de } from "../src/i18n/de";
import { judgeState, manager2State, managerState } from "./admin";
import { seriousViolations } from "./axe";

const t = de.room;
const matchId = 126;
const path = `/match/${matchId}`;
const dir = "test-results/screenshots";

// The same 60 cards as manager-decks.spec.ts.
const list = `Characters
4 Higgins - Undercover Officer
4 Goofy - Ghost Hunter
4 Simba - King in the Making
4 Gosalyn Mallard - The Quiverwing Quack
4 Bullseye - Loyal Horse
4 Dale - Excited Friend
4 Dolores Madrigal - Hears Everything
4 Isabela Madrigal - Kind Cultivator
4 Inspector Tezuka - Resolute Officer
4 Hudson - Determined Reader
4 Zeus - Missing His Spark
Actions
4 Mother Will Protect You
4 Besties, Assemble!
Items
4 Powhatan's Staff
Locations
4 Atlantica - Concert Hall`;

async function open(browser: Browser, storageState?: string) {
  const context = await browser.newContext({ storageState, viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
  await page.goto(path);
  return page;
}

async function view(page: Page): Promise<RoomView> {
  const response = await page.request.get(`/api/room/${matchId}`);
  expect(response.ok()).toBe(true);
  return response.json();
}

// The room keeps an EventSource open, so the page never goes network-idle.
async function audit(page: Page, name: string) {
  // The site is dark by default; here the emulated scheme decides.
  await page.evaluate(() => (document.documentElement.dataset.theme = "system"));
  for (const width of [375, 1280]) {
    for (const colorScheme of ["light", "dark"] as const) {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme });
      // Scrolled, the translucent sticky header sits over the content and axe blends their colours.
      await page.evaluate(() => window.scrollTo(0, 0));
      await page.waitForFunction(() => !document.getAnimations().some((x) => x instanceof CSSTransition));
      const serious = await seriousViolations(page);
      expect.soft(serious, `${name} ${width} ${colorScheme}\n${serious.join("\n\n")}`).toEqual([]);
      await page.screenshot({ path: `${dir}/room-${name}-${width}-${colorScheme}.png`, fullPage: true, animations: "disabled" });
    }
  }
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.emulateMedia({ colorScheme: "light" });
}

const exact = (text: string) => new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`);

const phase = (page: Page, p: RoomView["phase"]) => expect(page.getByText(t.phases[p], { exact: true })).toBeVisible();

async function pickFirst(page: Page) {
  const button = page.getByRole("region", { name: t.seeding.title, exact: true }).getByRole("button", { name: / wählen$/ }).first();
  const label = (await button.getAttribute("aria-label"))!;
  const { seq } = await view(page);
  await button.click();
  await expect.poll(async () => (await view(page)).seq).toBeGreaterThan(seq);
  return label.replace(/ wählen$/, "");
}

function pickRow(page: Page, team: string) {
  return page
    .getByRole("region", { name: t.seeding.title, exact: true })
    .getByRole("listitem")
    .filter({ hasText: team })
    .filter({ hasText: new RegExp(`${t.seeding.picked}|${t.seeding.choosing}`) });
}

async function report(page: Page, table: number, game: number, winner: string) {
  const group = page.getByRole("group", { name: t.tables.table(table), exact: true });
  const form = group.getByRole("group", { name: t.tables.report(game) });
  await form.locator("label").filter({ hasText: exact(winner) }).click();
  await form.getByRole("button", { name: t.tables.send }).click();
  await expect(group.getByRole("group", { name: t.tables.report(game) })).toHaveCount(0);
}

test("a draft room from the deck check to the recap, in four browsers at once", async ({ browser }) => {
  test.setTimeout(300_000);
  const a = await open(browser, managerState);
  const b = await open(browser, manager2State);
  const judge = await open(browser, judgeState);
  const spectator = await open(browser);
  const pages = [a, b, judge, spectator];

  const start = await view(judge);
  expect(start.phase, "match 126 is untouched by other specs").toBe("waiting");
  const teamA = start.teams.a.name;
  const teamB = start.teams.b.name;
  for (const page of [a, b, judge]) await expect(page.getByRole("heading", { level: 2, name: new RegExp(`^${t.title}`) })).toBeVisible();

  await judge.getByRole("button", { name: t.decks.open }).click();
  const openDialog = judge.getByRole("dialog", { name: t.decks.openTitle });
  await openDialog.getByRole("button", { name: t.decks.open }).click();
  await expect(openDialog).toBeHidden();
  // A spectator polls only once a minute until the room opens.
  await spectator.reload();
  for (const page of pages) await expect(page.getByText(t.opened, { exact: true })).toBeVisible();
  const checked = await view(judge);
  const players = (side: RoomSide) => checked.decks[side].map((s) => s.player!.name);
  expect(players("a")).toHaveLength(3);
  expect(players("b")).toHaveLength(3);
  await audit(judge, "check-judge");
  await audit(a, "check-team");

  const slotA1 = t.decks.slotOf(1, teamA);
  const reason = "Die Liste hat nur 59 Karten.";
  await judge.getByRole("button", { name: t.decks.rejectFor(slotA1) }).click();
  const reject = judge.getByRole("dialog", { name: t.decks.rejectTitle(slotA1) });
  await reject.getByLabel(t.decks.reasonLabel).fill(reason);
  await reject.getByRole("button", { name: t.decks.reject }).click();
  await expect(reject).toBeHidden();

  const ownA1 = a.getByRole("group", { name: slotA1 });
  await expect(ownA1.getByText(t.decks.reason(reason))).toBeVisible();
  await expect(b.getByText(reason)).toHaveCount(0);
  await expect(spectator.getByText(reason)).toHaveCount(0);
  await ownA1.getByRole("link", { name: t.decks.resubmit }).click();
  await expect(a).toHaveURL(new RegExp(`/manager/decks/${matchId}\\?team=`));
  const md = de.manager.decks;
  await expect(a.getByText(md.rejectedReason(reason))).toBeVisible();
  await a.getByRole("button", { name: md.resubmit }).click();
  const dialog = a.getByRole("dialog", { name: md.dialogTitle(1) });
  await dialog.getByLabel(md.list).fill(list);
  await expect(dialog.getByRole("status").getByText(md.valid, { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: md.save }).click();
  await expect(a.getByText(md.saved, { exact: true })).toBeVisible();

  const judgeA1 = judge.getByRole("group", { name: slotA1 });
  await expect(judgeA1.getByText(t.decks.status.pending)).toBeVisible();
  await a.goto(path);
  await expect(a.getByRole("group", { name: slotA1 }).getByText(t.decks.status.pending)).toBeVisible();

  for (const [side, team] of [["a", teamA], ["b", teamB]] as const) {
    for (const slot of checked.decks[side]) {
      const button = judge.getByRole("button", { name: t.decks.approveFor(t.decks.slotOf(slot.slot, team)) });
      await button.click();
      await expect(button).toBeHidden();
    }
  }
  for (const page of pages) await phase(page, "roll");

  for (let round = 1; ; round++) {
    expect(round, "twenty ties in a row").toBeLessThan(20);
    // Wait for the roll itself, not for the button to go: a tie keeps it on
    // screen for the next round, so the second roller's button never hides.
    for (const page of [a, b]) {
      const rolled = page.waitForResponse((r) => r.request().method() === "POST" && /^\/api\/room\/\d+\/roll$/.test(new URL(r.url()).pathname));
      await page.getByRole("button", { name: t.roll.roll }).click();
      expect((await rolled).ok(), "the roll went through").toBe(true);
    }
    const won = a.getByText(/gewinnt den Wurf/);
    await expect(won.or(a.getByRole("button", { name: t.roll.roll }))).toBeVisible();
    if (await won.isVisible()) break;
  }
  for (const page of pages) await phase(page, "pick_start");

  const startA = await pickFirst(a);
  await expect(pickRow(b, teamA).getByText(t.seeding.picked)).toBeVisible();
  await expect(pickRow(spectator, teamA).getByText(t.seeding.picked)).toBeVisible();
  await expect(b.getByText(startA)).toHaveCount(0);
  await expect(spectator.getByText(startA)).toHaveCount(0);
  expect((await view(b)).picks.a).toEqual({ picked: true });
  const seen = await view(spectator);
  expect(JSON.stringify(seen)).not.toContain(startA);
  expect([...seen.decks.a, ...seen.decks.b].filter((s) => s.player || s.ink || s.inks)).toEqual([]);
  await audit(b, "pick-team");
  await audit(spectator, "pick-spectator");

  const startB = await pickFirst(b);
  for (const page of pages) await phase(page, "pick_counter");
  await expect(b.getByText(startA).first()).toBeVisible();
  await expect(a.getByText(startB).first()).toBeVisible();
  await expect(spectator.getByText(startA)).toHaveCount(0);

  const counterA = await pickFirst(a);
  await expect(pickRow(b, teamA).getByText(t.seeding.picked)).toBeVisible();
  await expect(b.getByText(counterA)).toHaveCount(0);
  await expect(spectator.getByText(counterA)).toHaveCount(0);
  expect(JSON.stringify(await view(spectator))).not.toContain(counterA);
  const counterB = await pickFirst(b);
  const restA = players("a").find((p) => p !== startA && p !== counterA)!;
  const restB = players("b").find((p) => p !== startB && p !== counterB)!;

  const seating = [
    [1, startA, counterB],
    [2, counterA, startB],
    [3, restA, restB],
  ] as const;
  for (const page of pages) {
    await phase(page, "playing");
    for (const [no, pa, pb] of seating) {
      const group = page.getByRole("group", { name: t.tables.table(no), exact: true });
      await expect(group.getByText(pa, { exact: true }).first()).toBeVisible();
      await expect(group.getByText(pb, { exact: true }).first()).toBeVisible();
    }
  }
  await audit(judge, "playing-judge");

  const reports = [
    { page: a, table: 1, game: 1, winner: startA },
    { page: a, table: 1, game: 2, winner: counterB },
    { page: b, table: 2, game: 1, winner: counterA },
    { page: b, table: 2, game: 2, winner: counterA },
    { page: judge, table: 3, game: 1, winner: restA },
    { page: judge, table: 3, game: 2, winner: restB },
  ];
  for (const r of reports) {
    await report(r.page, r.table, r.game, r.winner);
    const won = reports.filter((x) => x.table === r.table && x.game <= r.game && x.winner === r.winner).length;
    for (const page of pages.filter((p) => p !== r.page)) {
      const group = page.getByRole("group", { name: t.tables.table(r.table), exact: true });
      await expect(group.getByText(t.tables.wonBy(r.winner), { exact: true })).toHaveCount(won);
    }
  }
  for (const page of pages) {
    await phase(page, "review");
    await expect(page.getByLabel(t.tables.score)).toHaveText("4:2");
  }

  await judge.getByRole("button", { name: t.tables.finish }).click();
  const finish = judge.getByRole("dialog", { name: t.tables.finishTitle });
  await finish.getByRole("button", { name: t.tables.finish }).click();
  await expect(finish).toBeHidden();
  for (const page of pages) {
    await expect(page.getByRole("heading", { level: 2, name: new RegExp(`^${t.title}`) })).toHaveCount(0);
    for (const [team, names] of [
      [teamA, players("a")],
      [teamB, players("b")],
    ] as const) {
      const decks = page.getByRole("region", { name: de.match.deckOf(team) });
      await expect(decks.getByRole("listitem")).toHaveCount(3);
      for (const name of names) await expect(decks.getByText(name).first()).toBeVisible();
    }
  }
  await audit(spectator, "recap-spectator");

  const recap = spectator.getByRole("region", { name: de.match.deckOf(teamA) }).getByRole("link").first();
  await recap.click();
  await expect(spectator).toHaveURL(/\/deck\/\d+$/);
  await expect(spectator.getByText(/Higgins|\d+ Karten/).first()).toBeVisible();

  for (const page of pages) await page.context().close();
});
