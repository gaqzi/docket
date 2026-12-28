// That you write to a session on Work and it gets the message once, and that you
// dismiss a message it never picked up.
// The cases: the Elm and Go tests of work.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { ChildProcess, spawn } from "node:child_process";
import { once } from "node:events";
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, linesInLog, startServer } from "../helpers/docket";
import { outOfReach } from "../helpers/connection";
import { box as edges, fontSize, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";
import {
  boxCancel, boxField, messageBox, messageButton, messageOn, messageState, messageText, messageUnsent,
  noAgents, sessionInWork, sessionRow,
} from "./you";

let server: Server;
let shop: string;
// The process of the session "Fix fonts".
let fixFonts: ChildProcess;

// A session file for a running, idle session in /w/shop. Each needs a live pid
// of its own.
const runs = (pid: number, sessionId: string, name: string) =>
  writeFileSync(
    join(server.sessions, `${pid}.json`),
    JSON.stringify({ pid, sessionId, name, cwd: shop, status: "idle" }),
  );

// Running session s1 "Fix fonts", which docket has heard from and has no thread.
test.beforeEach(async () => {
  server = await startServer();
  shop = join(server.dir, "w", "shop");
  fixFonts = spawn("sleep", ["600"], { stdio: "ignore" });
  runs(fixFonts.pid!, "s1", "Fix fonts");
  await session(server.url, "s1", shop).goesIdle();
});

test.afterEach(() => {
  fixFonts?.kill();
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

const messagedInLog = () => linesInLog(server, "session.messaged").map((line) => line.data.text);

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
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);
}

test("you write to a session, and it gets the message once", { tag: "@long" }, async ({
  page,
  request,
  browser,
}) => {
  await page.goto(`${server.url}/work`);
  const line = sessionInWork(page, "Fix fonts");
  const button = messageButton(line);
  const box = messageBox(line);
  const field = page.getByRole("textbox", { name: "Message to Fix fonts" });
  const message = messageOn(line);
  const text = messageText(message);
  const unsent = messageUnsent(message);

  await test.step("you press Message, write and press Enter, and the session gets it once", async () => {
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
    await expect(messageState(message)).toHaveText("not picked up yet");

    expect(await claim(request), "the first claim").toEqual(given("Continue with the tests"));
    expect(await claim(request), "the claim after it").toEqual(nothing);
    await expect(message).toHaveCount(0);
  });

  await test.step("your cursor and text stay while two sessions come in above", async () => {
    await button.click();
    await expect(field).toBeFocused();
    await page.keyboard.type("Continue with ");

    runs(process.ppid, "s2", "Add a footer");
    runs(1, "s3", "Bump the port");

    const others = [sessionInWork(page, "Add a footer"), sessionInWork(page, "Bump the port")];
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

  await test.step("you reload before it is sent, and it is still there, marked as not sent", async () => {
    await outOfReach(page, "**/api/sessions/s1/message");
    await field.press("Enter");
    await expect(unsent).toHaveText("Not sent yet");

    await page.reload();

    await expect(text).toHaveText("Message: Continue with the tests");
    await expect(unsent).toHaveText("Not sent yet");
    expect(messagedInLog(), "docket should not have the message").toEqual(["Continue with the tests"]);
  });

  await test.step("on a phone you see the button, message and box within the screen", async () => {
    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
      hasTouch: true,
      isMobile: true,
    });
    const phone = await context.newPage();
    await phone.goto(`${server.url}/work`);
    const line = sessionInWork(phone, "Fix fonts");
    const row = sessionRow(line);
    const button = messageButton(line);
    const message = messageOn(line);
    const box = messageBox(line);
    const field = boxField(box);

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
      await expectWithin(messageText(message), message, `the long word at ${width}`);
      await expectNoSidewaysScroll(phone);

      await button.tap();

      await expectWithin(box, line, `the box at ${width}`);
      await expectWithin(field, box, `the box's field at ${width}`);
      await expectNoSidewaysScroll(phone);
      expect(await fontSize(field), `the field's font size at ${width}`).toBeGreaterThanOrEqual(16);

      await boxCancel(box).tap();
      await expect(box).toHaveCount(0);
    }
    await context.close();
  });
});

test("you dismiss a message a session never picked up", async ({ page }) => {
  await page.goto(`${server.url}/work`);
  const line = sessionInWork(page, "Fix fonts");
  const message = messageOn(line);
  await messageButton(line).click();
  const field = page.getByRole("textbox", { name: "Message to Fix fonts" });
  await field.fill("Continue with the tests");
  await field.press("Enter");
  await expect(messageState(message)).toHaveText("not picked up yet");
  await expect.poll(messagedInLog).toEqual(["Continue with the tests"]);

  const gone = once(fixFonts, "exit");
  fixFonts.kill();
  await gone;
  await expect(messageState(message)).toHaveText("not picked up, the session has ended");

  await message.getByRole("button", { name: "Dismiss" }).click();

  const text = page.getByText("Continue with the tests");
  await expect(text).toHaveCount(0);
  await expect
    .poll(() => linesInLog(server, "session.removed").map(({ data }) => ({ session: data.session, cards: data.cards })))
    .toEqual([{ session: "s1", cards: [] }]);

  await page.reload();
  // Work says this only once the board is in.
  await expect(noAgents(page)).toBeVisible();
  await expect(text).toHaveCount(0);
});
