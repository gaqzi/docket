// Browser tests of the keycaps: the focused card, and the stack holding it,
// show the keys that work there, drawn as keycaps beside what they do, and
// no key bar sits at the foot of the page. Which keycaps each piece draws
// for each place and answer state is an Elm unit test; these are the paths
// through a real page: focusing by key, the keycaps moving with the focus,
// and an answered card and a stack of two sources still showing them.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

const detailsAsk = {
  question: "Which port?",
  options: ["8080", "9090"],
  recommendation: "8080",
  why: "It is the simplest.",
  details: [{ title: "Today", body: "We use 4747." }],
};

const plainAsk = (question: string) => ({
  question,
  options: ["yes", "no"],
  recommendation: "yes",
  why: "It is the simplest.",
});

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const post = async (session: string, source: string, asks: object[]) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: { session, project: "/work/shop", source, briefing: "the next step", asks },
    });
    expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
  };
  await post("s1", "story-1", [detailsAsk, plainAsk("Which title?")]);
  await post("s1", "story-2", [plainAsk("Which colour?")]);
  await post("s3", "post-7", [plainAsk("Keep the flag?")]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const keycaps = (page: Page, id: string) => card(page, id).locator('[data-piece="keycap"]');
const option = (page: Page, id: string, index: number) =>
  card(page, id).locator(".options button").nth(index);

function stackOf(page: Page, session: string) {
  return page.locator('[data-piece="stack"]', {
    has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
  });
}

async function focusFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c4")).toContainText("Keep the flag?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("the focused card shows the keys that work on it, and its stack the keys that move and send", async ({
  page,
}) => {
  await focusFirstCard(page);

  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveText("a");
  await expect(option(page, "c1", 1).locator('[data-piece="keycap"]')).toHaveText("b");
  await expect(option(page, "c1", 0)).toContainText("8080 (suggested)");
  await expect(
    card(page, "c1").locator(".actions").getByRole("button", { name: "park", exact: true }),
  ).toBeVisible();
  await expect(
    card(page, "c1").locator(".actions button").first().locator('[data-piece="keycap"]'),
  ).toHaveText("p");
  await expect(card(page, "c1").locator("textarea")).toHaveAttribute(
    "placeholder",
    "Or type an answer (t)",
  );
  const hints = card(page, "c1").locator('.actions [data-part="hint"]');
  await expect(hints).toHaveCount(2);
  await expect(hints.nth(0)).toHaveText(/^\s*d\s*details\s*$/);
  await expect(hints.nth(1)).toHaveText(/^\s*u\s*go back\s*$/);
  const moveKeys = card(page, "c1").locator('[data-part="move-keys"]');
  await expect(moveKeys.locator('[data-piece="keycap"]')).toHaveText(["j", "k"]);
  await expect(card(page, "c1").locator(".position")).toHaveText("1");

  const active = stackOf(page, "s1");
  await expect(active.locator('[data-part="stack-keys"] [data-piece="keycap"]')).toHaveText([
    "h",
    "l",
  ]);
  await expect(active.locator('[data-piece="send"] button')).toContainText(
    "Send 0 answers",
  );
  await expect(
    active.locator('[data-piece="send"] button [data-piece="keycap"]'),
  ).toHaveText("Shift S");
  await expect(keycaps(page, "c1").first()).toBeVisible();
  await expect(keycaps(page, "c1").first()).toHaveCSS("display", "inline-block");
});

test("the keycaps follow the focus and the card left shows none", async ({ page }) => {
  await focusFirstCard(page);
  await expect(card(page, "c1").locator('[data-part="hint"]')).toHaveCount(2);

  await page.keyboard.press("j");

  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "none");
  await expect(keycaps(page, "c1")).toHaveCount(0);
  await expect(card(page, "c1").locator("textarea")).toHaveAttribute(
    "placeholder",
    "Or type an answer",
  );
  await expect(option(page, "c2", 0).locator('[data-piece="keycap"]')).toHaveText("a");
  await expect(card(page, "c2").locator('[data-part="hint"]')).toHaveText([
    /^\s*u\s*go back\s*$/,
  ]);
});

