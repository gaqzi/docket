// Where the page stops when you go on to a thread or open a detail in one:
// wholly in view or from its start, by a glide or straight, and not moved by closing.
// The cases: the Elm and Go tests of threads.

import { test, expect, Locator, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { barBottom, frames, restingY, ROOM_KEPT, whollyInView } from "../helpers/screen";
import { Ask, session } from "../helpers/session";
import {
  answeredLabel, detailTitled, detailToggle, optionDetails, options, recordScrollTo, Seen, thread, whileOn,
} from "./you";

let server: Server;
const servers: Server[] = [];

test.use({ viewport: { width: 1280, height: 800 } });

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// A server with the asks of one session, each with the first of its options
// suggested.
async function startWithAsks(asks: (Ask & { options: string[]; why: string })[]) {
  server = await startServer();
  servers.push(server);
  await session(server.url, "s1", "/work/shop").asks(asks);
}

const simplest = "It is the simplest.";
// Fills more than the window's height.
const long = "MMMMMMM ".repeat(500);

// A server with three threads, whose explanations are short unless given.
const startWithThree = (why: { port?: string; host?: string; user?: string } = {}) =>
  startWithAsks([
    { question: "Which port?", options: ["8080", "9090"], why: why.port ?? simplest },
    { question: "Which host?", options: ["localhost", "0.0.0.0"], why: why.host ?? simplest },
    { question: "Which user?", options: ["root", "docket"], why: why.user ?? simplest },
  ]);

// One list item per line, so the body is that many lines on the page.
const body = (first: string, lines: number) =>
  [first, ...Array.from({ length: lines - 1 }, (_, i) => `line ${i + 2}`)]
    .map((line) => `- ${line}`)
    .join("\n");

// A server with five threads, the second with two details of that many lines,
// one of them an option's. The threads around it are long, so the page has room
// to scroll above and below it, and closing a detail never leaves the page too
// short to stay where it is.
const startWithDetails = ({ lines = 20, why = simplest } = {}) =>
  startWithAsks([
    { question: "Which port?", options: ["8080", "9090"], why: long },
    {
      question: "Which host?",
      options: ["localhost", "0.0.0.0"],
      why,
      details: [
        { title: "Working", body: body("Case: keep the guard", lines) },
        { title: "Why localhost", body: body("Only this machine", lines), option: "localhost" },
      ],
    },
    { question: "Which user?", options: ["root", "docket"], why: long },
    { question: "Which shell?", options: ["sh", "fish"], why: long },
    { question: "Which editor?", options: ["vi", "ed"], why: long },
  ]);

async function open(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Which user?")).toHaveCount(1);
}

const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

const edges = (target: Locator) =>
  target.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return { top: r.top, bottom: r.bottom, height: r.height, window: window.innerHeight };
  });

// The browser scrolls by whole pixels, so the thread is put on one: a scroll to
// a top between two can leave a fraction of it above the window.
const putOnWholePixel = (target: Locator) =>
  target.evaluate((el) => {
    const top = el.getBoundingClientRect().top + window.scrollY;
    // Added to the padding the page has, which keeps room for the top bar.
    const padding = parseFloat(getComputedStyle(document.body).paddingTop);
    document.body.style.paddingTop = `${padding + Math.ceil(top) - top}px`;
  });

// What recordScrollTo has kept.
const seenScrolls = (page: Page): Promise<Seen[]> =>
  page.evaluate(() => (window as unknown as { seen: Seen[] }).seen);

const between = (seen: Seen[], from: number, to: number) =>
  seen.filter((s) => s.y > Math.min(from, to) && s.y < Math.max(from, to));

// Waits for the first scroll after recordScrollTo and fails unless the page was
// then still on its way to the thread.
async function expectGliding(page: Page) {
  await page.waitForFunction(
    () => (window as unknown as { seen: Seen[] }).seen.length > 0,
  );
  expect(
    (await seenScrolls(page))[0].short,
    "the page should be seen short of the thread's place, still gliding",
  ).toBe(true);
}

async function goToFirst(page: Page) {
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(thread(page, "Which port?"))).toHaveCount(1);
  await restingY(page, 10);
}

async function putHostBelowTheWindow(page: Page) {
  const host = thread(page, "Which host?");
  await host.evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().bottom - (window.innerHeight + 300)));
  const e = await edges(host);
  expect(
    e.bottom - e.window,
    "the next thread's bottom edge should start 300 px below the window's bottom",
  ).toBeCloseTo(300, 0);
  await restingY(page, 10);
}

// Waits until the page has the reply to a poll it makes from now on.
async function nextPoll(page: Page) {
  const asking = page.waitForRequest((r) => r.url().includes("/api/snapshot"));
  await page.clock.fastForward(1500);
  const asked = await asking;
  await asked.response();
  await frames(page, 6);
}

