import type { BrowserContext } from "@playwright/test";

// The site is dark unless the visitor chooses otherwise. Tests that look at
// both schemes pick "system" up front, so the emulated colorScheme decides.
export const followSystemTheme = (context: BrowserContext) =>
  context.addInitScript(() => localStorage.setItem("inkwell.theme", "system"));
