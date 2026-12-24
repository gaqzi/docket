// The browser test of "Close tab", on a docket with a stand-in rex (-rex) and a
// project folder of its own (-workspace): a session docket started, landed with
// nothing to hand over, is closed from its stack. It alone proves a close end to
// end: that the press takes the button away and marks the stack before docket
// answers, that a close whose reply is lost reaches the real server again under
// its change id, so that rex is asked once and one line is logged, and that on a
// phone the button is as tall as the page's other buttons, which only a browser
// lays out. The stand-in's recorded arguments are all the test sees of rex: no
// test runs rex or claude.
//
// Who is offered the button, the refusals on the stack, the waits, a reload and
// focus are elm-test (web/tests/CloseTest.elm); the server's refusals, rex's
// failures, the log line and a resend's reply are go tests (internal/server).

import { test, expect } from "@playwright/test";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { Server, startServer } from "./server";

const session = "s-claude-1";

let tmp: string;
let rexDir: string;
let server: Server;

// The arguments of each call of the stand-in rex, which records them in its
// own directory.
const rexCalls = (): string[][] => {
  const calls = join(rexDir, "calls");
  return existsSync(calls)
    ? readFileSync(calls, "utf8")
        .split("\x1e")
        .filter((call) => call !== "")
        .map((call) => call.split("\x1f").slice(0, -1))
    : [];
};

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
  // Through a symlink, as start-session.spec.ts runs the stand-in.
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

test("Close tab on a landed session closes its tab once, though the reply is lost", async ({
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
  const handOvers = join(dirname(server.log), "handovers");
  mkdirSync(handOvers, { recursive: true });
  writeFileSync(join(handOvers, `${session}.md`), "NOTHING TO HAND OVER\nEND OF HANDOVER\n");

  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
  });
  const page = await context.newPage();
  await page.goto(`${server.url}/`);
  const stack = page.locator('[data-piece="stack"]', { hasText: session });
  const close = stack.getByRole("button", { name: "Close tab", exact: true });
  const unsent = stack.locator('[data-part="unsent"]');
  // The server looks for the hand-off every 2 s.
  await expect(close).toBeVisible({ timeout: 10_000 });

  await test.step("the button is as tall as the page's other buttons on a phone", async () => {
    const heights = await page
      .locator("button:visible")
      .evaluateAll((all) =>
        all.map((b) => ({ name: b.textContent, height: b.getBoundingClientRect().height })),
      );
    const others = heights.filter((b) => b.name !== "Close tab").map((b) => b.height);
    expect(others.length, "the page should have other buttons").toBeGreaterThan(0);
    expect((await close.boundingBox())!.height).toBeGreaterThanOrEqual(Math.max(...others));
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
        // Held so that the server has not taken it while the stack is read.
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

    await expect(unsent).toHaveCount(0);
    await expect(close).toHaveCount(0);
    await expect(stack.locator('[data-part="refused"]')).toHaveCount(0);
    expect(changes[1], "the resend should carry the same change id").toBe(changes[0]);
    expect(
      rexCalls().filter((call) => call[0] === "window" && call[1] === "close"),
      "rex should be asked to close the tab once",
    ).toEqual([["window", "close", "-s", "docket", "window:w1"]]);
    expect(closedInLog(), "one session.closed line").toHaveLength(1);
    expect(closedInLog()[0].data).toMatchObject({ session, window: "window:w1" });
  });

  await context.close();
});