// How a glide is interrupted is not tested in the browser (decision dk-gzc), but
// for a switch to another section during one, which is a step of
// e2e/page/sections.spec.ts.
test("the thread you go on to ends in view", { tag: "@long" }, async ({ page }) => {
  // From here on the page's clock can skip to its next poll.
  await page.clock.install();
  const port = thread(page, "Which port?");
  const host = thread(page, "Which host?");

  await test.step("you answer, and a next thread taller than the window shows its top", async () => {
    await startWithThree({ host: long });
    await open(page);
    expect((await edges(host)).bottom - (await edges(host)).top).toBeGreaterThan(800);
    await page.keyboard.press("j");
    await page.keyboard.press("j");
    await expect(whileOn(port)).toHaveCount(1);

    await page.keyboard.press("a");

    await expect(whileOn(host)).toHaveCount(1);
    await expect
      .poll(async () => (await edges(host)).top - (await barBottom(page)), {
        message: "the next thread's top edge should be at the bar's bottom",
      })
      .toBeCloseTo(0, 0);
  });

  await test.step("you answer in a window 800 px wide, and the glide ends with the next thread's top below the taller bar", async () => {
    const wide = await barBottom(page);
    await page.setViewportSize({ width: 800, height: 800 });
    await startWithThree({ port: long, host: long });
    await open(page);
    expect(await barBottom(page), "the bar should be taller than at 1280 px").toBeGreaterThan(wide);
    await goToFirst(page);
    const from = await recordScrollTo(host, ROOM_KEPT);

    await page.keyboard.press("a");

    await expect(whileOn(host)).toHaveCount(1);
    await expect
      .poll(async () => (await edges(host)).top - (await barBottom(page)), {
        message: "the next thread's top edge should be at the bar's bottom",
      })
      .toBeCloseTo(0, 0);
    const to = await restingY(page);
    expect((await edges(host)).top - (await barBottom(page)), "it should stay there").toBeCloseTo(0, 0);
    expect(between(await seenScrolls(page), from, to), "the page should have glided").not.toEqual([]);
    await page.setViewportSize({ width: 1280, height: 800 });
  });

  await test.step("you answer, and a next thread already wholly in view does not move the page", async () => {
    await startWithThree({ user: long });
    await open(page);
    const bottom = await barBottom(page);
    // Onto the briefing first, so that the next j still has the thread to scroll to.
    await page.keyboard.press("j");
    await restingY(page, 10);
    await host.evaluate((el, bottom) => window.scrollBy(0, el.getBoundingClientRect().top - bottom - 20), bottom);
    await page.keyboard.press("j");
    await expect(whileOn(port)).toHaveCount(1);
    await expect
      .poll(async () => (await edges(port)).top - bottom, {
        message: "j's own scroll should bring the first thread under the bar before a is pressed",
      })
      .toBeCloseTo(0, 0);
    const e = await edges(host);
    expect(await scrollY(page), "the page should start scrolled").toBeGreaterThan(0);
    expect(e.top, "the next thread should start under the bar").toBeGreaterThanOrEqual(bottom);
    expect(e.bottom, "the next thread should start inside the window").toBeLessThanOrEqual(e.window);
    const before = await scrollY(page);
    const taken = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.ok(),
    );

    await page.keyboard.press("a");

    await expect(whileOn(host)).toHaveCount(1);
    await expect(answeredLabel(port)).toHaveText("Answered");
    await taken;
    // The poll showing the answer scrolls once more.
    await nextPoll(page);
    expect(await restingY(page), "the scroll position should be unchanged").toBe(
      before,
    );
  });

  // A click on an option, park and a typed answer move on as a does, so they are
  // not repeated.
  await test.step("you answer with a, and the page glides to the next thread", async () => {
    await startWithThree({ port: long });
    await open(page);
    await goToFirst(page);
    await putHostBelowTheWindow(page);
    const from = await recordScrollTo(host, ROOM_KEPT);

    await page.keyboard.press("a");

    await expectGliding(page);
    expect(
      (await seenScrolls(page))[0].on,
      "you should be on the next thread before the page has stopped",
    ).toBe(true);
    await expect.poll(() => whollyInView(host)).toBe(true);
    const to = await restingY(page);
    expect(between(await seenScrolls(page), from, to)).not.toEqual([]);
  });

  await test.step("you take your answer back, and the page glides to the thread that is open again", async () => {
    await startWithThree({ user: long });
    await open(page);
    await putOnWholePixel(port);
    await goToFirst(page);
    const taken = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.ok(),
    );
    await page.keyboard.press("a");
    await taken;
    // The poll showing the answer scrolls to the next thread once more.
    await nextPoll(page);
    await restingY(page, 10);
    await port.evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().bottom + 20));
    expect(
      (await edges(port)).bottom,
      "the first thread should start wholly above the window",
    ).toBeLessThan(0);
    await restingY(page, 10);
    const from = await recordScrollTo(port, ROOM_KEPT);

    await page.keyboard.press("u");

    await expect(whileOn(port)).toHaveCount(1);
    await expect.poll(() => whollyInView(port)).toBe(true);
    const to = await restingY(page);
    // A plain jump can record one position between, as scroll anchoring moves
    // the page; a glide records many.
    const passed = between(await seenScrolls(page), from, to).map((s) => s.y);
    expect(new Set(passed).size, `positions passed: ${passed}`).toBeGreaterThan(1);
  });

  // k, h and l move as j does, so they are not repeated.
  await test.step("you go to the next thread with j, and the page goes straight there", async () => {
    await startWithThree({ port: long });
    await open(page);
    await goToFirst(page);
    expect(
      (await edges(host)).top,
      "the next thread should start wholly outside the window",
    ).toBeGreaterThan(800);
    const from = await recordScrollTo(host, ROOM_KEPT);

    await page.keyboard.press("j");

    await expect(whileOn(host)).toHaveCount(1);
    await expect.poll(() => whollyInView(host)).toBe(true);
    const to = await restingY(page);
    expect(between(await seenScrolls(page), from, to)).toEqual([]);
  });

  await test.step("you ask for reduced motion, and the page does not glide", async () => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await startWithThree({ port: long });
    await open(page);
    await goToFirst(page);
    await putHostBelowTheWindow(page);
    const from = await recordScrollTo(host, ROOM_KEPT);

    await page.keyboard.press("a");

    await expect(whileOn(host)).toHaveCount(1);
    await expect.poll(() => whollyInView(host)).toBe(true);
    const to = await restingY(page);
    expect(between(await seenScrolls(page), from, to)).toEqual([]);
  });
});

