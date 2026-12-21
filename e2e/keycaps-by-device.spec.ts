// Browser tests of where keycaps show: wherever the device has a mouse or
// trackpad, whatever the window's width, and not on a touch screen with no
// mouse, where the owner taps. A media query is seen only by a browser, so
// these run in Chromium, a mouse context (Playwright's default) and a touch
// context (hasTouch, without isMobile, which the viewport tag would make lay
// the page out at the device's width). Which keycaps each piece draws is covered
// in keycaps.spec.ts and the Elm tests; here only the device and width change.

import { test, expect, Browser, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
          details: [{ title: "Today", body: "We use 4747." }],
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const option = (page: Page, id: string, index: number) =>
  card(page, id).locator(".options button").nth(index);

async function openAtWidth(page: Page, width: number) {
  await page.setViewportSize({ width, height: 800 });
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

async function openOnTouchScreen(browser: Browser, width: number) {
  const context = await browser.newContext({
    hasTouch: true,
    viewport: { width, height: 800 },
  });
  const page = await context.newPage();
  await openAtWidth(page, width);
  const seen = await page.evaluate(() => ({
    width: window.innerWidth,
    touch: window.matchMedia("(hover: none) and (pointer: coarse)").matches,
  }));
  expect(seen.width, "the touch screen should be as wide as asked").toBe(width);
  expect(seen.touch, "the context should be a touch screen with no mouse").toBe(
    true,
  );
  return { page, context };
}

const keycaps = (page: Page) => page.locator('[data-piece="keycap"]');
const sendKeycap = (page: Page) =>
  page.locator('[data-piece="send"] button [data-piece="keycap"]');
const hints = (page: Page) => card(page, "c1").locator('[data-part="hint"]');

async function expectNoKeycapVisible(page: Page) {
  expect((await keycaps(page).count()) > 0, "keycaps should stay in the page").toBe(true);
  await expect(keycaps(page).locator("visible=true")).toHaveCount(0);
}

for (const width of [1280, 900, 390]) {
  test(`a computer with a mouse shows the Send keycap at ${width} pixels`, async ({ page }) => {
    await openAtWidth(page, width);

    await expect(sendKeycap(page)).toHaveText("S-s");
    await expect(sendKeycap(page)).toBeVisible();
  });
}

for (const width of [1280, 390]) {
  test(`a touch screen with no mouse hides the Send keycap at ${width} pixels`, async ({
    browser,
  }) => {
    const { page, context } = await openOnTouchScreen(browser, width);

    await expect(sendKeycap(page)).toHaveCount(1);
    await expect(sendKeycap(page)).not.toBeVisible();

    await context.close();
  });
}

test("a narrow window with a mouse shows the option's key", async ({ page }) => {
  await openAtWidth(page, 390);

  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveText("a");
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toBeVisible();
});

test("a touch screen hides the option's key, though it stays in the page, and the keys still work", async ({
  browser,
}) => {
  const { page, context } = await openOnTouchScreen(browser, 390);

  await expect(option(page, "c1", 0)).toHaveText("8080 (suggested)", { useInnerText: true });
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveCount(1);
  await expectNoKeycapVisible(page);

  await page.keyboard.press("b");

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, picked");

  await context.close();
});

test("the hints are shown at 390 pixels with a mouse, focused and typing", async ({ page }) => {
  await openAtWidth(page, 390);

  await expect(hints(page)).toHaveCount(1);
  await expect(hints(page).nth(0)).toHaveText(/^\s*S-d\s*details\s*$/);
  await expect(hints(page).nth(0)).toBeVisible();

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(hints(page)).toHaveCount(2);
  await expect(hints(page).nth(0)).toHaveText(/^\s*Enter\s*use\s*$/);
  await expect(hints(page).nth(0)).toBeVisible();
  await expect(hints(page).nth(1)).toHaveText(/^\s*Esc\s*leave\s*$/);
  await expect(hints(page).nth(1)).toBeVisible();
});

test("no hint is shown at 1280 pixels on a touch screen, focused or typing, though the hints stay in the page", async ({
  browser,
}) => {
  const { page, context } = await openOnTouchScreen(browser, 1280);

  await expect(hints(page)).toHaveCount(1);
  await expect(hints(page).locator("visible=true")).toHaveCount(0);

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(hints(page)).toHaveCount(2);
  await expect(hints(page).locator("visible=true")).toHaveCount(0);

  await context.close();
});

test("a touch screen with no mouse does not show the keys hint", async ({ browser }) => {
  const { page, context } = await openOnTouchScreen(browser, 1280);

  await expect(page.locator('[data-part="keys-hint"]')).not.toBeVisible();

  await context.close();
});
