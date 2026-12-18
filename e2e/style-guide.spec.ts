// Browser test of the style guide page: it shows a card in each of its
// states, plus the stack, the send button and the board, styled from the
// palette. Two main paths, both in the dark scheme: the parked card under
// its caption with its question in the parked colour, and the stack, send
// and board pieces with their palette colours and the board's wrapping.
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

test("the guide shows the stack, the send button and the board in the palette", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });

  await page.goto(`${server.url}/_internal/style-guide/`);

  const figure = (name: string) =>
    page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: new RegExp(`^${name}$`) }) });

  const inactive = figure("inactive").locator('[data-piece="stack"]');
  await expect(inactive).toHaveCSS("border-top-color", "rgb(95, 95, 95)");
  await expect(inactive).toHaveCSS("border-top-width", "8px");

  const active = figure("active").locator('[data-piece="stack"]');
  await expect(active).toHaveCSS("border-top-color", "rgb(240, 223, 175)");
  const label = active.locator('[data-part="active-label"]');
  await expect(label).toHaveCSS("color", "rgb(240, 223, 175)");
  const session = await active.locator('[data-part="session"]').boundingBox();
  const labelBox = await label.boundingBox();
  expect(labelBox!.x).toBeGreaterThanOrEqual(session!.x + session!.width);
  expect(labelBox!.y).toBeLessThan(session!.y + session!.height);
  expect(session!.y).toBeLessThan(labelBox!.y + labelBox!.height);
  await expect(active.locator('[data-part="session"]')).toHaveCSS("font-weight", "700");
  await expect(label).toHaveCSS("border-top-width", "1px");
  await expect(label).toHaveCSS("border-top-style", "solid");
  await expect(label).toHaveCSS("border-top-color", "rgb(240, 223, 175)");
  const count = active.locator('[data-part="count"]');
  await expect(count).toHaveCSS("color", "rgb(159, 159, 143)");
  const countBox = await count.boundingBox();
  const activeBox = await active.boundingBox();
  expect(countBox!.x).toBeGreaterThan(session!.x + session!.width);
  expect(countBox!.x + countBox!.width).toBeGreaterThanOrEqual(
    activeBox!.x + activeBox!.width - 2,
  );

  const withAnswers = figure("with answers").locator("button");
  await expect(withAnswers).toHaveCSS("background-color", "rgb(220, 220, 204)");
  await expect(withAnswers).toHaveCSS("color", "rgb(63, 63, 63)");

  const nothing = figure("nothing answered").locator("button");
  await expect(nothing).toBeDisabled();
  await expect(nothing).toHaveCSS("color", "rgb(159, 159, 143)");
  await expect(nothing).toHaveCSS("border-top-color", "rgb(95, 95, 95)");
  await expect(nothing).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");

  const stacks = figure("default").locator('[data-piece="stack"]');
  await expect(stacks).toHaveCount(2);
  const side = [await stacks.nth(0).boundingBox(), await stacks.nth(1).boundingBox()];
  expect(side[1]!.y).toBe(side[0]!.y);
  expect(side[1]!.x).toBeGreaterThan(side[0]!.x);
  expect(side[0]!.width).toBeGreaterThanOrEqual(420);
  expect(side[1]!.width).toBeGreaterThanOrEqual(420);

  await page.setViewportSize({ width: 400, height: 900 });
  const wrapped = [await stacks.nth(0).boundingBox(), await stacks.nth(1).boundingBox()];
  expect(wrapped[1]!.x).toBe(wrapped[0]!.x);
  expect(wrapped[1]!.y).toBeGreaterThan(wrapped[0]!.y);
});
