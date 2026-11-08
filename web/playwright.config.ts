import { defineConfig, devices } from "@playwright/test";

const port = 4180;
const baseURL = `http://localhost:${port}`;

export default defineConfig({
  testDir: "e2e",
  forbidOnly: true,
  reporter: [["list"]],
  use: { ...devices["Desktop Chrome"], baseURL, locale: "de-DE", timezoneId: "Europe/Berlin" },
  projects: [
    { name: "setup", testMatch: "auth.setup.ts" },
    { name: "e2e", dependencies: ["setup"] },
  ],
  webServer: {
    // A fresh data directory per run, so SEED=demo starts from the fixture league.
    // testdata/demo is read relative to the working directory, the repository root.
    command: 'data=$(mktemp -d) && cd .. && DATA_DIR="$data" exec go run .',
    url: `${baseURL}/healthz`,
    // Without a module cache the first build of modernc.org/sqlite takes minutes.
    timeout: 300_000,
    reuseExistingServer: false,
    stdout: "pipe",
    env: {
      SEED: "demo",
      WEB_DIR: "web/dist",
      PORT: String(port),
      // http, so the session cookie is a plain (not __Host-, not Secure) one.
      PUBLIC_URL: baseURL,
      // The fixture cards, read from the directory; images are fetched only
      // when a page asks for one, and no e2e page does.
      LORCAST_URL: "testdata/lorcast",
      ORIGINAL_URL: "off",
      CGO_ENABLED: "0",
    },
  },
});
