// Browser test of getting an open page going again. It alone proves that a page
// brought back in front asks the real server for the board at that moment, that
// the connection line holds Reload on a row of its own at its left end, off
// every Send button, that a press held while the seconds count down still
// reloads, and that the page loaded anew shows the current board, sends the pick
// that waited once and has lost the typed text.
//
// The line's texts, when it has a button and what the page does on each
// message, leaving the page and a press on the line beside Reload among them,
// are elm-test (web/tests).

import { test, expect, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { Server, startServer } from "./server";

let server: Server;

test.use({ timezoneId: "UTC" });

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => {
  server?.stop();
});

const clockStart = new Date("2030-01-01T15:34:00Z");
// The held page time at which the page loads, so its poll timer starts.
const loadedAt = clockStart.getTime() + 1000;

// The page draws on animation frames, which only the held clock gives, so step
// the clock until the assertion holds. The assertion passes notYet as its
// timeout, so that it gives up and lets the clock step.
const notYet = { timeout: 50 };
const afterSteps = (page: Page, millis: number, assertion: () => Promise<void>) =>
  expect(async () => {
    await page.clock.runFor(millis);
    await assertion();
  }).toPass({ intervals: [10], timeout: 10_000 });

// Hides the page behind another app, or brings it back in front.
const setHidden = (page: Page, hidden: boolean) =>
  page.evaluate((hidden) => {
    Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => (hidden ? "hidden" : "visible"),
    });
    document.dispatchEvent(new Event("visibilitychange"));
  }, hidden);

// Reload's place on the line, at this window size.
async function expectReloadOnItsOwnRow(page: Page, width: number) {
  await page.setViewportSize({ width, height: 600 });
  const sends = page.locator('[data-piece="send"] button');
  await expect(sends).toHaveCount(2);
  const place = await page.locator('[data-piece="sync"]').evaluate((line) => {
    const button = line.querySelector("button")!;
    const sentences = document.createRange();
    sentences.setStart(line, 0);
    sentences.setEndBefore(button);
    const box = button.getBoundingClientRect();
    return {
      fromLineLeft: box.left - line.getBoundingClientRect().left,
      top: box.top,
      left: box.left,
      right: box.right,
      sentencesBottom: sentences.getBoundingClientRect().bottom,
    };
  });
  expect(place.fromLineLeft, `Reload should be at the line's left end, ${width} px wide`).toBeLessThanOrEqual(12);
  expect(place.top, `Reload should be under the sentences, ${width} px wide`).toBeGreaterThanOrEqual(
    place.sentencesBottom,
  );
  const sendBoxes = await Promise.all((await sends.all()).map(async (send) => (await send.boundingBox())!));
  expect(
    sendBoxes.filter((send) => send.x < place.right && place.left < send.x + send.width),
    `Reload, at x ${place.left} to ${place.right}, should share no horizontal span with a Send button`,
  ).toEqual([]);
}

test("Reload on the connection line gets an open page going again", async ({ page, request }) => {
  const post = async (session: string, project: string, questions: string[]) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project,
        source: "story-1",
        kind: "story",
        briefing: "the next step",
        asks: questions.map((question) => ({
          question,
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
        })),
      },
    });
    expect(posted.status(), `POST /api/asks for ${questions} should succeed`).toBe(200);
  };
  // c1 to c4; a second project's lane stands beside the first on a wide window.
  await post("s1", "/work/shop", ["Which host?", "Which path?", "Which mode?"]);
  await post("s2", "/work/other", ["Which user?"]);

  let boardRequests = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/board") boardRequests++;
  });
  await page.clock.install({ time: clockStart });
  await page.clock.pauseAt(new Date(loadedAt));
  const loaded = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/board");
  await page.goto(`${server.url}/`);
  await loaded;
  await afterSteps(page, 16, () => expect(page.locator("#card-c4")).toContainText("Which user?", notYet));

  const sync = page.locator('[data-piece="sync"]');
  const reload = sync.getByRole("button", { name: "Reload", exact: true });
  const field = page.locator("#answer-c2");
  const port = page.locator("#card-c5");

  // An ask posted while the page is hidden, for coming back to show.
  await post("s1", "/work/shop", ["Which port?"]);
  const requestsBefore = boardRequests;
  await setHidden(page, true);

  await test.step("coming back asks for the board at once and shows the new ask", async () => {
    await setHidden(page, false);

    await expect
      .poll(() => boardRequests - requestsBefore, {
        message: "GET /api/board requests made on coming back, the page's timers held",
        timeout: 3_000,
      })
      .toBe(1);
    await afterSteps(page, 16, () => expect(port).toContainText("Which port?", notYet));
  });

  // Gone after any load of the page.
  await page.evaluate(() => Object.assign(window, { sameLoad: true }));
  const sameLoad = () => page.evaluate(() => "sameLoad" in window);

  await page.route("**/api/**", (route) => route.abort());
  // c6, which only a page that reaches docket again shows.
  await post("s1", "/work/shop", ["Which colour?"]);
  await port.getByRole("button", { name: "8080 (suggested)" }).click();
  await field.fill("use the old one");
  await field.press("Escape");
  await afterSteps(page, 16, () => expect(field).not.toBeFocused(notYet));

  const lineAt = (seconds: number) =>
    `No connection: 1 change waits to send. Retrying in ${seconds} s. No connection since 15:34: ` +
    "the board may be out of date. Reload (text you have typed but not sent is lost)";
  const untilLineAt = (seconds: number) =>
    afterSteps(page, 250, () => expect(sync).toHaveText(lineAt(seconds), { useInnerText: true, ...notYet }));

  await test.step("the longest line holds Reload on a row of its own, clear of Send", async () => {
    await untilLineAt(4);
    await expect(sync.getByRole("button")).toHaveText(["Reload"]);

    for (const width of [1280, 390]) {
      await expectReloadOnItsOwnRow(page, width);
    }
  });

  await test.step('a press on Reload begun at "Retrying in 4 s." and ended at "Retrying in 3 s." reloads', async () => {
    await untilLineAt(4);
    const box = (await reload.boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await untilLineAt(3);
    expect(await sameLoad(), "the page should not load anew before the release").toBe(true);
    // Docket is reached again; the held clock keeps the old page from sending.
    await page.unroute("**/api/**");
    const reloaded = page.waitForEvent("load", { timeout: 5_000 });

    await page.mouse.up();

    await reloaded;
  });

  await test.step("the page loaded anew shows the current board, sends the pick once and has an empty field", async () => {
    await page.clock.resume();

    await expect(page.locator("#card-c6")).toContainText("Which colour?");
    await expect(port).toHaveAttribute("data-state", "answered, picked");
    await expect(port.locator('[data-part="unsent"]')).toHaveCount(0);
    await expect(sync).toHaveCount(0);
    await expect(field).toHaveValue("");
    const answered = readFileSync(server.log, "utf8")
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line))
      .filter((line) => line.action === "card.answered")
      .map((line) => [line.data.card, line.data.answer]);
    expect(answered, "one card.answered line, for the pick").toEqual([["c5", "8080"]]);
  });
});