test("moving to another stack moves the stack keycaps and the Send keycap with it", async ({
  page,
}) => {
  await focusFirstCard(page);
  await expect(stackOf(page, "s3").locator('[data-piece="keycap"]')).toHaveCount(0);

  await page.keyboard.press("l");

  await expect(card(page, "c4")).toHaveAttribute("data-place", "focused");
  await expect(
    stackOf(page, "s3").locator('[data-part="stack-keys"] [data-piece="keycap"]'),
  ).toHaveText(["h", "l"]);
  await expect(
    stackOf(page, "s3").locator('[data-piece="send"] [data-piece="keycap"]'),
  ).toHaveText("Shift S");
  await expect(stackOf(page, "s1").locator('[data-piece="keycap"]')).toHaveCount(0);
  await expect(stackOf(page, "s1").locator('[data-part="stack-keys"]')).toHaveCount(0);
});

test("a picked card that is focused still shows its keycaps", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c4")).toContainText("Keep the flag?");

  await card(page, "c1").getByRole("button", { name: "8080 (suggested)" }).click();

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveText("a");
  await expect(option(page, "c1", 1).locator('[data-piece="keycap"]')).toHaveText("b");
  await expect(card(page, "c1").locator('[data-part="hint"]').last()).toContainText("go back");
});

test("a stack of two sources shows one set of stack keycaps and one Send keycap", async ({
  page,
}) => {
  await focusFirstCard(page);
  await expect(page.locator('[data-part="source"]')).toHaveCount(3);

  const active = stackOf(page, "s1");

  await expect(active.locator('[data-part="stack-keys"]')).toHaveCount(1);
  await expect(active.locator('[data-piece="send"] [data-piece="keycap"]')).toHaveCount(1);
  await expect(card(page, "c3")).toHaveAttribute("data-place", "none");
  await expect(keycaps(page, "c3")).toHaveCount(0);
});

test("no key bar is fixed to the foot of the page", async ({ page }) => {
  await focusFirstCard(page);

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
  await expect(page.locator('[data-piece="keycap"]').first()).toBeVisible();
  await expect(
    page.locator('body > [data-part="keys"], #key-bar, [data-piece="key-bar"]'),
  ).toHaveCount(0);
});

test("on first load the Start here card shows j and k and only its stack shows h and l, and j gives it the full set", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c4")).toContainText("Keep the flag?");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "start here");
  await expect(
    card(page, "c1").locator('[data-part="move-keys"] [data-piece="keycap"]'),
  ).toHaveText(["j", "k"]);
  await expect(keycaps(page, "c1")).toHaveCount(2);
  const starting = stackOf(page, "s1");
  await expect(starting).toHaveAttribute("data-state", "inactive");
  await expect(starting.locator('[data-part="active-label"]')).toHaveCount(0);
  await expect(
    starting.locator('[data-part="stack-keys"] [data-piece="keycap"]'),
  ).toHaveText(["h", "l"]);
  await expect(starting.locator('[data-piece="send"] [data-piece="keycap"]')).toHaveCount(0);
  await expect(stackOf(page, "s3").locator('[data-piece="keycap"]')).toHaveCount(0);
  await expect(page.locator('[data-piece="keycap"]')).toHaveCount(4);
  await expect(card(page, "c1").locator("textarea")).toHaveAttribute(
    "placeholder",
    "Or type an answer",
  );

  await page.keyboard.press("j");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveText(["a"]);
  await expect(card(page, "c1").locator('[data-part="hint"]')).toHaveCount(2);
});