// Opens the page with details, and goes to the second thread.
async function openOnHost(page: Page) {
  await open(page);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(thread(page, "Which port?"))).toHaveCount(1);
  await page.keyboard.press("j");
  const host = thread(page, "Which host?");
  await expect(whileOn(host)).toHaveCount(1);
  // The jump is made some frames after you are drawn as on the thread. A thread
  // too tall for the window is shown from its top, under the bar.
  const under = await barBottom(page);
  await expect
    .poll(
      async () => {
        const e = await edges(host);
        return e.top >= 0 && (e.bottom <= e.window || Math.abs(e.top - under) < 1);
      },
      { message: "j's scroll should have brought the thread into view" },
    )
    .toBe(true);
  await settled(page);
}

async function settled(page: Page) {
  await expect
    .poll(
      async () => {
        const first = await scrollY(page);
        await frames(page, 2);
        return first === (await scrollY(page));
      },
      { message: "the page's scroll should settle" },
    )
    .toBe(true);
}

async function opensIntoView(
  page: Page,
  act: () => Promise<void>,
  shown: string,
) {
  const host = thread(page, "Which host?");
  await host.evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().bottom - (window.innerHeight - 10)));
  const before = await edges(host);
  // Within a pixel: a browser scrolls by whole pixels and edges are fractions.
  expect(
    Math.abs(before.window - before.bottom - 10),
    "the thread's bottom should start 10 px above the window's bottom",
  ).toBeLessThan(1);

  await act();

  // An option's text is also in its closed detail, so only what shows counts.
  await expect(
    host.getByText(shown, { exact: true }).locator("visible=true"),
  ).toBeVisible();
  expect(
    (await edges(host)).height - before.height,
    "the thread must grow by more than 10 px, to push its bottom out of the window",
  ).toBeGreaterThan(10);
  await expect
    .poll(() => whollyInView(host), { message: "the thread should be wholly inside the window, under the bar" })
    .toBe(true);
}

// The second thread is taller than the reading space, between the bar and the
// room kept at the window's bottom, and so is each of its details. The page is
// placed with `at` 10 px above the reading space's end before `act`.
async function opensFromItsStart(
  page: Page,
  { at, act, opened, shown }: {
    at: Locator;
    act: () => Promise<void>;
    opened: Locator;
    shown: string;
  },
) {
  const top = await barBottom(page);
  const end = 800 - ROOM_KEPT;
  expect(
    (await edges(thread(page, "Which host?"))).height,
    "the thread should be taller than the reading space",
  ).toBeGreaterThan(end - top);
  await at.evaluate(
    (el, end) => window.scrollBy(0, el.getBoundingClientRect().bottom - (end - 10)),
    end,
  );
  const placed = (await at.boundingBox())!;
  expect(
    Math.abs(end - (placed.y + placed.height) - 10),
    "what opens the detail should start 10 px above the reading space's end",
  ).toBeLessThan(1);

  await act();

  const line = opened.getByText(shown, { exact: true });
  await expect(line).toBeVisible();
  expect(
    (await opened.boundingBox())!.height,
    "the detail should be too long for the reading space",
  ).toBeGreaterThan(end - top);
  // Within a pixel: a browser scrolls by whole pixels and edges are fractions.
  await expect
    .poll(async () => Math.abs((await opened.boundingBox())!.y - top), {
      message: "the detail's top should be at the top of the reading space",
    })
    .toBeLessThan(1);
  const box = (await line.boundingBox())!;
  expect(box.y, `"${shown}" should be under the bar`).toBeGreaterThanOrEqual(top);
  expect(
    box.y + box.height,
    `"${shown}" should be above the room kept at the bottom`,
  ).toBeLessThanOrEqual(end);
}

