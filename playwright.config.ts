import { defineConfig } from "@playwright/test";

export default defineConfig({
  globalSetup: "./e2e/global-setup.ts",
  testDir: "./e2e",
  testMatch: "**/*.spec.ts",
  fullyParallel: true,
  workers: "65%",
  // Tag a test that takes over about 6 s with @long. Long tests start first, so
  // that none is left running alone at the end.
  projects: [
    { name: "long", grep: /@long/ },
    { name: "rest", grepInvert: /@long/ },
  ],
  outputDir: "./e2e/test-results",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: "list",
  use: { browserName: "chromium" },
});
