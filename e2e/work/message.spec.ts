// The browser test of "Message" on a session's line on the Work tab. It alone
// proves a message end to end: that the press opens a box with the cursor in
// it, that Enter puts the message under the line and a claim gets its text once,
// that a message whose reply is lost stands once before it is sent again,
// reaches the real server again and is logged once, that the cursor and the
// text stay while other sessions' lines come in above, that an unsent message is
// still there after a reload, and the button,
// box and message at phone widths.
//
// The box's keys and buttons, the message's states, the kept lines, Dismiss,
// refusals and new ids are elm-test (web/tests); the claim, the refusals, the
// log, replay and a restart are go test (internal/server, internal/board); how
// a session runs a message is mod-test (mod/hooks/messages.test.tsx).

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";

let server: Server;
let shop: string;

// A session file for a running, idle session in /w/shop. Each needs a live pid
// of its own.
const runs = (pid: number, sessionId: string, name: string) =>
  writeFileSync(
    join(server.sessions, `${pid}.json`),
    JSON.stringify({ pid, sessionId, name, cwd: shop, status: "idle" }),
  );

// Running session s1 "Fix fonts", which docket has heard from and has no thread.
test.beforeEach(async ({ request }) => {
  server = await startServer();
  shop = join(server.dir, "w", "shop");
  runs(process.pid, "s1", "Fix fonts");
  const heard = await request.post(`${server.url}/api/sessions/s1/state`, {
    data: { status: "idle", project: shop },
  });
  expect(heard.status(), "POST /api/sessions/s1/state should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
});

async function claim(request: APIRequestContext) {
  const reply = await request.post(`${server.url}/api/sessions/s1/claim`, {
    data: { on: true },
  });
  return {
    status: reply.status(),
    body: await reply.json(),
  };
}

const given = (text: string) => ({
  status: 200,
  body: { batch: expect.any(String), text, kind: "message" },
});

// s1 has no thread, so with no message left docket does not know it.
const nothing = { status: 404, body: { error: "unknown session s1" } };

const messagedInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "session.messaged")
    .map((line) => line.data.text);

const lineOf = (page: Page, label: string) =>
  page.locator('#work [data-piece="work-session"]').filter({
    has: page.locator('[data-part="label"]', { hasText: new RegExp(`^${label}$`) }),
  });

// Where a part is drawn, left to right and top to bottom.
async function edges(part: Locator) {
  await expect(part).toBeVisible();
  const b = (await part.boundingBox())!;
  return { left: b.x, right: b.x + b.width, top: b.y, bottom: b.y + b.height };
}

// That part is drawn from left to right inside place, its text included.
async function expectWithin(part: Locator, place: Locator, what: string) {
  const outer = await edges(place);
  const inner = await edges(part);
  const text = await part.evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    const rects = [...range.getClientRects()];
    return {
      left: Math.min(...rects.map((r) => r.left)),
      right: Math.max(...rects.map((r) => r.right)),
    };
  });
  for (const [name, b] of [
    [what, inner],
    [`the text of ${what}`, text],
  ] as const) {
    expect(b.left, `${name} should start inside its place`).toBeGreaterThanOrEqual(outer.left - 0.5);
    expect(b.right, `${name} should end inside its place`).toBeLessThanOrEqual(outer.right + 0.5);
  }
}

async function expectNoSidewaysScroll(page: Page) {
  const w = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(w.scroll, "the page should not scroll sideways").toBe(w.client);
}