test("what you open in a thread comes into view, and closing it moves nothing", async ({ page }) => {
  const host = thread(page, "Which host?");
  const working = detailTitled(host, "Working");
  const title = detailToggle(working);

  await test.step("you click the title Working, and the thread comes into view", async () => {
    await startWithDetails();
    await openOnHost(page);
    await opensIntoView(page, () => title.click(), "Case: keep the guard");
  });

  await test.step("you press Shift+D, and the thread comes into view", async () => {
    // Shift+D opens both details, and with 20 lines each the thread would be
    // taller than the window.
    await startWithDetails({ lines: 10 });
    await openOnHost(page);
    await opensIntoView(page, () => page.keyboard.press("Shift+D"), "Case: keep the guard");
  });

  await test.step("you press Shift+A, and the thread comes into view", async () => {
    // As for Shift+D, the thread stays shorter than the window.
    await startWithDetails({ lines: 10 });
    await openOnHost(page);
    await opensIntoView(page, () => page.keyboard.press("Shift+A"), "Only this machine");
  });

  await test.step("you close a detail, and the page does not move", async () => {
    await startWithDetails();
    await openOnHost(page);
    // Opened near the bar, the thread stays wholly in view, so no scroll of the
    // opening can arrive after the page is placed below.
    const bottom = await barBottom(page);
    await host.evaluate((el, bottom) => window.scrollBy(0, el.getBoundingClientRect().top - bottom - 20), bottom);
    await title.click();
    await expect(working).toHaveJSProperty("open", true);
    await frames(page, 2);
    await settled(page);
    // The title a little under the bar, so that the thread's top is behind it.
    await title.evaluate((el, bottom) => window.scrollBy(0, el.getBoundingClientRect().top - bottom - 30), bottom);
    expect((await edges(host)).top, "the thread should start out of view").toBeLessThan(bottom);
    const placed = await title.boundingBox();
    expect(
      placed!.y,
      "the title should be under the bar, so the click does not scroll",
    ).toBeGreaterThanOrEqual(bottom);
    expect(placed!.y + placed!.height).toBeLessThanOrEqual(800);
    const before = await scrollY(page);

    await title.click();

    await expect(working).toHaveJSProperty("open", false);
    await frames(page, 2);
    await settled(page);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollHeight - window.innerHeight,
      ),
      "the page should still be long enough to stay where it was",
    ).toBeGreaterThan(before);
    expect(await scrollY(page), "the scroll position should be unchanged").toBe(
      before,
    );
  });

  const tall = { lines: 80, why: long };

  await test.step("you click the title of a detail too long, and it shows from its start", async () => {
    await startWithDetails(tall);
    await openOnHost(page);
    let from = 0;
    await opensFromItsStart(page, {
      at: title,
      act: async () => {
        // The placing's own scroll event is over before the recording starts.
        await restingY(page, 10);
        from = await recordScrollTo(host, ROOM_KEPT);
        await title.click();
      },
      opened: working,
      shown: "Case: keep the guard",
    });
    const to = await restingY(page);
    // One jump: a plain one can record one position between, as scroll
    // anchoring moves the page; a glide records many.
    const passed = between(await seenScrolls(page), from, to).map((s) => s.y);
    expect(
      new Set(passed).size,
      `positions passed from ${from} to ${to}: ${passed}`,
    ).toBeLessThanOrEqual(1);
  });

  await test.step("you press Shift+D on a detail too long, and it shows from its start", async () => {
    await startWithDetails(tall);
    await openOnHost(page);
    await opensFromItsStart(page, {
      at: title,
      act: () => page.keyboard.press("Shift+D"),
      opened: working,
      shown: "Case: keep the guard",
    });
  });

  await test.step("you press Shift+A on an option's details too long, and they show from their start", async () => {
    await startWithDetails(tall);
    await openOnHost(page);
    await opensFromItsStart(page, {
      at: options(host).filter({ hasText: "localhost" }),
      act: () => page.keyboard.press("Shift+A"),
      opened: optionDetails(host),
      shown: "Only this machine",
    });
  });
});
