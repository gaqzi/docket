// Browser tests of where keycaps show: on a desktop-sized screen, and not on
// a phone-sized one, where the owner taps. A media query is seen only by a
// browser, so these run in Chromium at set widths. Which keycaps each piece
// draws is covered in keycaps.spec.ts and the Elm tests; here only the width
// changes. The breakpoint is 900px: 900 is hidden, 901 shown.

import { test, expect, Page } from "@playwright/test";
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

async function expectNoKeycapVisible(page: Page) {
  const keycaps = page.locator('[data-piece="keycap"]');
  expect((await keycaps.count()) > 0, "keycaps should stay in the page").toBe(true);
  await expect(keycaps.locator("visible=true")).toHaveCount(0);
}

test("a desktop-sized screen shows the keys", async ({ page }) => {
  await openAtWidth(page, 1280);

  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveText("a");
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toBeVisible();
});

test("a mobile-sized screen hides the keys, though they stay in the page, and the keys still work", async ({
  page,
}) => {
  await openAtWidth(page, 390);

  await expect(option(page, "c1", 0)).toHaveText("8080 (suggested)", { useInnerText: true });
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveCount(1);
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).not.toBeVisible();
  await expect(option(page, "c1", 1).locator('[data-piece="keycap"]')).not.toBeVisible();
  await expectNoKeycapVisible(page);

  await page.keyboard.press("b");

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, picked");
});

const sendKeycap = (page: Page) =>
  page.locator('[data-piece="send"] button [data-piece="keycap"]');

test("the Send button's keycap is not shown at 900 pixels", async ({ page }) => {
  await openAtWidth(page, 900);

  await expectNoKeycapVisible(page);
  await expect(sendKeycap(page)).toHaveCount(1);
  await expect(sendKeycap(page)).not.toBeVisible();
});

test("the Send button's keycap is shown at 901 pixels", async ({ page }) => {
  await openAtWidth(page, 901);

  await expect(sendKeycap(page)).toHaveText("Shift S");
  await expect(sendKeycap(page)).toBeVisible();
});

const hints = (page: Page) => card(page, "c1").locator('[data-part="hint"]');

test("the focused card's details and go back hints are shown at 1280 pixels", async ({ page }) => {
  await openAtWidth(page, 1280);

  await expect(hints(page)).toHaveCount(2);
  await expect(hints(page).nth(0)).toHaveText(/^\s*d\s*details\s*$/);
  await expect(hints(page).nth(0)).toBeVisible();
  await expect(hints(page).nth(1)).toHaveText(/^\s*u\s*go back\s*$/);
  await expect(hints(page).nth(1)).toBeVisible();
});

test("the typing hints use and leave are shown at 1280 pixels", async ({ page }) => {
  await openAtWidth(page, 1280);

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(hints(page)).toHaveCount(2);
  await expect(hints(page).nth(0)).toHaveText(/^\s*Enter\s*use\s*$/);
  await expect(hints(page).nth(0)).toBeVisible();
  await expect(hints(page).nth(1)).toHaveText(/^\s*Esc\s*leave\s*$/);
  await expect(hints(page).nth(1)).toBeVisible();
});

test("no hint is shown at 390 pixels, focused or typing, though the hints stay in the page", async ({
  page,
}) => {
  await openAtWidth(page, 390);

  await expect(hints(page)).toHaveCount(2);
  await expect(hints(page).locator("visible=true")).toHaveCount(0);
  const focusedText = await card(page, "c1").innerText();
  expect(focusedText).not.toContain("details");
  expect(focusedText).not.toContain("go back");

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(hints(page)).toHaveCount(2);
  await expect(hints(page).locator("visible=true")).toHaveCount(0);
  const typingText = await card(page, "c1").innerText();
  expect(typingText).not.toContain("use");
  expect(typingText).not.toContain("leave");
});
