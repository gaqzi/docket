// Browser test of the style guide page: it shows a card in each of its
// states, styled from the palette. One main path: the parked card, in the
// dark scheme, under its caption with its question in the parked colour.
// The other states, the day scheme and the colour list are unit tests.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
});

test("the guide shows the card in each of its states", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });

  await page.goto(`${server.url}/_internal/style-guide/`);

  const sample = page
    .locator("figure")
    .filter({ has: page.locator("figcaption", { hasText: /^parked$/ }) });
  const card = sample.locator('[data-piece="card"][data-state="parked"]');
  await expect(card).toBeVisible();
  await expect(card.locator('[data-part="tag"]')).toHaveText("parked");
  await expect(card.locator('[data-part="question"]')).toHaveCSS(
    "color",
    "rgb(159, 159, 143)",
  );
});
