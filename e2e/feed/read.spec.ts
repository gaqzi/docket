// The browser test of reading the feed (dk-gzc). It alone proves the wiring
// from POST /api/feed, through the page's own poll, to the count on the Feed
// tab of an open page and the entry on that tab with its markdown drawn, and
// from a press on "Mark read", through the page's queue, to one feed.read line
// in the log: that the entry goes before docket has the press, that a press
// whose reply is lost lands once, and that the entry stays gone after a reload.
// It alone proves the layout: at 390 and 360 pixels wide the tabs and an entry
// with a long word are whole, "Mark read" is at least 32 pixels high and the
// page does not scroll sideways.
// It alone proves where the page stands: an entry read elsewhere and a new one
// move neither the entry being read nor the cursor in a text box, also with the
// browser's scroll anchoring off, as in a browser without it; and after "Mark
// read" on an entry taller than the window the next one's start is on screen.
// Also that a scroll the owner makes while the page draws a new entry, or one
// gone, is kept, and that the entry being read stays put when the list changes
// twice before the page draws.
//
// The tab's count, order, texts, dates, links, refusals and unsent presses are
// elm-test (web/tests); what docket takes, refuses, logs and keeps over a
// restart and a new log file is go test; the tool is mod-test (mod/hooks). The
// tab's address, with Back and a reload, is e2e/page/sections.spec.ts.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { Server, startServer } from "../helpers/docket";
import { setHidden } from "../helpers/visibility";

let server: Server;

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => {
  server?.stop();
});

// Puts an entry on the feed as the mod does, and returns docket's answer.
const post = async (
  request: APIRequestContext,
  change: string,
  title: string,
  text: string,
) => {
  const posted = await request.post(`${server.url}/api/feed`, {
    headers: { "Docket-Change": change },
    data: { session: "s1", project: "/w/shop", title, text },
  });
  expect(posted.status(), "POST /api/feed should succeed").toBe(200);
  return posted.json();
};

// The data of each feed.read line in the server's log.
const readInLog = () =>
  readFileSync(server.log, "utf8")
    .split("\n")
    .filter((line) => line !== "")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "feed.read")
    .map((line) => line.data);

const landed = "Landed shop-12 on main";
// A title and a text with a word wider than a phone.
const longTitle = `Landed ${"M".repeat(120)}`;
const longText = `See ${"M".repeat(300)}`;

// An entry's text of 100 lines, taller than the window.
const tallText = Array.from({ length: 100 }, (_, i) => `- line ${i + 1}`).join("\n");

// Marks an entry read as another page of docket does.
const readElsewhere = async (request: APIRequestContext, id: string) => {
  const read = await request.post(`${server.url}/api/feed/${id}/read`, {
    headers: { "Docket-Page": "other", "Docket-Change": `other:${id}` },
  });
  expect(read.status(), `POST /api/feed/${id}/read should succeed`).toBe(200);
};

// Turns the browser's scroll anchoring off, as in a browser that has none.
const noAnchoring = (page: Page) =>
  page.addStyleTag({ content: "* { overflow-anchor: none !important }" });

// Scrolls down 100 pixels, once, as the owner does in the frame in which the
// page next draws a change to the feed's entries: after the draw, and before
// anything the page left for a later frame.
const scrollAsEntriesChange = (page: Page) =>
  page.evaluate(() => {
    const drawn = () =>
      [...document.querySelectorAll('[data-piece="feed-entry"]')]
        .map((entry) => entry.textContent)
        .join("\n");
    const before = drawn();
    const observer = new MutationObserver(() => {
      if (drawn() === before) return;
      observer.disconnect();
      window.scrollBy({ top: 100, behavior: "instant" });
    });
    observer.observe(document, { childList: true, subtree: true, characterData: true });
  });

// Lets the next load's animation frames be held back, as a browser does with a
// hidden tab's. Added before the load, as Elm keeps the function it finds then.
const holdableFrames = (page: Page) =>
  page.addInitScript(() => {
    const request = window.requestAnimationFrame.bind(window);
    let waiting: FrameRequestCallback[] | null = null;
    window.requestAnimationFrame = (frame) => (waiting ? waiting.push(frame) : request(frame));
    Object.assign(window, {
      holdFrames: () => (waiting = []),
      releaseFrames: () => {
        const held = waiting ?? [];
        waiting = null;
        held.forEach((frame) => request(frame));
      },
    });
  });

const holdFrames = (page: Page) =>
  page.evaluate(() => void (window as unknown as { holdFrames: () => void }).holdFrames());

