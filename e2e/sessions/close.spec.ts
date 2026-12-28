// The browser test of "Close tab", on a docket with a stand-in rex (-rex) and a
// project folder of its own (-workspace): a session docket started, landed with
// nothing to hand over, is closed from its line on the Work tab. It alone proves
// a close end to end: that the press takes the button away and marks the line
// before docket answers, that a close whose reply is lost reaches the real server
// again under its change id, so that rex is asked once and one line is logged,
// and that on a phone "Close tab" and "Remove" are at least 32 px high with no
// sideways scroll, which only a browser lays out. It also alone proves that
// "Remove", focused while its session is still landing, is the same button, with
// the focus, once "Close tab" appears before it, which only a browser's elements
// can tell. And it alone proves that "Close tab" acts only when the press began
// on it: a finger put down on "Remove" and lifted on the "Close tab" drawn there
// meanwhile closes nothing, while Enter on the focused "Close tab" still presses
// it, which takes a browser's touch and keyboard events. The stand-in's
// recorded arguments are all the test sees of rex: no test runs rex or claude.
//
// Who is offered the button, the landing note, the refusals, the waits, a reload
// and the typing field's focus are elm-test (web/tests/Sessions/CloseTest.elm);
// the server's refusals, rex's failures, the log line and a resend's reply are
// go tests (internal/server).

import { test, expect } from "@playwright/test";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { rexCalls } from "../helpers/rex";

const session = "s-claude-1";

let tmp: string;
let rexDir: string;
let server: Server;

const closedInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "session.closed");

test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-close-"));
  const workspace = join(tmp, "workspace");
  mkdirSync(join(workspace, "docket"), { recursive: true });
  // Through a symlink, as e2e/sessions/start.spec.ts runs the stand-in.
  rexDir = join(tmp, "rex");
  mkdirSync(rexDir);
  const rex = join(rexDir, "rex");
  symlinkSync(resolve("internal/server/testdata/rex"), rex);
  server = await startServer(["-rex", rex, "-workspace", workspace]);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

