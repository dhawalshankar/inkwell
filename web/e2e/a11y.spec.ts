import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { adminPages, adminState } from "./admin";

const variants = [
  { name: "1280 light", viewport: { width: 1280, height: 800 }, colorScheme: "light" },
  { name: "1280 dark", viewport: { width: 1280, height: 800 }, colorScheme: "dark" },
  { name: "375 light", viewport: { width: 375, height: 812 }, colorScheme: "light" },
  { name: "375 dark", viewport: { width: 375, height: 812 }, colorScheme: "dark" },
] as const;

test.use({ storageState: adminState });

for (const v of variants) {
  test.describe(`axe, ${v.name}`, () => {
    test.use({ viewport: v.viewport, colorScheme: v.colorScheme });
    for (const { path, title } of adminPages) {
      test(path, async ({ page }) => {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
        await page.waitForLoadState("networkidle");
        const { violations } = await new AxeBuilder({ page }).analyze();
        const serious = violations
          .filter((x) => x.impact === "serious" || x.impact === "critical")
          .map((x) => `${x.impact} ${x.id}: ${x.help}\n${x.nodes.map((n) => `  ${n.target.join(" ")}\n    ${n.failureSummary?.replaceAll("\n", "\n    ")}`).join("\n")}`);
        expect(serious, serious.join("\n\n")).toEqual([]);
      });
    }
  });
}