test("an option with its own details shows Shift and its letter, and the others only their letter", async ({
  request,
  page,
}) => {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s9",
      project: "/work/shop",
      source: "story-9",
      briefing: "the next step",
      asks: [
        {
          question: "Which shade?",
          options: ["red", "green"],
          recommendation: "red",
          why: "It is the simplest.",
          details: [{ title: "Why green", body: "Calmer.", option: "green" }],
        },
      ],
    },
  });
  expect(posted.status()).toBe(200);
  await page.goto(`${server.url}/`);
  await expect(page.getByText("Which shade?")).toBeVisible();
  const id = (await page.locator("article", { hasText: "Which shade?" }).getAttribute("id"))!;
  const coloured = page.locator(`#${id}`);
  await expect(coloured.locator('[data-piece="keycap"]')).toHaveCount(0);

  await coloured.locator("textarea").focus();
  await page.keyboard.press("Escape");
  await expect(coloured).toHaveAttribute("data-place", "focused");

  const options = coloured.locator(".options button");
  await expect(options.nth(0).locator('[data-piece="keycap"]')).toHaveText(["a"]);
  await expect(options.nth(1).locator('[data-piece="keycap"]')).toHaveText(["b", "Shift b"]);
});

test("while typing the keycaps give way to the Enter and Esc hints, and Escape brings them back", async ({
  page,
}) => {
  await focusFirstCard(page);

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(option(page, "c1", 0).locator('[data-piece="keycap"]')).toHaveCount(0);
  await expect(card(page, "c1").locator('[data-part="move-keys"]')).toHaveCount(0);
  await expect(card(page, "c1").locator("textarea")).toHaveAttribute(
    "placeholder",
    "Or type an answer",
  );
  const hints = card(page, "c1").locator('.actions [data-part="hint"]');
  await expect(hints).toHaveCount(2);
  await expect(hints.nth(0)).toHaveText(/^\s*Enter\s*use\s*$/);
  await expect(hints.nth(1)).toHaveText(/^\s*Esc\s*leave\s*$/);
  await expect(keycaps(page, "c1")).toHaveCount(2);
  const active = stackOf(page, "s1");
  await expect(active).toHaveAttribute("data-state", "active");
  await expect(active.locator('[data-part="stack-keys"]')).toHaveCount(0);
  await expect(active.locator('[data-piece="keycap"]')).toHaveCount(2);

  await page.keyboard.press("Escape");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(
    active.locator('[data-part="stack-keys"] [data-piece="keycap"]'),
  ).toHaveText(["h", "l"]);
  await expect(
    active.locator('[data-piece="send"] [data-piece="keycap"]'),
  ).toHaveText("Shift S");
  await expect(card(page, "c1").locator('[data-part="hint"]')).toHaveCount(2);
});

test("the Send button's Shift S keycap is drawn to the right of its label", async ({ page }) => {
  await focusFirstCard(page);

  const send = stackOf(page, "s1").locator('[data-piece="send"] button');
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
});

test("the focused card's j and k keycaps sit inside the gutter, clear of the card's content", async ({
  page,
}) => {
  await focusFirstCard(page);

  const gutter = card(page, "c1").locator(".gutter");
  const gutterBox = (await gutter.boundingBox())!;
  const contentBox = (await card(page, "c1").locator(":scope > div").boundingBox())!;
  const caps = card(page, "c1").locator('[data-part="move-keys"] [data-piece="keycap"]');
  await expect(caps).toHaveCount(2);

  for (let i = 0; i < 2; i++) {
    const box = (await caps.nth(i).boundingBox())!;
    expect(box.x, `keycap ${i} starts inside the gutter`).toBeGreaterThanOrEqual(gutterBox.x - 0.5);
    expect(box.x + box.width, `keycap ${i} ends inside the gutter`).toBeLessThanOrEqual(
      gutterBox.x + gutterBox.width + 0.5,
    );
    expect(box.x + box.width, `keycap ${i} ends before the card's content`).toBeLessThanOrEqual(
      contentBox.x + 0.5,
    );
  }
  const overflow = await gutter.evaluate((el) => ({
    scroll: el.scrollWidth,
    client: el.clientWidth,
  }));
  expect(overflow.scroll, "the gutter does not overflow").toBeLessThanOrEqual(overflow.client);
});