test("Close tab on a landed session's Work line closes its tab once, though the reply is lost", async ({
  browser,
  request,
}) => {
  // A session docket started, which reported in, was told to land and wrote
  // that it has nothing to hand over.
  const started = await request.post(`${server.url}/api/sessions/start`, {
    headers: { "Docket-Page": "setup", "Docket-Change": "setup:s1" },
    data: { project: "docket", mode: "auto", prompt: "fix the flaky test" },
  });
  expect(started.status(), "POST /api/sessions/start should succeed").toBe(200);
  const { token } = await started.json();
  const linked = await request.post(`${server.url}/api/sessions/${session}/started`, {
    data: { tab: token },
  });
  expect(linked.status(), "POST .../started should succeed").toBe(200);
  const land = await request.post(`${server.url}/api/sessions/${session}/land`, { data: {} });
  expect(land.status(), "POST .../land should succeed").toBe(200);
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
    // So that page.route sees each of the page's requests.
    serviceWorkers: "block",
  });
  const page = await context.newPage();
  const closes: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && new URL(r.url()).pathname.endsWith("/close")) closes.push(r.url());
  });
  // The page's reply that says the session can be closed is held, so that
  // "Close tab" appears while a finger is down.
  let holding = () => {};
  const held = new Promise<void>((done) => (holding = done));
  let release = () => {};
  const released = new Promise<void>((done) => (release = done));
  await page.route(
    (url) => url.pathname === "/api/board",
    async (route) => {
      const reply = await route.fetch();
      if (reply.status() === 200 && (await reply.text()).includes('"closable":true')) {
        holding();
        await released;
      }
      await route.fulfill({ response: reply });
    },
  );
  await page.goto(`${server.url}/work`);
  // The only session, and no process holds it.
  const line = page.locator('[data-piece="work-session"]');
  const close = line.getByRole("button", { name: "Close tab", exact: true });
  const remove = line.getByRole("button", { name: "Remove", exact: true });
  const unsent = line.locator('[data-part="unsent"]');
  await test.step("Close tab drawn under a finger put down on Remove closes nothing, and Remove keeps the focus", async () => {
    await expect(remove).toBeVisible();
    await expect(close).toHaveCount(0);
    await remove.focus();

    const handOvers = join(dirname(server.log), "handovers");
    mkdirSync(handOvers, { recursive: true });
    writeFileSync(join(handOvers, `${session}.md`), "NOTHING TO HAND OVER\nEND OF HANDOVER\n");

    // The server looks for the hand-off every 2 s.
    await held;
    const box = (await remove.boundingBox())!;
    const finger = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
    const cdp = await context.newCDPSession(page);
    // Held about 500 ms a finger is a long press, which gives no click: nothing
    // may be added between down and up that is not needed there.
    await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [finger] });
    release();

    await expect(close).toBeVisible();
    await expect(close).not.toBeFocused();
    await expect(remove).toBeFocused();
    const underFinger = await page.evaluate(
      ({ x, y }) => document.elementFromPoint(x, y)?.getAttribute("data-part"),
      finger,
    );
    expect(underFinger, "Close tab should stand under the finger").toBe("close");

    await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    // Two frames, so that the page has drawn what the tap did.
    await page.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
    );
    await expect(close).toBeVisible();
    await expect(unsent).toHaveCount(0);
    expect(closes, "no close should be sent").toEqual([]);
    expect(
      rexCalls(rexDir).filter((call) => call[0] === "window" && call[1] === "close"),
      "rex should not be asked to close the tab",
    ).toEqual([]);
  });

  await test.step("the buttons are at least 32 px high on a phone, with no sideways scroll", async () => {
    for (const width of [390, 360]) {
      await page.setViewportSize({ width, height: 844 });
      for (const button of [close, remove]) {
        expect((await button.boundingBox())!.height, `at ${width} wide`).toBeGreaterThanOrEqual(32);
      }
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
      expect(overflow, `sideways scroll at ${width} wide`).toBeLessThanOrEqual(0);
    }
  });

  await test.step("Enter on the focused Close tab presses it", async () => {
    // In a page of its own whose close never reaches the server, so that the
    // session is still there to close.
    const keyboard = await browser.newContext({ serviceWorkers: "block" });
    const other = await keyboard.newPage();
    await other.route(`**/api/sessions/${session}/close`, () => {});
    await other.goto(`${server.url}/work`);
    const otherLine = other.locator('[data-piece="work-session"]');
    const otherClose = otherLine.getByRole("button", { name: "Close tab", exact: true });
    // A press elsewhere on the page must not stop the key.
    await otherLine.click({ button: "right", position: { x: 2, y: 2 } });
    await otherClose.focus();

    await other.keyboard.press("Enter");

    await expect(otherClose).toHaveCount(0);
    await expect(otherLine.locator('[data-part="unsent"]')).toHaveText("Not sent yet");
    await keyboard.close();
  });

  await test.step("a close whose reply is lost is marked, sent again and applied once", async () => {
    const changes: string[] = [];
    let look = () => {};
    const looked = new Promise<void>((done) => (look = done));
    let deliver = () => {};
    const delivered = new Promise<void>((done) => (deliver = done));
    await page.route(`**/api/sessions/${session}/close`, async (route) => {
      changes.push(route.request().headers()["docket-change"]);
      if (changes.length === 1) {
        // Held so that the server has not taken it while the line is read.
        await looked;
        await route.fetch();
        await route.abort();
        return;
      }
      await delivered;
      await route.continue();
    });

    await close.click();

    await expect(close).toHaveCount(0);
    await expect(unsent).toHaveText("Not sent yet");

    look();
    await expect.poll(() => changes.length, { message: "the close should be sent again" }).toBe(2);
    await expect(close).toHaveCount(0);
    await expect(unsent).toHaveText("Not sent yet");

    deliver();

    // With its tab closed, nothing keeps the line of a session no process holds.
    await expect(line).toHaveCount(0);
    expect(changes[1], "the resend should carry the same change id").toBe(changes[0]);
    expect(
      rexCalls(rexDir).filter((call) => call[0] === "window" && call[1] === "close"),
      "rex should be asked to close the tab once",
    ).toEqual([["window", "close", "-s", "docket", "window:w1"]]);
    expect(closedInLog(), "one session.closed line").toHaveLength(1);
    expect(closedInLog()[0].data).toMatchObject({ session, window: "window:w1" });
  });

  // A board request may still be waiting in its route.
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await context.close();
});
