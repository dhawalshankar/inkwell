import { expect, test, type Page } from "@playwright/test";
import { de } from "../src/i18n/de";

const tile = (page: Page, label: string) =>
  page.locator("dl > div").filter({ has: page.getByText(label, { exact: true }) }).locator("dd");

test("a visitor clicks from the table to a team, one of its matches and a deck", async ({ page }) => {
  await page.goto("/tabelle");
  await expect(page.getByRole("heading", { level: 1, name: de.table.title })).toBeVisible();
  const standings = page.getByRole("region", { name: de.levels(false).name(1), exact: true });
  const leader = standings.getByRole("row").nth(1);
  const teamLink = leader.getByRole("link");
  const team = (await teamLink.textContent())!;
  const teams = (await standings.getByRole("row").count()) - 1;
  expect(teams).toBeGreaterThan(1);

  await teamLink.click();
  await expect(page).toHaveURL(/\/team\/[^/]+$/);
  await expect(page.getByRole("heading", { level: 1, name: team, exact: true })).toBeVisible();
  // Other specs enter results meanwhile, so the exact rank and points may move.
  await expect(tile(page, de.team.rank)).toHaveText(new RegExp(`^\\d+\\. von ${teams}$`));
  await expect(tile(page, de.team.points)).toHaveText(/^\d+$/);

  const played = page.getByRole("region", { name: de.team.results, exact: true });
  // The oldest result listed first, of the current season.
  const matchLink = played.getByRole("list").first().getByRole("link").last();
  const label = (await matchLink.getAttribute("aria-label"))!;
  const [, matchday, opponent, own, other] = label.match(/^(.+), gegen (.+), (\d+):(\d+)$/)!;
  const side = (await matchLink.textContent())!.match(new RegExp(`· (${de.team.home}|${de.team.away})`))![1];
  const home = side === de.team.home;

  await matchLink.click();
  await expect(page).toHaveURL(/\/match\/\d+$/);
  const matchPath = new URL(page.url()).pathname;
  const [teamA, teamB] = home ? [team, opponent] : [opponent, team];
  await expect(page.getByRole("heading", { level: 1, name: de.match.title(teamA, teamB), exact: true })).toBeAttached();
  await expect(page.getByLabel(de.match.result, { exact: true })).toHaveText(home ? `${own}:${other}` : `${other}:${own}`);
  await expect(page.getByText(new RegExp(`${matchday}(?!\\d)`)).first()).toBeVisible();
  const main = page.getByRole("main");
  for (const name of [team, opponent]) await expect(main.getByRole("link", { name, exact: true }).first()).toBeVisible();
  for (const table of [1, 2, 3]) await expect(page.getByRole("group", { name: de.match.table(table), exact: true })).toBeVisible();

  const decks = page.getByRole("region", { name: de.match.deckOf(team), exact: true });
  await expect(decks.getByRole("listitem")).toHaveCount(3);
  const deckLink = decks.getByRole("listitem").first().getByRole("link").first();
  const [deckName, details] = await deckLink.locator("span.block").allTextContents();
  const [, named, cards] = details.match(/^(?:(.+) · )?(\d+) Karten$/)!;
  const player = named ?? deckName;
  await expect(page.getByRole("group", { name: /^Tisch \d$/ }).filter({ hasText: player })).toHaveCount(1);
  const deckPath = (await deckLink.getAttribute("href"))!;

  await deckLink.click();
  await expect(page).toHaveURL(new RegExp(`${deckPath}$`));
  await expect(page.getByText(de.deck.playedBy, { exact: true })).toBeVisible();
  await expect(main.getByRole("link", { name: player, exact: true })).toBeVisible();
  await expect(main.getByRole("link", { name: team, exact: true })).toBeVisible();
  await expect(tile(page, de.deck.cards)).toHaveText(cards);
  const characters = page.getByRole("region", { name: de.deck.types.Character, exact: true });
  expect(await characters.getByRole("listitem").count()).toBeGreaterThan(0);

  await main.locator(`a[href="${matchPath}"]`).click();
  await expect(page).toHaveURL(new RegExp(`${matchPath}$`));
});