const releaseFrames = (page: Page) =>
  page.evaluate(() => (window as unknown as { releaseFrames: () => void }).releaseFrames());

// The page reads the board at once when it is brought back in front. Called once
// docket has answered a change made outside the page, so that the test does not
// wait for the next poll.
const checkNow = (page: Page) => setHidden(page, false);

const isBoard = (url: string) => new URL(url).pathname === "/api/board";

// Makes a change to the feed and waits until the page has taken it in: a reply
// that lists those unread entries, and then a board request that asks since that
// reply's seq, as the page does from the board it holds. Needs no frames.
const polled = async (page: Page, unread: string[], change: () => Promise<unknown>) => {
  const listed = page.waitForResponse(
    async (reply) =>
      isBoard(reply.url()) &&
      reply.status() === 200 &&
      (await reply.json()).feed.map((e: { id: string }) => e.id).join() === unread.join(),
  );
  await change();
  const [reply] = await Promise.all([listed, checkNow(page)]);
  const { seq } = await reply.json();
  await expect
    .poll(
      async () => {
        const [asked] = await Promise.all([
          page.waitForRequest((request) => isBoard(request.url())),
          checkNow(page),
        ]);
        return Number(new URL(asked.url()).searchParams.get("since"));
      },
      { message: "the page should take the reply in" },
    )
    .toBeGreaterThanOrEqual(seq);
};

// How far below the window's top the element starts, in whole pixels.
const topOf = async (element: Locator) =>
  element.evaluate((el) => Math.round(el.getBoundingClientRect().top));

// Scrolls until the given edge of the element is that far below the window's top.
const scrollEdgeTo = (element: Locator, edge: "top" | "bottom", y: number) =>
  element.evaluate(
    (el, { edge, y }) => window.scrollBy(0, el.getBoundingClientRect()[edge] - y),
    { edge, y },
  );

// "on screen" when the element starts below the bar and inside the window, else
// where it starts.
const startOf = (element: Locator) =>
  element.evaluate((el) => {
    const top = Math.round(el.getBoundingClientRect().top);
    const bar = Math.round(document.getElementById("bar")!.getBoundingClientRect().bottom);
    return top >= bar && top < window.innerHeight
      ? "on screen"
      : `at ${top} px, with the bar ending at ${bar} px and the window at ${window.innerHeight} px`;
  });

// What of the tabs and the entries does not fit the window's width.
const fit = (page: Page) =>
  page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    const tabs = [...document.querySelectorAll('[data-piece="tabs"] a')];
    const entries = [...document.querySelectorAll('[data-piece="feed-entry"]')];
    const whole = [
      ...document.querySelectorAll('[data-piece="tabs"]'),
      ...tabs,
      ...entries,
    ];
    const name = (el: Element) => `${el.tagName} ${el.textContent?.slice(0, 40)}`;
    const outside = whole.filter((el) => {
      const range = document.createRange();
      range.selectNodeContents(el);
      return [el.getBoundingClientRect(), ...range.getClientRects()].some(
        (rect) => rect.left < -0.5 || rect.right > width + 0.5,
      );
    });
    const cut = whole
      .flatMap((el) => [el, ...el.querySelectorAll("*")])
      .filter((el) => el.clientWidth > 0 && el.scrollWidth > el.clientWidth + 1);
    return {
      tabs: tabs.length,
      entries: entries.length,
      sideways: document.documentElement.scrollWidth - width,
      outside: outside.map(name),
      cut: cut.map(name),
    };
  });

