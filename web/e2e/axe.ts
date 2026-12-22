import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";

export async function seriousViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).analyze();
  return violations
    .filter((x) => x.impact === "serious" || x.impact === "critical")
    .map((x) => `${x.impact} ${x.id}: ${x.help}\n${x.nodes.map((n) => `  ${n.target.join(" ")}\n    ${n.failureSummary?.replaceAll("\n", "\n    ")}`).join("\n")}`);
}

// The room keeps an EventSource open, so the page never goes network-idle.
export async function auditRoom(page: Page, name: string) {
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
      await page.screenshot({ path: `test-results/screenshots/${name}-${width}-${colorScheme}.png`, fullPage: true, animations: "disabled" });
    }
  }
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.emulateMedia({ colorScheme: "light" });
}
