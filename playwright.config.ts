import { defineConfig } from "@playwright/test";

export default defineConfig({
  globalSetup: "./e2e/global-setup.ts",
  testDir: "./e2e",
  testMatch: "**/*.spec.ts",
  fullyParallel: true,
  outputDir: "./e2e/test-results",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: "list",
  use: { browserName: "chromium" },
});