test("the owner reads an entry on the Feed tab and marks it read", { tag: "@long" }, async ({
  page,
  request,
}) => {
  const tabs = page.locator('[data-piece="tabs"]');
  const feedTab = tabs.getByRole("link", { name: /^Feed( \(\d+\))?$/ });
  const entries = page.locator('[data-piece="feed-entry"]');
  const markRead = (title: string) =>
    page.getByRole("button", { name: `Mark read ${title}`, exact: true });

  await test.step("an entry posted while the page is open is counted on the tab's link", async () => {
    await page.goto(`${server.url}/`);
    await expect(feedTab).toHaveText("Feed");

    // No checkNow here: this entry proves that the page's own poll brings one in.
    const answer = await post(
      request,
      "setup:f1",
      landed,
      "- **20 px** headings over 18 px, because the mockup has them",
    );

    expect(answer).toEqual({ id: "f1" });
    await expect(feedTab).toHaveText("Feed (1)");
  });

  await test.step("the Feed tab shows the entries, oldest first, with their markdown drawn", async () => {
    await feedTab.click();
    await post(request, "setup:f2", longTitle, longText);
    await checkNow(page);

    await expect(feedTab).toHaveText("Feed (2)");
    await expect(entries).toContainText([landed, longTitle]);
    await expect(entries.first()).toContainText("shop");
    await expect(entries.first().locator("strong")).toHaveText("20 px");
  });

  await test.step('"Mark read" takes the entry away at once and lands once when its reply is lost', async () => {
    // The Docket-Change id of each attempt to send the press.
    const sent: (string | undefined)[] = [];
    let drop = () => {};
    const dropped = new Promise<void>((done) => (drop = done));
    await page.context().route("**/api/feed/f1/read", async (route) => {
      sent.push(route.request().headers()["docket-change"]);
      if (sent.length === 1) {
        // Held so that docket has not taken it while the entry is looked for.
        await dropped;
        await route.fetch();
        await route.abort();
        return;
      }
      await route.continue();
    });

    await markRead(landed).click();

    await expect(entries).toContainText([longTitle]);
    await expect(entries).toHaveCount(1);
    await expect(feedTab).toHaveText("Feed (1)");

    drop();

    await expect.poll(() => sent.length, { message: "the press should be sent again" }).toBe(2);
    await expect(page.locator('[data-piece="sync"]')).toHaveCount(0);
    expect(sent, "both attempts should carry one Docket-Change id").toEqual([
      expect.any(String),
      sent[0],
    ]);
    expect(readInLog(), "one feed.read line, for f1").toEqual([
      { change: sent[0], format: "change", id: "f1" },
    ]);
    await expect(entries).toHaveCount(1);
  });

  await test.step("after a reload the entry marked read stays gone", async () => {
    await page.reload();

    await expect(entries).toContainText([longTitle]);
    await expect(entries).toHaveCount(1);
    await expect(feedTab).toHaveText("Feed (1)");
  });

  for (const width of [390, 360]) {
    await test.step(`at ${width} pixels wide the tabs and the entry are whole and "Mark read" is high enough`, async () => {
      await page.setViewportSize({ width, height: 800 });

      await expect
        .poll(() => fit(page))
        .toEqual({ tabs: 4, entries: 1, sideways: 0, outside: [], cut: [] });
      const button = await markRead(longTitle).boundingBox();
      expect(button?.height, '"Mark read" should be at least 32px high').toBeGreaterThanOrEqual(32);
    });
  }

  const entry = (title: string) => entries.filter({ hasText: title });

  await test.step("an entry read elsewhere and a new one move neither the entry being read nor the cursor", async () => {
    await page.setViewportSize({ width: 390, height: 800 });
    await post(request, "setup:f3", "Landed shop-13 on main", "Nothing to add.");
    await post(request, "setup:f4", "Tall entry A", tallText);
    await checkNow(page);
    await expect(entries).toContainText([longTitle, "Landed shop-13 on main", "Tall entry A"]);
    await page.getByRole("button", { name: "Report", exact: true }).click();
    const box = page.locator("#report-text");
    await box.fill("the cursor stays here");
    await box.evaluate((el: HTMLTextAreaElement) => el.setSelectionRange(4, 10));
    await scrollEdgeTo(entry("Tall entry A"), "top", -300);

    // With scroll anchoring as the browser has it, which a page that holds the
    // position itself must not add to.
    await readElsewhere(request, "f2");
    await checkNow(page);

    await expect(entries).toContainText(["Landed shop-13 on main", "Tall entry A"]);
    await expect(entries).toHaveCount(2);
    await expect.poll(() => topOf(entry("Tall entry A"))).toBe(-300);

    const anchoringOff = await noAnchoring(page);
    await readElsewhere(request, "f3");
    await post(request, "setup:f5", "Tall entry B", tallText);
    await checkNow(page);

    await expect(entries).toContainText(["Tall entry A", "Tall entry B"]);
    await expect(entries).toHaveCount(2);
    await expect
      .poll(() => topOf(entry("Tall entry A")), { message: "the entry being read should not move" })
      .toBe(-300);
    await expect(box).toBeFocused();
    expect(
      await box.evaluate((el: HTMLTextAreaElement) => [el.value, el.selectionStart, el.selectionEnd]),
    ).toEqual(["the cursor stays here", 4, 10]);

    await anchoringOff.evaluate((style) => (style as Element).remove());
    await page.locator("#report-cancel").click();
  });

  await test.step('after "Mark read" on a tall entry the start of the next one is on screen', async () => {
    await post(request, "setup:f6", "Tall entry C", tallText);
    await post(request, "setup:f7", "Tall entry D", tallText);
    await post(request, "setup:f8", "Tall entry E", tallText);
    await checkNow(page);
    await expect(entries).toHaveCount(5);

    // Presses "Mark read" at the window's bottom edge, the next entry just below.
    const pressAtBottom = async (title: string, next: string) => {
      await scrollEdgeTo(markRead(title), "bottom", 800);
      await markRead(title).click();
      await expect(entry(title)).toHaveCount(0);
      await expect
        .poll(() => startOf(entry(next)), { message: `"${next}" after "${title}" is read` })
        .toBe("on screen");
    };

    // Below an earlier unread entry, then first on the tab.
    await pressAtBottom("Tall entry B", "Tall entry C");
    await pressAtBottom("Tall entry A", "Tall entry C");
    await noAnchoring(page);
    await pressAtBottom("Tall entry D", "Tall entry E");
    await pressAtBottom("Tall entry C", "Tall entry E");
  });

  await test.step("a scroll made while the entries change is kept, and at the page's end an entry that goes moves nothing", async () => {
    await post(request, "setup:f9", "Tall entry F", tallText);
    await post(request, "setup:f10", "Tall entry G", tallText);
    // Without the style that turned scroll anchoring off.
    await page.reload();
    await expect(entries).toContainText(["Tall entry E", "Tall entry F", "Tall entry G"]);
    await expect(entries).toHaveCount(3);
    const movedBy100 = (title: string, message: string) =>
      expect.poll(() => topOf(entry(title)), { message }).toBe(-400);

    await scrollEdgeTo(entry("Tall entry F"), "top", -300);
    await scrollAsEntriesChange(page);
    await post(request, "setup:f11", "Tall entry H", tallText);
    await checkNow(page);

    await expect(entries).toHaveCount(4);
    await movedBy100("Tall entry F", "the scroll should be kept when a new entry comes");

    await scrollEdgeTo(entry("Tall entry F"), "top", -300);
    await scrollAsEntriesChange(page);
    await readElsewhere(request, "f8");
    await checkNow(page);

    await expect(entries).toHaveCount(3);
    await movedBy100("Tall entry F", "the scroll should be kept when an entry above goes");

    await noAnchoring(page);
    await scrollEdgeTo(entry("Tall entry G"), "top", -300);
    await scrollAsEntriesChange(page);
    await readElsewhere(request, "f9");
    await checkNow(page);

    await expect(entries).toHaveCount(2);
    await movedBy100("Tall entry G", "without scroll anchoring the scroll should be kept too");

    await page.evaluate(() => window.scrollTo({ top: document.body.scrollHeight, behavior: "instant" }));
    const atEnd = await topOf(entry("Tall entry H"));
    await readElsewhere(request, "f10");
    await checkNow(page);

    await expect(entries).toHaveCount(1);
    await expect
      .poll(() => topOf(entry("Tall entry H")), { message: "at the page's end the entry should not move" })
      .toBe(atEnd);
  });

  await test.step("the entry being read does not move when the list changes twice before the page draws", async () => {
    await holdableFrames(page);
    await post(request, "setup:f12", "Tall entry I", tallText);
    await page.reload();
    await noAnchoring(page);
    await expect(entries).toContainText(["Tall entry H", "Tall entry I"]);
    await scrollEdgeTo(entry("Tall entry I"), "top", -300);

    await holdFrames(page);
    await polled(page, ["f12"], () => readElsewhere(request, "f11"));
    await polled(page, ["f12", "f13"], () => post(request, "setup:f13", "Tall entry J", tallText));
    await releaseFrames(page);

    await expect(entries).toContainText(["Tall entry I", "Tall entry J"]);
    await expect
      .poll(() => topOf(entry("Tall entry I")), { message: "the entry being read should not move" })
      .toBe(-300);

    // Emptied and filled again before a draw, then one change as usual.
    await holdFrames(page);
    await polled(page, ["f13"], () => readElsewhere(request, "f12"));
    await polled(page, [], () => readElsewhere(request, "f13"));
    await polled(page, ["f14"], () => post(request, "setup:f14", "Tall entry K", tallText));
    await releaseFrames(page);
    await expect(entries).toContainText(["Tall entry K"]);
    await post(request, "setup:f15", "Tall entry L", tallText);
    await checkNow(page);
    await expect(entries).toContainText(["Tall entry K", "Tall entry L"]);
    await scrollEdgeTo(entry("Tall entry L"), "top", -300);
    await readElsewhere(request, "f14");
    await checkNow(page);

    await expect(entries).toHaveCount(1);
    await expect
      .poll(() => topOf(entry("Tall entry L")), { message: "a later change should still hold the place" })
      .toBe(-300);
  });
});
