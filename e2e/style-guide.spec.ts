// Browser test of the style guide page: it shows a card in each of its
// states, plus the stack, the send button and the board, styled from the
// palette. Two main paths, both in the dark scheme: the parked card under
// its caption with its question in the parked colour, and the stack, send
// and board pieces with their palette colours and the board's wrapping.
// A third covers the reporter's pieces, drawn in the page's flow, and a
// fourth the work units: the standings blocked on you, ready to land,
// blocked until, stopped, landed and working. The states' text and parts are
// Elm unit tests, as are the day scheme and the colour list.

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

test("the guide shows the reporter's pieces in the palette and in the page's flow", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });

  await page.goto(`${server.url}/_internal/style-guide/`);

  const figure = (name: string) =>
    page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: new RegExp(`^${name}$`) }) });
  const none = "rgba(0, 0, 0, 0)";
  const rule = "rgb(95, 95, 95)";
  const ink = "rgb(220, 220, 204)";
  const ground = "rgb(63, 63, 63)";

  const button = figure("Report button").locator(
    '[data-piece="report-button"][data-state="default"]',
  );
  await expect(button).toHaveCSS("background-color", none);
  await expect(button).toHaveCSS("border-top-width", "1px");
  await expect(button).toHaveCSS("border-top-style", "solid");
  await expect(button).toHaveCSS("border-top-color", rule);
  await expect(button).toHaveCSS("color", ink);
  await expect(button).toHaveCSS("position", "static");

  for (const name of ["empty", "with text", "with error"]) {
    const box = figure(name).locator(`[data-piece="report-box"][data-state="${name}"]`);
    await expect(box).toHaveCSS("background-color", ground);
    await expect(box).toHaveCSS("border-top-width", "1px");
    await expect(box).toHaveCSS("border-top-style", "solid");
    await expect(box).toHaveCSS("border-top-color", rule);
    await expect(box).toHaveCSS("color", ink);
    await expect(box).toHaveCSS("position", "static");
    await expect(box.locator('[data-part="text"]')).toHaveCSS("background-color", ground);
  }

  for (const { scheme, actionInk, rule, muted } of [
    { scheme: "dark", actionInk: ink, rule: "rgb(95, 95, 95)", muted: "rgb(159, 159, 143)" },
    {
      scheme: "light",
      actionInk: "rgb(17, 17, 17)",
      rule: "rgb(216, 216, 212)",
      muted: "rgb(107, 107, 102)",
    },
  ] as const) {
    await page.emulateMedia({ colorScheme: scheme });

    for (const name of ["empty", "with text", "with error"]) {
      const box = figure(name).locator(`[data-piece="report-box"][data-state="${name}"]`);

      const dropzone = box.locator('[data-part="dropzone"]');
      await expect(dropzone, `drop area in ${name} in ${scheme}`).toHaveCount(1);
      await expect(dropzone).toHaveCSS("border-top-width", "1px");
      await expect(dropzone).toHaveCSS("border-top-style", "dashed");
      await expect(dropzone).toHaveCSS("border-top-color", rule);
      await expect(dropzone).toHaveCSS("color", muted);

      for (const [part, label, weight] of [
        ["file", "File", "700"],
        ["cancel", "Cancel", "400"],
      ]) {
        const action = box.locator(`[data-part="${part}"]`);
        await expect(action, `${label} in ${name} in ${scheme}`).toHaveText(label);
        await expect(action).toHaveCSS("background-color", none);
        await expect(action).toHaveCSS("border-top-width", "1px");
        await expect(action).toHaveCSS("border-top-style", "solid");
        await expect(action).toHaveCSS("border-top-color", actionInk);
        await expect(action).toHaveCSS("color", actionInk);
        await expect(action).toHaveCSS("font-size", "14px");
        await expect(action).toHaveCSS("min-height", "32px");
        await expect(action).toHaveCSS("padding", "4px 10px");
        await expect(action).toHaveCSS("font-weight", weight);
      }
    }
  }

  await page.emulateMedia({ colorScheme: "dark" });

  await expect(figure("empty").locator("#report-error")).toHaveCount(0);
  await expect(figure("with text").locator("#report-error")).toHaveCount(0);
  const error = figure("with error").locator('[data-part="error"]');
  await expect(error).toHaveText("Cannot reach the server");
  await expect(error).toHaveCSS("color", "rgb(204, 147, 147)");

  const notice = figure("Filed r1").locator('[data-piece="notice"][data-state="default"]');
  await expect(notice).toHaveText("Filed r1");
  await expect(notice).toHaveCSS("color", "rgb(159, 159, 143)");
  await expect(notice).toHaveCSS("position", "static");
});

