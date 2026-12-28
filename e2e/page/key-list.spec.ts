// Browser test of the key list: only a browser shows that the real ?, Escape and
// the Close button open and close it and leave the focus on its card, and that
// the keys hint is visible on the board with a mouse. What the decoders give for
// ? and Escape (fields, modifiers, a held key) is tested in
// web/tests/Reports/ReporterTest.elm; the card keys with the list open in
// web/tests/Page/KeyboardTest.elm; the list staying open in
// web/tests/Page/KeyHintsTest.elm and web/tests/Threads/AnswerTest.elm;
// Escape's order with the report box and when the page draws the keys hint in
// KeyHintsTest.elm; its rows in web/tests/Kit/KeysTest.elm and
// web/tests/Page/KeyListTest.elm. ? typed in a field is a step in
// e2e/threads/keyboard.spec.ts; the hint hidden on a touch screen is in
// e2e/kit/keycaps-by-device.spec.ts. The step at 560 px high proves that the list's
// last row can be scrolled clear of the sync line. The step on the Close
// button's look proves that the style of a started session's "Close tab", which
// marks its button the same way, stays off a panel's Close button.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/screen";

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
const list = (page: Page) => page.locator('[data-piece="key-list"]');

async function openWithC1Focused(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("? opens the key list and ? again closes it", async ({ page }) => {
  await openWithC1Focused(page);
  await expect(page.locator('[data-part="keys-hint"]')).toBeVisible();
  await expect(list(page)).toHaveCount(0);

  await page.keyboard.press("?");

  await expect(list(page)).toBeVisible();
  const bottom = await barBottom(page);
  expect((await list(page).boundingBox())!.y, "the list should open below the bar").toBeGreaterThanOrEqual(bottom);

  await page.keyboard.press("?");

  await expect(list(page)).toHaveCount(0);

  await test.step("Escape closes it and the card stays focused", async () => {
    await page.keyboard.press("?");
    await expect(list(page)).toBeVisible();

    await page.keyboard.press("Escape");

    await expect(list(page)).toHaveCount(0);
    await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  });

  await test.step("its Close button does not take the style of Close tab", async () => {
    await page.keyboard.press("?");
    await expect(list(page)).toBeVisible();

    const look = await list(page)
      .locator('[data-part="close"]')
      .evaluate((el) => {
        const { display, marginTop, minHeight } = getComputedStyle(el);
        return { display, marginTop, minHeight };
      });

    expect(look).toEqual({ display: "inline-block", marginTop: "0px", minHeight: "0px" });
    await page.keyboard.press("?");
    await expect(list(page)).toHaveCount(0);
  });

  await test.step("the Close button closes it", async () => {
    await page.keyboard.press("?");
    await expect(list(page)).toBeVisible();

    await list(page).locator('[data-part="close"]').click();

    await expect(list(page)).toHaveCount(0);
  });

  await test.step("at 560 px high its last row is clear of the sync line", async () => {
    await page.setViewportSize({ width: 1280, height: 560 });
    await page.route("**/api/cards/c1/answer", (route) => route.abort());
    await card(page, "c1").getByRole("button", { name: "8080 (suggested)" }).click();
    const sync = page.locator('[data-piece="sync"]');
    await expect(sync).toBeVisible();
    await page.keyboard.press("?");
    await expect(list(page)).toBeVisible();

    await list(page).evaluate((el) => (el.scrollTop = el.scrollHeight));

    const last = (await list(page).locator('[data-part="row"]').last().boundingBox())!;
    const line = (await sync.boundingBox())!;
    expect(last.y + last.height, "the last row should end above the sync line").toBeLessThanOrEqual(line.y);
  });
});
