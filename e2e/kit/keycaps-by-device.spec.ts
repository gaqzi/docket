// Browser tests of where keycaps show: wherever the device has a mouse or
// trackpad, whatever the window's width, and not on a touch screen with no
// mouse, where the owner taps. They alone prove that media query, a mouse
// context (Playwright's default) against a touch context (hasTouch, without
// isMobile, which the viewport tag would make lay the page out at the
// device's width). No key is pressed on the touch screen: it is put on a card
// by tapping. Which keycaps and hints each piece draws are elm-test rows
// (CardViewTest.elm, StackViewTest.elm, ReporterViewTest.elm, KeyListTest.elm,
// KeyHintsTest.elm, StackAndCardTest.elm, AnswerTest.elm, MainTest.elm); the
// keys themselves are elm-test rows (KeyboardTest.elm) and run in
// e2e/threads/type-answer.spec.ts and e2e/threads/pick-by-letter.spec.ts.
// The same media query picks which "Set aside" line a folded parked card shows,
// the mouse's or the touch screen's; its words are rows in web/tests/Threads/ParkedFoldTest.elm.

import { test, expect, Browser, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { Server, startServer } from "../helpers/docket";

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
      kind: "story",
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
}

const field = (page: Page) => card(page, "c1").locator("textarea");

// Leaving the field by a tap leaves the owner on the card.
async function tapOntoCard(page: Page) {
  await field(page).tap();
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await card(page, "c1").locator('[data-part="question"]').tap();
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
  await tapOntoCard(page);
  return { page, context };
}

// The only card stays focused when parked; a reload leaves it folded.
async function reloadParked(page: Page) {
  await expect(card(page, "c1")).toHaveAttribute("data-state", "parked");
  // The page shows the park before it has stored it, and drops it from storage
  // once the server has it, so the server's log is what to wait on.
  await expect
    .poll(() => readFileSync(server.log, "utf8"), {
      message: "the park should be kept before the reload",
    })
    .toContain('"card.later"');
  await page.reload();
  await expect(card(page, "c1").locator(".options")).toHaveCount(0);
}

const mouseLine = (page: Page) => card(page, "c1").locator(".hint");
const touchLine = (page: Page) => card(page, "c1").locator(".hint-touch");

const keycaps = (page: Page) => page.locator('[data-piece="keycap"]');
const sendKeycap = (page: Page) =>
  page.locator('[data-piece="send"] button [data-piece="keycap"]');
const hints = (page: Page) => card(page, "c1").locator('[data-part="hint"]');

async function expectNoKeycapVisible(page: Page) {
  expect((await keycaps(page).count()) > 0, "keycaps should stay in the page").toBe(true);
  await expect(keycaps(page).locator("visible=true")).toHaveCount(0);
}

test("a mouse shows the keycaps at 390", async ({ page }) => {
  await openAtWidth(page, 390);
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");

  await expect(sendKeycap(page)).toHaveText("S-s");
  await expect(sendKeycap(page)).toBeVisible();

  await test.step("the option's key", async () => {
    const key = option(page, "c1", 0).locator('[data-piece="keycap"]');
    await expect(key).toHaveText("a");
    await expect(key).toBeVisible();
  });

  await test.step("the hints, focused and typing", async () => {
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

  await test.step("a folded card's line says to click", async () => {
    await card(page, "c1").getByRole("button", { name: "park" }).click();
    await reloadParked(page);

    await expect(mouseLine(page)).toBeVisible();
    await expect(touchLine(page)).toHaveCount(1);
    await expect(touchLine(page)).toBeHidden();
  });
});

test("a touch screen hides the keycaps at 1280", async ({ browser }) => {
  const { page, context } = await openOnTouchScreen(browser, 1280);

  await expect(sendKeycap(page)).toHaveCount(1);
  await expect(sendKeycap(page)).not.toBeVisible();

  await test.step("390", async () => {
    await page.setViewportSize({ width: 390, height: 800 });

    await expect(sendKeycap(page)).toHaveCount(1);
    await expect(sendKeycap(page)).not.toBeVisible();

    await page.setViewportSize({ width: 1280, height: 800 });
  });

  await test.step("the option's key", async () => {
    await expect(option(page, "c1", 0)).toHaveText("8080 (suggested)", { useInnerText: true });
    await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveCount(1);
    await expectNoKeycapVisible(page);
  });

  await test.step("the hints", async () => {
    await expect(hints(page)).toHaveCount(1);
    await expect(hints(page).locator("visible=true")).toHaveCount(0);

    await field(page).tap();

    await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
    await expect(hints(page)).toHaveCount(2);
    await expect(hints(page).locator("visible=true")).toHaveCount(0);
  });

  await test.step("the keys hint", async () => {
    await card(page, "c1").locator('[data-part="question"]').tap();
    await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");

    await expect(page.locator('[data-part="keys-hint"]')).toHaveCount(1);
    await expect(page.locator('[data-part="keys-hint"]')).not.toBeVisible();
  });

  await test.step("a folded card's line says to tap", async () => {
    await card(page, "c1").getByRole("button", { name: "park" }).tap();
    await reloadParked(page);

    await expect(touchLine(page)).toBeVisible();
    await expect(mouseLine(page)).toHaveCount(1);
    await expect(mouseLine(page)).toBeHidden();
  });

  await context.close();
});
