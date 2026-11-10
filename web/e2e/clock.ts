// The project has no Node typings; the e2e code runs in Node all the same.
declare const process: { env: Record<string, string | undefined> };

// now is the e2e server's time (playwright.config.ts): the real time moved
// back or forward to where the fixture league's dates are current.
export const now = () => Date.now() + Number(process.env.E2E_CLOCK_OFFSET_MS ?? 0);
