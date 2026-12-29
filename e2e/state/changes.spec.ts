// That a change you make while docket cannot be reached stays yours: marked,
// kept over a reload, sent again and counted once, and the line about it covers
// nothing you read or press. The cases: the Elm and Go tests of state.

import { test, expect, Locator, Page } from "@playwright/test";
import { holdRequest, loseReply, outOfReach } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { bar, frames, reportButton, restingY, stacksLine, syncLine } from "../helpers/screen";
import { session } from "../helpers/session";
import {
  controls,
  notSentLine,
  option,
  pick,
  sendArea,
  sendButtons,
  spinnerIn,
  thread,
  whileOn,
  whilePickAnswered,
  whileSending,
} from "../threads/you";
import { keptChanges } from "./you";

let server: Server;

const why = "It is the simplest.";

// Asks the questions of a session, each with the same options.
const ask = (id: string, questions: string[], options: string[], from?: { source: string; briefing: string }) =>
  session(server.url, id, "/work/shop").asks(
    questions.map((question) => ({ question, options, why })),
    from,
  );

test.beforeEach(async () => {
  server = await startServer();
  await session(server.url, "s1", "/work/shop").asks([
    { question: "Which port?", options: ["8080", "9090"], why },
    { question: "Which title?", options: ["yes", "no"], why },
  ]);
});

test.afterEach(() => {
  server?.stop();
});

// The thread of each answer in docket's log.
const answeredInLog = () => linesInLog(server, "card.answered").map((line) => line.data.card);

test("an answer whose reply is lost is sent again, and counts once", async ({ page }) => {
  const answer = "**/api/threads/c1/answer";
  let attempts = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/threads/c1/answer") attempts += 1;
  });
  // The route set last runs first: the first send loses its reply, and the
  // second is held so that the mark and the line can be read before it lands.
  const release = await holdRequest(page, answer);
  await loseReply(page, answer);
  await page.goto(`${server.url}/`);
  const port = thread(page, "Which port?");
  const unsent = notSentLine(port);
  const sync = syncLine(page);

  await pick(port, "8080 (suggested)");

  await expect(unsent).toHaveText("Not sent yet");
  await expect.poll(() => attempts, { message: "the pick should be sent again" }).toBe(2);
  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(unsent).toHaveText("Not sent yet");
  await expect(sync).toHaveText("Sending 1 change…");

  await release();

  await expect(unsent).toHaveCount(0);
  await expect(sync).toHaveCount(0);
  await expect(whilePickAnswered(port)).toHaveCount(1);
  expect(answeredInLog(), "one card.answered line for c1").toEqual(["c1"]);

  await test.step("Send shows that it is sending, and then that it has", async () => {
    // Held so that docket has not taken it while the thread is read.
    const deliver = await holdRequest(page, "**/api/sessions/s1/send");
    const send = sendArea(page);
    const button = sendButtons(page);

    await button.click();

    await expect(whileSending(send)).toHaveCount(1);
    await expect(button).toBeDisabled();
    await expect(button).toContainText("Sending 1 answer…");
    await expect(spinnerIn(send)).toBeVisible();
    await expect(unsent).toHaveText("Sending");

    await deliver();

    await expect(port).toHaveCount(0);
    await expect(sync).toHaveCount(0);
    await expect(button).toContainText("Send 0 answers");
    expect(
      linesInLog(server, "session.sent").map((line) => line.data.session),
      "one session.sent line for s1",
    ).toEqual(["s1"]);
  });
});

// The names of the elements the sync line's box intersects, of those given: a
// heading or summary by the box of its text, a button by its own.
const coveredByLine = (page: Page, targets: Record<string, Locator>) =>
  Promise.all(
    Object.entries(targets).map(async ([name, target]) => {
      const line = await syncLine(page).elementHandle();
      const covered = await target.evaluate((element, line) => {
        const range = document.createRange();
        range.selectNodeContents(element);
        const own = element.tagName === "BUTTON" ? element : range;
        const targetBox = own.getBoundingClientRect();
        const lineBox = line!.getBoundingClientRect();
        return (
          targetBox.left < lineBox.right &&
          lineBox.left < targetBox.right &&
          targetBox.top < lineBox.bottom &&
          lineBox.top < targetBox.bottom
        );
      }, line);
      return covered ? [name] : [];
    }),
  ).then((names) => names.flat());

// The thread's options, park, answer field and Use: how many there are, and
// those a click at their centre would not hit.
const controlsHit = (asked: Locator) =>
  controls(asked).evaluateAll((found) => {
    const notHit = (found as HTMLElement[]).filter((control) => {
      const box = control.getBoundingClientRect();
      const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return !control.contains(hit);
    });
    return {
      controls: found.length,
      notHit: notHit.map((control) => control.textContent?.trim() || control.tagName.toLowerCase()),
    };
  });

