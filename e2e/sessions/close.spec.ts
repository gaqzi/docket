// That you close a landed session's Rex tab from its Work line once, and that
// "Close tab" drawn where "Remove" was acts only on a press that began on it,
// while "Remove" keeps your focus.
// The cases: the Elm and Go tests of sessions.

import { test, expect } from "@playwright/test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { holdRequest } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { rexCalls, rexStandIn } from "../helpers/rex";
import { frames, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";
import { projectsInWork, sessionsIn } from "../work/you";
import { notSent } from "./you";

const id = "s-claude-1";

let tmp: string;
let rexDir: string;
let server: Server;

const closedInLog = () => linesInLog(server, "session.closed");

test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-close-"));
  const workspace = join(tmp, "workspace");
  mkdirSync(join(workspace, "docket"), { recursive: true });
  // What the stand-in rex records is all the test sees of rex: no test runs rex
  // or claude.
  rexDir = join(tmp, "rex");
  const rex = rexStandIn(rexDir);
  server = await startServer(["-rex", rex, "-workspace", workspace]);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

test("you close a landed session's tab, once", async ({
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
  const { token: tabLabel } = await started.json();
  await session(server.url, id, join(tmp, "workspace", "docket")).reportsIn(tabLabel);
  const land = await request.post(`${server.url}/api/sessions/${id}/land`, { data: {} });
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
    (url) => url.pathname === "/api/snapshot",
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
  const line = sessionsIn(projectsInWork(page));
  const close = line.getByRole("button", { name: "Close tab", exact: true });
  const remove = line.getByRole("button", { name: "Remove", exact: true });
  const unsent = notSent(line);
  await test.step("you put a finger down on Remove, Close tab is drawn under it, and lifting it closes nothing", async () => {
    await expect(remove).toBeVisible();
    await expect(close).toHaveCount(0);
    await remove.focus();

    const handOvers = join(dirname(server.log), "handovers");
    mkdirSync(handOvers, { recursive: true });
    writeFileSync(join(handOvers, `${id}.md`), "NOTHING TO HAND OVER\nEND OF HANDOVER\n");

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
      ({ x, y }) => document.elementFromPoint(x, y)?.textContent,
      finger,
    );
    expect(underFinger, "Close tab should stand under the finger").toBe("Close tab");

    await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    // Two frames, so that the page has drawn what the tap did.
    await frames(page, 2);
    await expect(close).toBeVisible();
    await expect(unsent).toHaveCount(0);
    expect(closes, "no close should be sent").toEqual([]);
    expect(
      rexCalls(rexDir).filter((call) => call[0] === "window" && call[1] === "close"),
      "rex should not be asked to close the tab",
    ).toEqual([]);
  });

  await test.step("on a phone you get buttons at least 32 px high, with no sideways scroll", async () => {
    for (const width of [390, 360]) {
      await page.setViewportSize({ width, height: 844 });
      for (const button of [close, remove]) {
        expect((await button.boundingBox())!.height, `at ${width} wide`).toBeGreaterThanOrEqual(32);
      }
      expect(await sidewaysBy(page), `sideways scroll at ${width} wide`).toBeLessThanOrEqual(0);
    }
  });

  await test.step("you press Enter on the focused Close tab, and it is pressed", async () => {
    // In a page of its own whose close never reaches the server, so that the
    // session is still there to close.
    const keyboard = await browser.newContext({ serviceWorkers: "block" });
    const other = await keyboard.newPage();
    await other.route(`**/api/sessions/${id}/close`, () => {});
    await other.goto(`${server.url}/work`);
    const otherLine = sessionsIn(projectsInWork(other));
    const otherClose = otherLine.getByRole("button", { name: "Close tab", exact: true });
    // A press elsewhere on the page must not stop the key.
    await otherLine.click({ button: "right", position: { x: 2, y: 2 } });
    await otherClose.focus();

    await other.keyboard.press("Enter");

    await expect(otherClose).toHaveCount(0);
    await expect(notSent(otherLine)).toHaveText("Not sent yet");
    await keyboard.close();
  });

  await test.step("Close tab takes the button away before docket has it", async () => {
    // Held so that docket has not taken it while the line is read.
    const deliver = await holdRequest(page, `**/api/sessions/${id}/close`);

    await close.click();

    await expect(close).toHaveCount(0);
    await expect(unsent).toHaveText("Not sent yet");
    expect(closedInLog(), "docket should not have the close yet").toEqual([]);

    await deliver();

    // With its tab closed, nothing keeps the line of a session no process holds.
    await expect(line).toHaveCount(0);
    expect(
      rexCalls(rexDir).filter((call) => call[0] === "window" && call[1] === "close"),
      "rex should be asked to close the tab once",
    ).toEqual([["window", "close", "-s", "docket", "window:w1"]]);
    expect(closedInLog(), "one session.closed line").toHaveLength(1);
    expect(closedInLog()[0].data).toMatchObject({ session: id, window: "window:w1" });
  });

  // A request for /api/snapshot may still be waiting in its route.
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await context.close();
});
