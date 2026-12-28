// Browser tests of how the report box and its button look. They alone prove
// where the box opens and how wide it is, on a phone and in a desktop window,
// that the button is opaque, as the style guide's sample is, clear of the keys
// hint, and on top of what scrolls under it.
// The cases: the Elm and Go tests of reports.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { barBottom, box, fontSize, frames, openAtWidth, openOnPhone, restingY, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";

const question =
  "Which port should the proxy listen on while the old one is still bound?";

let server: Server;

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => server?.stop());

// The one card behind the report box.
const askForThePort = () =>
  session(server.url, "s1", "/work/shop").asks([
    { question, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
  ]);

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

test("the report box fits a phone", async ({ browser }) => {
  await askForThePort();
  const { page, context } = await openOnPhone(browser, server.url);
  await expect(page.locator("#card-c1")).toContainText(question);

  await test.step("the report box", async () => {
    await page.locator("#report-button").tap();

    const b = await box(page.locator("#report-box"));
    expect(b.left, "the box should be 8 pixels inside the left edge").toBeCloseTo(
      8,
      1,
    );
    expect(b.right, "the box should be 8 pixels inside the right edge").toBeCloseTo(
      390 - 8,
      1,
    );
    await expectNoSidewaysScroll(page);
    expect(b.top, "the box should open below the bar").toBeGreaterThanOrEqual(await barBottom(page));
  });

  const reportText = page.locator('#report-box textarea[data-part="text"]');

  await test.step("the report box's field is big enough not to zoom the phone", async () => {
    expect(
      await fontSize(reportText),
      "the report field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("held sideways, the report box's field is big enough not to zoom the phone", async () => {
    await page.setViewportSize({ width: 844, height: 390 });

    expect(
      await fontSize(reportText),
      "the report field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await context.close();
});

test("a desktop window keeps its report box width", async ({ page }) => {
  await askForThePort();
  await openAtWidth(page, server.url, 1280);
  await expect(page.locator("#card-c1")).toContainText(question);

  await page.locator("#report-button").click();

  const b = await box(page.locator("#report-box"));
  expect(b.right - b.left, "the report box should be 320 pixels wide").toBe(320);
});

test("the report button stays on top of dimmed options and chips", async ({
  page,
}) => {
  // Three asks, c1 to c3.
  await session(server.url, "s1", "/work/shop").asks(
    [
      {
        question: "Which port?",
        options: ["8080", "9090"],
        recommendation: "Use 8080",
        why: "It is free on every machine.",
      },
      {
        question: "Which title?",
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      },
      {
        question: "Keep the flag?",
        options: ["yes", "no"],
        recommendation: "yes",
        why: "Nobody uses it.",
      },
    ],
    { briefing: "the server story" },
  );

  await page.setViewportSize({ width: 160, height: 250 });
  await page.goto(`${server.url}/`);
  const taken = page.waitForResponse((r) => r.request().method() === "POST" && r.ok());
  await page
    .locator("#card-c1")
    .getByRole("button", { name: "8080 (suggested)" })
    .click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
  // The board showing the answer may still scroll the page, and a click on a
  // moving page can miss.
  await taken;
  await page.waitForResponse((r) => r.url().includes("/api/board"));
  await frames(page, 6);
  await restingY(page);
  const c3 = page.locator("#card-c3");
  await c3.getByRole("textbox").fill("no, drop it");
  // Leaving typing mode drops the "Typing" tag, which moves "Use" up at this
  // width, so a press that begins while the box has focus can be lost.
  await c3.getByRole("textbox").blur();
  await expect(c3.locator('[data-part="tag"]', { hasText: "Typing" })).toHaveCount(0);
  await restingY(page);
  await c3.getByRole("button", { name: "Use", exact: true }).click();
  await expect(c3.locator(".chip-name")).toBeVisible();

  for (const target of [".option-dimmed", ".chip-name"]) {
    const topmost = await page.evaluate((selector) => {
      const button = document.getElementById("report-button")!;
      const element = document.querySelector(selector)!;
      window.scrollBy(0, element.getBoundingClientRect().top - button.getBoundingClientRect().top);
      const b = button.getBoundingClientRect();
      const e = element.getBoundingClientRect();
      const left = Math.max(b.left, e.left);
      const right = Math.min(b.right, e.right);
      const top = Math.max(b.top, e.top);
      const bottom = Math.min(b.bottom, e.bottom);
      if (left >= right || top >= bottom) {
        return { overlap: false, isButton: false };
      }
      const hit = document.elementFromPoint((left + right) / 2, (top + bottom) / 2);
      return { overlap: true, isButton: !!hit && button.contains(hit) };
    }, target);

    expect(topmost.overlap, `${target} should be scrolled under the report button's box`).toBe(true);
    expect(topmost.isButton, `the report button should be the topmost element over ${target}`).toBe(true);
  }
});

test("the report button is opaque and the same on the board and in the guide", async ({
  page,
}) => {
  for (const { scheme, background, rule, ink } of [
    {
      scheme: "light",
      background: "rgb(246, 246, 244)",
      rule: "rgb(216, 216, 212)",
      ink: "rgb(17, 17, 17)",
    },
    {
      scheme: "dark",
      background: "rgb(63, 63, 63)",
      rule: "rgb(95, 95, 95)",
      ink: "rgb(220, 220, 204)",
    },
  ] as const) {
    await page.emulateMedia({ colorScheme: scheme });

    await page.goto(`${server.url}/`);
    const board = page.locator("#report-button");
    await expect(board).toHaveCSS("background-color", background);
    await expect(board).toHaveCSS("opacity", "1");
    await expect(board).toHaveCSS("border-top-width", "1px");
    await expect(board).toHaveCSS("border-top-style", "solid");
    await expect(board).toHaveCSS("border-top-color", rule);
    await expect(board).toHaveCSS("color", ink);

    await page.goto(`${server.url}/_internal/style-guide/`);
    const sample = page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: /^Report button$/ }) })
      .locator('[data-piece="report-button"][data-state="default"]');
    await expect(sample).toHaveCSS("background-color", background);
    await expect(sample).toHaveCSS("opacity", "1");
  }

  await test.step("the reporter's pieces sit at their fixed places on the board", async () => {
    await page.goto(`${server.url}/`);
    const bottom = await barBottom(page);

    await page.locator("#report-button").click();

    const box = page.locator("#report-box");
    await expect(box).toHaveCSS("position", "fixed");
    expect((await box.boundingBox())!.y, "the box should open below the bar").toBeGreaterThanOrEqual(bottom);
    await expect(box).toHaveCSS("right", "8px");
    await expect(box).toHaveCSS("width", "320px");
  });

  await test.step("the keys hint and the report button do not overlap", async () => {
    for (const width of [1280, 390]) {
      await test.step(`${width} wide`, async () => {
        await page.setViewportSize({ width, height: 720 });
        await page.goto(`${server.url}/`);
        const hint = page.locator('[data-part="keys-hint"]');
        const button = page.locator("#report-button");
        await expect(hint).toBeVisible();
        await expect(button).toBeVisible();

        const a = (await hint.boundingBox())!;
        const b = (await button.boundingBox())!;
        const overlaps =
          a.x < b.x + b.width &&
          b.x < a.x + a.width &&
          a.y < b.y + b.height &&
          b.y < a.y + a.height;

        expect(overlaps, `hint ${JSON.stringify(a)} overlaps button ${JSON.stringify(b)}`).toBe(false);
      });
    }
  });
});