test("an answer that cannot be sent is kept over a reload, and counts once", { tag: "@long" }, async ({
  page,
}) => {
  const reachAgain = await outOfReach(page, "**/api/threads/c1/answer");
  await page.goto(`${server.url}/`);
  const port = thread(page, "Which port?");
  const unsent = notSentLine(port);
  await pick(port, "8080 (suggested)");
  await expect(unsent).toHaveText("Not sent yet");
  // The mark is drawn before the pick is stored.
  await expect
    .poll(async () => (await keptChanges(page)).map((change: { card: string }) => change.card), {
      message: "the pick should be stored before the reload",
    })
    .toEqual(["c1"]);

  await page.reload();

  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(unsent).toHaveText("Not sent yet");
  expect(await keptChanges(page), "the pick is still stored").toHaveLength(1);
  expect(answeredInLog(), "nothing has reached the server").toEqual([]);

  await reachAgain();

  // The wait before the next attempt may have grown to several seconds.
  await expect(unsent).toHaveCount(0, { timeout: 15_000 });
  await expect(whilePickAnswered(port)).toHaveCount(1);
  expect(answeredInLog(), "one card.answered line for c1").toEqual(["c1"]);
  await expect
    .poll(() => keptChanges(page), { message: "the pick should leave storage" })
    .toEqual([]);

  // Only a browser shows what the line covers.
  await test.step("the line at the window's bottom is at its longest: it covers no heading, summary or button", async () => {
    await ask("s2", ["Which name?", "Which colour?", "Which size?"], ["yes", "no"], {
      source: "story-2",
      briefing: "the step after",
    });
    await expect(thread(page, "Which size?")).toBeVisible();
    // The stack the next step answers down.
    await ask("s3", Array.from({ length: 18 }, (_, i) => `Which one, ${i + 1}?`), ["yes", "no"], {
      source: "story-3",
      briefing: "the long stack",
    });
    await expect(thread(page, "Which one, 18?")).toBeVisible();
    await outOfReach(page);
    await pick(thread(page, "Which title?"), "yes (suggested)");
    const sync = syncLine(page);
    await expect(sync).toContainText("waits to send");
    await expect(sync).toContainText("the board may be out of date", { timeout: 10_000 });

    for (const viewport of [
      { width: 390, height: 844 },
      { width: 1280, height: 720 },
    ]) {
      await page.setViewportSize(viewport);
      await page.evaluate(() => window.scrollTo(0, 0));

      expect
        .soft(
          await coveredByLine(page, {
            heading: bar(page).locator("h1"),
            summary: stacksLine(page),
            "Report button": reportButton(page),
          }),
          `covered at the top of the page, ${viewport.width} px wide`,
        )
        .toEqual([]);

      await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));

      expect(
        await page.evaluate(() => window.scrollY),
        `the page should scroll, ${viewport.width} px wide`,
      ).toBeGreaterThan(0);
      expect
        .soft(
          await coveredByLine(page, {
            "last Send button": sendButtons(page).last(),
          }),
          `covered at the end of the page, ${viewport.width} px wide`,
        )
        .toEqual([]);
    }
  });

  await test.step("you are moved to a thread: its options, park, field and Use are clear of the line", async () => {
    // The threads of the long stack by their place in it, from 1.
    const nth = (n: number) => thread(page, `Which one, ${n}?`);
    const yes = (n: number) => option(nth(n), "yes (suggested)");
    const moved: ({ at: string } & Awaited<ReturnType<typeof controlsHit>>)[] = [];
    const lookAt = async (n: number, at: string) => {
      await expect(whileOn(nth(n))).toHaveCount(1);
      // Long enough for the page to draw and to make the scroll a move asks for,
      // and then for a glide under way to end.
      await frames(page, 10);
      await restingY(page, 10);
      moved.push({ at: `Which one, ${n}?, ${at}`, ...(await controlsHit(nth(n))) });
    };
    await yes(1).click();
    await expect(whileOn(nth(2))).toHaveCount(1);

    for (const { width, height, first } of [
      { width: 390, height: 844, first: 2 },
      { width: 1280, height: 720, first: 10 },
    ]) {
      await page.setViewportSize({ width, height });
      for (let n = first; n < first + 4; n++) {
        await yes(n).click();
        await lookAt(n + 1, `down by mouse, ${width} px wide`);
      }
      for (let n = first + 4; n < first + 8; n++) {
        await page.keyboard.press("a");
        await lookAt(n + 1, `down by key, ${width} px wide`);
      }
      expect(
        await page.evaluate(() => window.scrollY),
        `the page should have scrolled, ${width} px wide`,
      ).toBeGreaterThan(0);

      // The thread above ends near the window's bottom, so moving up to it, which
      // draws its controls, has to scroll.
      const above = first + 7;
      await nth(above).evaluate((element) =>
        window.scrollBy(0, element.getBoundingClientRect().bottom - (window.innerHeight - 10)),
      );
      await page.keyboard.press("k");
      await lookAt(above, `up by key, ${width} px wide`);
    }

    expect(
      moved.filter(({ controls, notHit }) => controls !== 5 || notHit.length > 0),
      "threads with a control a click at its centre would not hit",
    ).toEqual([]);
  });
});