test("the reporter's pieces sit where the board puts them once the guide's flow wrapper is gone", async ({
  page,
}) => {
  await page.goto(`${server.url}/_internal/style-guide/`);

  const piece = (selector: string) => page.locator(selector).first();
  const button = piece('[data-piece="report-button"][data-state="default"]');
  const box = piece('[data-piece="report-box"][data-state="empty"]');
  const notice = piece('[data-piece="notice"][data-state="default"]');
  for (const sample of [button, box, notice]) {
    await expect(sample).toHaveCSS("position", "static");
  }

  for (const selector of [
    '[data-piece="report-button"][data-state="default"]',
    '[data-piece="report-box"][data-state="empty"]',
    '[data-piece="notice"][data-state="default"]',
  ]) {
    await page.evaluate((s) => {
      document.querySelector(s)!.parentElement!.classList.remove("guide-flow");
    }, selector);
  }

  await expect(button).toHaveCSS("position", "fixed");
  await expect(button).toHaveCSS("top", "8px");
  await expect(button).toHaveCSS("right", "8px");
  await expect(notice).toHaveCSS("position", "fixed");
  await expect(notice).toHaveCSS("top", "40px");
  await expect(notice).toHaveCSS("right", "8px");
  await expect(box).toHaveCSS("position", "fixed");
  await expect(box).toHaveCSS("top", "72px");
  await expect(box).toHaveCSS("right", "8px");
  await expect(box).toHaveCSS("width", "320px");
});

test("the guide shows the keycap as a bordered inline-block", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });

  await page.goto(`${server.url}/_internal/style-guide/`);

  const sample = page
    .locator("figure")
    .filter({ has: page.locator("figcaption", { hasText: /^keycap$/ }) });
  const keycap = sample.locator('[data-piece="keycap"]');
  await expect(keycap).toHaveText("a");
  await expect(keycap).toHaveCSS("display", "inline-block");
  await expect(keycap).toHaveCSS("border-top-width", "1px");
  await expect(keycap).toHaveCSS("border-top-style", "solid");
});

test("the guide marks the unit standings in the palette", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });

  await page.goto(`${server.url}/_internal/style-guide/`);

  const unit = (name: string) =>
    page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: new RegExp(`^${name}$`) }) })
      .locator(`[data-piece="unit"][data-state="${name}"]`);
  const ink = "rgb(220, 220, 204)";
  const muted = "rgb(159, 159, 143)";
  const ground = "rgb(63, 63, 63)";
  const rule = "rgb(95, 95, 95)";

  const waiting = unit("blocked on you");
  await expect(waiting).toBeVisible();
  await expect(waiting).toHaveCSS("background-color", ground);
  await expect(waiting).toHaveCSS("border-top-width", "1px");
  await expect(waiting).toHaveCSS("border-top-style", "solid");
  await expect(waiting).toHaveCSS("border-top-color", rule);
  await expect(waiting).toHaveCSS("color", ink);
  const waitingLabel = waiting.locator('[data-part="standing"]');
  await expect(waitingLabel).toHaveText("blocked on you");
  await expect(waitingLabel).toHaveCSS("background-color", "rgb(140, 208, 211)");
  await expect(waitingLabel).toHaveCSS("color", "rgb(43, 43, 43)");
  await expect(waitingLabel).toHaveCSS("font-weight", "700");

  const stopped = unit("stopped");
  await expect(stopped).toBeVisible();
  await expect(stopped).toHaveCSS("background-color", ground);
  await expect(stopped).toHaveCSS("border-top-color", rule);
  await expect(stopped).toHaveCSS("color", muted);
  const stoppedLabel = stopped.locator('[data-part="standing"]');
  await expect(stoppedLabel).toHaveText("stopped");
  await expect(stoppedLabel).toHaveCSS("color", muted);
  await expect(stopped.locator('[data-part="title"]')).toHaveCSS("color", muted);

  const working = unit("working");
  await expect(working.locator('[data-part="standing"]')).toHaveCSS("color", ink);
  await expect(working.locator('[data-part="standing"]')).toHaveCSS(
    "background-color",
    "rgba(0, 0, 0, 0)",
  );

  const ready = unit("ready to land").locator('[data-part="standing"]');
  await expect(ready).toHaveCSS("background-color", "rgb(140, 208, 211)");
  await expect(ready).toHaveCSS("color", "rgb(43, 43, 43)");
  await expect(ready).toHaveCSS("font-weight", "700");

  const landed = unit("landed");
  await expect(landed).toHaveCSS("background-color", ground);
  await expect(landed).toHaveCSS("color", muted);
  await expect(landed.locator('[data-part="standing"]')).toHaveCSS("color", muted);
  await expect(landed.locator('[data-part="title"]')).toHaveCSS("color", muted);

  const until = unit("blocked until").locator('[data-part="standing"]');
  await expect(until).toHaveCSS("color", ink);
  await expect(until).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
});
