// Browser test of the keycaps' layout: the Send button's S-s keycap is drawn
// as an inline-block to the right of its label, and no key bar is fixed to
// the foot of the page. It alone proves that layout. Which keycaps each piece
// draws for each focus, typing and answer state are elm-test rows
// (CardViewTest.elm, StackViewTest.elm, KeyHintsTest.elm,
// StackAndCardTest.elm, AnswerTest.elm);
// that a media query hides them on a touch screen is
// e2e/kit/keycaps-by-device.spec.ts; the keys moving the focus on a real page are
// e2e/threads/keyboard.spec.ts, e2e/threads/stack-keys.spec.ts and e2e/threads/type-answer.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;

test.beforeEach(async ({ request }) => {
  server = await startServer();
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
  server?.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);

async function focusFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("the Send button's S-s keycap is drawn to the right of its label", async ({ page }) => {
  await focusFirstCard(page);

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
  await expect(card(page, "c1").locator('[data-piece="keycap"]').first()).toHaveCSS("display", "inline-block");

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
