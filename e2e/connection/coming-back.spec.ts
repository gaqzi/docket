// That a page brought back in front, and Reload on the connection line, get an
// open page going again. The cases: the Elm and Go tests of connection.

import { test, expect, type Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { drawn, notYet, setHidden, syncLine } from "../helpers/screen";
import { session } from "../helpers/session";
import { fields, notSentLine, pick, sendButtons, thread, whilePickAnswered } from "../threads/you";
import { answeredInLog } from "./you";

let server: Server;

test.use({ timezoneId: "UTC" });

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => {
  server?.stop();
});

// The connection line quotes this time; a start at 00:00 would hide a clock that
// is never read.
const afternoonStart = new Date("2030-01-01T15:34:00Z");
// The held page time at which the page loads, so its poll timer starts.
const afternoonLoadedAt = afternoonStart.getTime() + 1000;

// The countdown crosses whole seconds, which the 16 ms steps of drawn would take
// far longer than this loop's 10 s to reach, so it steps 250 ms and tries again
// at once. The assertion passes notThisStep as its timeout, so that it gives up
// and lets the clock step.
const notThisStep = { timeout: 50 };
const afterQuarterSecondSteps = (page: Page, assertion: () => Promise<void>) =>
  expect(async () => {
    await page.clock.runFor(250);
    await assertion();
  }).toPass({ intervals: [10], timeout: 10_000 });

// Reload's place on the line, at this window size.
async function expectReloadOnItsOwnRow(page: Page, width: number) {
  await page.setViewportSize({ width, height: 600 });
  const sends = sendButtons(page);
  await expect(sends).toHaveCount(2);
  const place = await syncLine(page).evaluate((line) => {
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

test("you get an open page going again", async ({ page }) => {
  const post = (id: string, project: string, questions: string[]) =>
    session(server.url, id, project).asks(
      questions.map((question) => ({ question, options: ["8080", "9090"], why: "It is the simplest." })),
    );
  // A second project stands beside the first on a wide window.
  await post("s1", "/work/shop", ["Which host?", "Which path?", "Which mode?"]);
  await post("s2", "/work/other", ["Which user?"]);

  let boardRequests = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/snapshot") boardRequests++;
  });
  await page.clock.install({ time: afternoonStart });
  await page.clock.pauseAt(new Date(afternoonLoadedAt));
  const loaded = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/snapshot");
  await page.goto(`${server.url}/`);
  await loaded;
  await drawn(page, () => expect(thread(page, "Which user?")).toContainText("Which user?", notYet));

  const sync = syncLine(page);
  const reload = sync.getByRole("button", { name: "Reload", exact: true });
  const field = fields(thread(page, "Which path?"));
  const port = thread(page, "Which port?");

  // An ask posted while the page is hidden, for coming back to show.
  await post("s1", "/work/shop", ["Which port?"]);
  const requestsBefore = boardRequests;
  await setHidden(page, true);

  await test.step("you come back to the page: it asks docket at once, and you see the new ask", async () => {
    await setHidden(page, false);

    await expect
      .poll(() => boardRequests - requestsBefore, {
        message: "GET /api/snapshot requests made on coming back, the page's timers held",
        timeout: 3_000,
      })
      .toBe(1);
    await drawn(page, () => expect(port).toContainText("Which port?", notYet));
  });

  // Gone after any load of the page.
  await page.evaluate(() => Object.assign(window, { sameLoad: true }));
  const sameLoad = () => page.evaluate(() => "sameLoad" in window);

  await page.route("**/api/**", (route) => route.abort());
  // An ask that only a page that reaches docket again shows.
  await post("s1", "/work/shop", ["Which colour?"]);
  await pick(port, "8080 (suggested)");
  await field.fill("use the old one");
  await field.press("Escape");
  await drawn(page, () => expect(field).not.toBeFocused(notYet));

  const lineAt = (seconds: number) =>
    `No connection: 1 change waits to send. Retrying in ${seconds} s. No connection since 15:34: ` +
    "the board may be out of date. Reload (text you have typed but not sent is lost)";
  const untilLineAt = (seconds: number) =>
    afterQuarterSecondSteps(page, () =>
      expect(sync).toHaveText(lineAt(seconds), { useInnerText: true, ...notThisStep }),
    );

  await test.step("the connection line is at its longest: Reload has a row of its own, clear of Send", async () => {
    await untilLineAt(4);
    await expect(sync.getByRole("button")).toHaveText(["Reload"]);

    for (const width of [1280, 390]) {
      await expectReloadOnItsOwnRow(page, width);
    }
  });

  await test.step('you press Reload at "Retrying in 4 s." and let go at "Retrying in 3 s.": the page loads anew', async () => {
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

  await test.step("the page loads anew: you see the newest asks, your pick is sent once and the field is empty", async () => {
    await page.clock.resume();

    await expect(thread(page, "Which colour?")).toContainText("Which colour?");
    await expect(whilePickAnswered(port)).toHaveCount(1);
    await expect(notSentLine(port)).toHaveCount(0);
    await expect(sync).toHaveCount(0);
    await expect(field).toHaveValue("");
    expect(answeredInLog(server), "one card.answered line, for the pick").toEqual([["c5", "8080"]]);
  });
});
