import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";

export async function seriousViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).analyze();
  return violations
    .filter((x) => x.impact === "serious" || x.impact === "critical")
    .map((x) => `${x.impact} ${x.id}: ${x.help}\n${x.nodes.map((n) => `  ${n.target.join(" ")}\n    ${n.failureSummary?.replaceAll("\n", "\n    ")}`).join("\n")}`);
}
