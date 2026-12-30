// Where the keycaps and hints show, with a mouse and on a touch screen, and how
// the Send button draws its keycap.
// The cases: the Elm and Go tests of kit.

import { test, expect, Browser, Page } from "@playwright/test";
import { Server, linesInLog, startServer } from "../helpers/docket";
import { openAtWidth } from "../helpers/screen";
import { session } from "../helpers/session";
import { fields, hints, options, questionLine, thread } from "../threads/you";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async () => {
  server = await startServer();
  servers.push(server);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Asks the one thread of these tests, with these details.
const asks = (details?: { title: string; body: string }[]) =>
  session(server.url, "s1", "/work/shop").asks([
    {
      question: "Which port?",
      options: ["8080", "9090"],
      recommendation: "8080",
      why: "It is the simplest.",
      details,
    },
  ]);

// The thread of these tests, and its field.
const port = (page: Page) => thread(page, "Which port?");
const portField = (page: Page) => fields(port(page));

async function openThread(page: Page, width: number) {
  await openAtWidth(page, server.url, width);
  await expect(port(page)).toContainText("Which port?");
}

async function focusFirstThread(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(port(page)).toContainText("Which port?");
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(port(page)).toHaveAttribute("data-place", "focused");
}

// No key is pressed on a touch screen: you are put on a thread by tapping, and
// leaving its field by a tap leaves you on it.
async function tapOntoThread(page: Page) {
  await portField(page).tap();
  await expect(port(page)).toHaveAttribute("data-place", "typing");
  await questionLine(port(page)).tap();
  await expect(port(page)).toHaveAttribute("data-place", "focused");
}

// A touch context without isMobile, which the viewport tag would make lay the
// page out at the device's width.
async function openOnTouchScreen(browser: Browser, width: number) {
  const context = await browser.newContext({
    hasTouch: true,
    viewport: { width, height: 800 },
  });
  const page = await context.newPage();
  await openThread(page, width);
  const seen = await page.evaluate(() => ({
    width: window.innerWidth,
    touch: window.matchMedia("(hover: none) and (pointer: coarse)").matches,
  }));
  expect(seen.width, "the touch screen should be as wide as asked").toBe(width);
  expect(seen.touch, "the context should be a touch screen with no mouse").toBe(
    true,
  );
  await tapOntoThread(page);
  return { page, context };
}

// The only thread stays focused when parked; a reload leaves it folded.
async function reloadParked(page: Page) {
  await expect(port(page)).toHaveAttribute("data-state", "parked");
  // The page shows the park before it has stored it, and drops it from storage
  // once the server has it, so the server's log is what to wait on.
  await expect
    .poll(() => linesInLog(server, "card.later").length, {
      message: "the park should be kept before the reload",
    })
    .toBe(1);
  await page.reload();
  await expect(port(page).locator(".options")).toHaveCount(0);
}

const mouseLine = (page: Page) => port(page).locator(".hint");
const touchLine = (page: Page) => port(page).locator(".hint-touch");

const keycaps = (page: Page) => page.locator('[data-piece="keycap"]');
const sendKeycap = (page: Page) =>
  page.locator('[data-piece="send"] button [data-piece="keycap"]');

async function expectNoKeycapVisible(page: Page) {
  expect((await keycaps(page).count()) > 0, "keycaps should stay in the page").toBe(true);
  await expect(keycaps(page).locator("visible=true")).toHaveCount(0);
}

test("the Send button's S-s keycap is drawn to the right of its label", async ({ page }) => {
  await asks();
  await focusFirstThread(page);

  const send = page.locator('[data-piece="send"] button');
  const sendBox = (await send.boundingBox())!;
  const capBox = (await send.locator('[data-piece="keycap"]').boundingBox())!;
  const labelEnd = await send.evaluate((button) => {
    const text = Array.from(button.childNodes).find((n) => n.nodeType === Node.TEXT_NODE)!;
    const range = document.createRange();
    range.selectNodeContents(text);
    return range.getBoundingClientRect().right;
  });

  expect(capBox.x, "the keycap starts at or after the end of the label text").toBeGreaterThanOrEqual(
    labelEnd - 0.5,
  );
  expect(capBox.x + capBox.width, "the keycap is inside the button").toBeLessThanOrEqual(
    sendBox.x + sendBox.width + 0.5,
  );
  await expect(port(page).locator('[data-piece="keycap"]').first()).toHaveCSS("display", "inline-block");

  await test.step("no key bar is fixed to the foot of the page", async () => {
    const fixedAtFoot = await page.evaluate(() =>
      Array.from(document.querySelectorAll("body *"))
        .filter((el) => {
          const style = getComputedStyle(el);
          const box = el.getBoundingClientRect();
          return (
            (style.position === "fixed" || style.position === "sticky") &&
            box.height > 0 &&
            box.bottom > window.innerHeight / 2
          );
        })
        .map((el) => el.outerHTML.slice(0, 80)),
    );

    expect(fixedAtFoot, "no element should be fixed to the lower half of the page").toEqual([]);
    await expect(
      page.locator('body > [data-part="keys"], #key-bar, [data-piece="key-bar"]'),
    ).toHaveCount(0);
  });
});

// The mouse is Playwright's default context.
test("with a mouse the keycaps show, also on a narrow window", async ({ page }) => {
  await asks([{ title: "Today", body: "We use 4747." }]);
  await openThread(page, 390);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(port(page)).toHaveAttribute("data-place", "focused");

  await expect(sendKeycap(page)).toHaveText("S-s");
  await expect(sendKeycap(page)).toBeVisible();

  await test.step("you see the option's key", async () => {
    const key = options(port(page)).nth(0).locator('[data-piece="keycap"]');
    await expect(key).toHaveText("a");
    await expect(key).toBeVisible();
  });

  await test.step("you see the hints, on a thread and while you type in it", async () => {
    await expect(hints(port(page))).toHaveCount(1);
    await expect(hints(port(page)).nth(0)).toHaveText(/^\s*S-d\s*details\s*$/);
    await expect(hints(port(page)).nth(0)).toBeVisible();

    await page.keyboard.press("t");

    await expect(port(page)).toHaveAttribute("data-place", "typing");
    await expect(hints(port(page))).toHaveCount(2);
    await expect(hints(port(page)).nth(0)).toHaveText(/^\s*Enter\s*use\s*$/);
    await expect(hints(port(page)).nth(0)).toBeVisible();
    await expect(hints(port(page)).nth(1)).toHaveText(/^\s*Esc\s*leave\s*$/);
    await expect(hints(port(page)).nth(1)).toBeVisible();
  });

  // The media query of the keycaps also picks which "Set aside" line a folded
  // parked thread shows.
  await test.step("you park the thread, and its folded line says to click", async () => {
    await port(page).getByRole("button", { name: "park" }).click();
    await reloadParked(page);

    await expect(mouseLine(page)).toBeVisible();
    await expect(touchLine(page)).toHaveCount(1);
    await expect(touchLine(page)).toBeHidden();
  });
});

test("on a touch screen they do not, also on a wide one", async ({ browser }) => {
  await asks([{ title: "Today", body: "We use 4747." }]);
  const { page, context } = await openOnTouchScreen(browser, 1280);

  await expect(sendKeycap(page)).toHaveCount(1);
  await expect(sendKeycap(page)).not.toBeVisible();

  await test.step("you do not see the Send button's keycap on a narrow window either", async () => {
    await page.setViewportSize({ width: 390, height: 800 });

    await expect(sendKeycap(page)).toHaveCount(1);
    await expect(sendKeycap(page)).not.toBeVisible();

    await page.setViewportSize({ width: 1280, height: 800 });
  });

  await test.step("you do not see the option's key", async () => {
    await expect(options(port(page)).nth(0)).toHaveText("8080 (suggested)", { useInnerText: true });
    await expect(options(port(page)).nth(0).locator('[data-piece="keycap"]')).toHaveCount(1);
    await expectNoKeycapVisible(page);
  });

  await test.step("you do not see the hints, on a thread or while you type in it", async () => {
    await expect(hints(port(page))).toHaveCount(1);
    await expect(hints(port(page)).locator("visible=true")).toHaveCount(0);

    await portField(page).tap();

    await expect(port(page)).toHaveAttribute("data-place", "typing");
    await expect(hints(port(page))).toHaveCount(2);
    await expect(hints(port(page)).locator("visible=true")).toHaveCount(0);
  });

  await test.step("you do not see the keys hint", async () => {
    await questionLine(port(page)).tap();
    await expect(port(page)).toHaveAttribute("data-place", "focused");

    await expect(page.locator('[data-part="keys-hint"]')).toHaveCount(1);
    await expect(page.locator('[data-part="keys-hint"]')).not.toBeVisible();
  });

  await test.step("you park the thread, and its folded line says to tap", async () => {
    await port(page).getByRole("button", { name: "park" }).tap();
    await reloadParked(page);

    await expect(touchLine(page)).toBeVisible();
    await expect(mouseLine(page)).toHaveCount(1);
    await expect(mouseLine(page)).toBeHidden();
  });

  await context.close();
});