test("a message written on a session's Work line reaches the session once", { tag: "@long" }, async ({
  page,
  request,
  browser,
}) => {
  await page.goto(`${server.url}/work`);
  const line = lineOf(page, "Fix fonts");
  const button = line.locator('[data-part="message-button"]');
  const box = line.locator('[data-part="message-box"]');
  const field = page.getByRole("textbox", { name: "Message to Fix fonts" });
  const message = line.locator('[data-part="message"]');
  const text = message.locator('[data-part="message-text"]');
  const unsent = message.locator('[data-part="unsent"]');

  async function send(words: string) {
    await button.click();
    await field.fill(words);
    await field.press("Enter");
  }

  await test.step("Message opens a box, Enter sends it, and a claim gets the text once", async () => {
    await expect(line).toBeVisible();
    await expect(button, "the line should have the Message button").toHaveText("Message");

    await page.getByRole("button", { name: "Message Fix fonts", exact: true }).click();

    await expect(field).toHaveValue("");
    await expect(field).toBeFocused();

    await page.keyboard.type("Continue with the tests");
    await page.keyboard.press("Enter");

    await expect(box).toHaveCount(0);
    await expect(text).toHaveText("Message: Continue with the tests");
    await expect(unsent).toHaveCount(0);
    await expect(message.locator('[data-part="message-state"]')).toHaveText("not picked up yet");

    expect(await claim(request), "the first claim").toEqual(given("Continue with the tests"));
    expect(await claim(request), "the claim after it").toEqual(nothing);
    await expect(message).toHaveCount(0);
  });

  await test.step("a message whose reply is lost is sent again and taken once", async () => {
    const changes: string[] = [];
    let release = () => {};
    const released = new Promise<void>((resolve) => (release = resolve));
    await page.context().route("**/api/sessions/s1/message", async (route) => {
      changes.push(route.request().headers()["docket-change"]);
      if (changes.length === 1) {
        await route.fetch();
        await route.abort();
        return;
      }
      await released;
      await route.continue();
    });

    await send("Skip the docs");

    // The page waits up to 10 s between two attempts.
    await expect
      .poll(() => changes.length, { message: "the message should be sent again", timeout: 30_000 })
      .toBe(2);
    // The second attempt is held, so the page has had no reply yet.
    await expect(message.locator('[data-part="message-state"]')).toHaveText("not picked up yet");
    await expect(message, "the message should stand once").toHaveCount(1);
    await expect(unsent).toHaveCount(0);
    const resent = page.waitForResponse("**/api/sessions/s1/message");
    release();
    await resent;
    await expect(unsent).toHaveCount(0);
    expect(new Set(changes).size, "both attempts should carry the same change id").toBe(1);
    expect(messagedInLog(), "one session.messaged line for each message").toEqual([
      "Continue with the tests",
      "Skip the docs",
    ]);
    expect(await claim(request), "the first claim").toEqual(given("Skip the docs"));
    expect(await claim(request), "the claim after it").toEqual(nothing);
    await expect(message).toHaveCount(0);
    await page.context().unroute("**/api/sessions/s1/message");
  });

  await test.step("the cursor and the text stay while two lines come in above", async () => {
    await button.click();
    await expect(field).toBeFocused();
    await page.keyboard.type("Continue with ");

    runs(process.ppid, "s2", "Add a footer");
    runs(1, "s3", "Bump the port");

    const others = [lineOf(page, "Add a footer"), lineOf(page, "Bump the port")];
    for (const other of others) await expect(other).toBeVisible();
    await expect(field).toBeFocused();
    await page.keyboard.type("the tests");
    await expect(field).toHaveValue("Continue with the tests");
    const own = await edges(line);
    for (const other of others) {
      expect((await edges(other)).bottom, "the other line should be drawn above").toBeLessThanOrEqual(
        own.top + 0.5,
      );
    }
  });

  await test.step("a reload before the message is sent keeps it, marked as not sent", async () => {
    await page.context().route("**/api/sessions/s1/message", (route) => route.abort());
    await field.press("Enter");
    await expect(unsent).toHaveText("Not sent yet");

    await page.reload();

    await expect(text).toHaveText("Message: Continue with the tests");
    await expect(unsent).toHaveText("Not sent yet");
    expect(messagedInLog(), "docket should not have the message").toEqual([
      "Continue with the tests",
      "Skip the docs",
    ]);
  });

  await test.step("on a phone the button, message and box keep to the screen", async () => {
    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
      hasTouch: true,
      isMobile: true,
    });
    const phone = await context.newPage();
    await phone.goto(`${server.url}/work`);
    const line = lineOf(phone, "Fix fonts");
    const row = line.locator(".session-line");
    const button = line.locator('[data-part="message-button"]');
    const message = line.locator('[data-part="message"]');
    const box = line.locator('[data-part="message-box"]');
    const field = box.locator("textarea");

    const posted = await request.post(`${server.url}/api/sessions/s1/message`, {
      headers: { "Docket-Page": "setup" },
      data: { text: `Read ${"x".repeat(200)} first` },
    });
    expect(posted.status(), "POST /api/sessions/s1/message should succeed").toBe(200);
    await expect(message).toBeVisible();

    for (const width of [390, 360]) {
      await phone.setViewportSize({ width, height: 844 });

      await expect(button).toBeInViewport({ ratio: 1 });
      await expectWithin(button, row, `the button at ${width}`);
      await expectWithin(message, line, `the message at ${width}`);
      await expectWithin(message.locator('[data-part="message-text"]'), message, `the long word at ${width}`);
      await expectNoSidewaysScroll(phone);

      await button.tap();

      await expectWithin(box, line, `the box at ${width}`);
      await expectWithin(field, box, `the box's field at ${width}`);
      await expectNoSidewaysScroll(phone);
      expect(
        await field.evaluate((el) => parseFloat(getComputedStyle(el).fontSize)),
        `the field's font size at ${width}`,
      ).toBeGreaterThanOrEqual(16);

      await box.locator('[data-part="cancel"]').tap();
      await expect(box).toHaveCount(0);
    }
    await context.close();
  });
});
