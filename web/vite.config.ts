/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import { configDefaults } from "vitest/config";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The CSP's font-src 'self' refuses fonts inlined as data: URLs.
  build: { assetsInlineLimit: (file) => (file.endsWith(".woff2") ? false : undefined) },
  server: {
    proxy: Object.fromEntries(["/api", "/media", "/calendar.ics"].map((path) => [path, "http://localhost:8080"])),
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test-setup.ts"],
    exclude: [...configDefaults.exclude, "e2e/**"],
    // The form tests type through whole pages and take a few seconds each on
    // the CI runner when it runs several jobs at once; the default of 5 s made
    // them fail there at random.
    testTimeout: 20_000,
    // contrast.test.ts reads tokens.css as text; Vitest blanks unlisted CSS.
    css: { include: [/tokens\.css/] },
  },
});
