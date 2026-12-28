// That you read the feed's entries and mark them read, that you open a bead from
// one, and that what you are reading stays in place as entries come and go.
// The cases: the Elm and Go tests of feed.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { holdRequest } from "../helpers/connection";
import { Server, linesInLog, startServer } from "../helpers/docket";
import { bdStandIn, writeProject } from "../helpers/project";
import { beadTitle, openedBead, sectionLink, setHidden, syncLine, whileShown } from "../helpers/screen";
import { session } from "../helpers/session";
import { reportField, reportForm } from "../reports/you";
import { boldText } from "../threads/you";
import {
  entries as feedEntries, entry as feedEntry, fit, markReadButton, scrollAsEntriesChange, startOf,
} from "./you";

let server: Server;

test.afterEach(() => {
  server?.stop();
});

// The data of each feed.read line in the server's log.
const readInLog = () => linesInLog(server, "feed.read").map((line) => line.data);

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

// The page asks /api/board at once when it is brought back in front. Called once
// docket has answered a change made outside the page, so that the test does not
// wait for the next poll.
const checkNow = (page: Page) => setHidden(page, false);

const isBoard = (url: string) => new URL(url).pathname === "/api/board";

// Makes a change to the feed and waits until the page has taken it in: a reply
// that lists those unread entries, and then a request to /api/board that asks
// since that reply's seq, as the page does from what it holds. Needs no frames.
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

test("you read an entry, and mark it read", { tag: "@long" }, async ({
  page,
  request,
}) => {
  server = await startServer();
  const shop = session(server.url, "s1", "/w/shop");
  const feedLink = sectionLink(page, "Feed");
  const entries = feedEntries(page);
  const entry = (title: string) => feedEntry(page, title);
  const markRead = (title: string) => markReadButton(page, title);

  await test.step("an entry comes while the page is open, and Feed in the bar counts it", async () => {
    await page.goto(`${server.url}/`);
    await expect(feedLink).toHaveText("Feed");

    // No checkNow here: this entry proves that the page's own poll brings one in.
    const answer = await shop.putsOnFeed(
      landed,
      "- **20 px** headings over 18 px, because the mockup has them",
    );

    expect(answer).toEqual({ id: "f1" });
    await expect(feedLink).toHaveText("Feed (1)");
  });

  await test.step("you open Feed and see the entries, oldest first, with their markdown drawn", async () => {
    await feedLink.click();
    await shop.putsOnFeed(longTitle, longText);
    await checkNow(page);

    await expect(feedLink).toHaveText("Feed (2)");
    await expect(entries).toContainText([landed, longTitle]);
    await expect(entries.first()).toContainText("shop");
    await expect(boldText(entries.first())).toHaveText("20 px");
  });

  await test.step("you mark it read, and it is gone before docket has it", async () => {
    const letThrough = await holdRequest(page, "**/api/feed/f1/read");
    const sent = page.waitForRequest("**/api/feed/f1/read");

    await markRead(landed).click();

    await expect(entries).toContainText([longTitle]);
    await expect(entries).toHaveCount(1);
    await expect(feedLink).toHaveText("Feed (1)");

    await letThrough();

    // The line goes once docket has answered, so the log then holds what it took.
    await expect(syncLine(page)).toHaveCount(0);
    expect(readInLog(), "one feed.read line, for f1").toEqual([
      { change: (await sent).headers()["docket-change"], format: "change", id: "f1" },
    ]);
    await expect(entries).toHaveCount(1);
  });

  await test.step("you reload, and the entry you marked read stays gone", async () => {
    await page.reload();

    await expect(entries).toContainText([longTitle]);
    await expect(entries).toHaveCount(1);
    await expect(feedLink).toHaveText("Feed (1)");
  });

  for (const width of [390, 360]) {
    await test.step(`at ${width} pixels wide you see the sections and the entry whole, and "Mark read" high enough`, async () => {
      await page.setViewportSize({ width, height: 800 });

      await expect
        .poll(() => fit(page))
        .toEqual({ sections: 4, entries: 1, sideways: 0, outside: [], cut: [] });
      const button = await markRead(longTitle).boundingBox();
      expect(button?.height, '"Mark read" should be at least 32px high').toBeGreaterThanOrEqual(32);
    });
  }

  await test.step("an entry is read elsewhere and new ones come, and what you are reading and your cursor stay", async () => {
    await page.setViewportSize({ width: 390, height: 800 });
    await shop.putsOnFeed("Landed shop-13 on main", "Nothing to add.");
    await shop.putsOnFeed("Tall entry A", tallText);
    await checkNow(page);
    await expect(entries).toContainText([longTitle, "Landed shop-13 on main", "Tall entry A"]);
    await page.getByRole("button", { name: "Report", exact: true }).click();
    const box = reportField(page);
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
    await shop.putsOnFeed("Tall entry B", tallText);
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
    await reportForm(page).getByRole("button", { name: "Cancel" }).click();
  });

  await test.step("you mark a tall entry read, and see the start of the next one", async () => {
    await shop.putsOnFeed("Tall entry C", tallText);
    await shop.putsOnFeed("Tall entry D", tallText);
    await shop.putsOnFeed("Tall entry E", tallText);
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

    // Below an earlier unread entry, then first in the Feed.
    await pressAtBottom("Tall entry B", "Tall entry C");
    await pressAtBottom("Tall entry A", "Tall entry C");
    await noAnchoring(page);
    await pressAtBottom("Tall entry D", "Tall entry E");
    await pressAtBottom("Tall entry C", "Tall entry E");
  });

  await test.step("you scroll as the entries change and stay where you scrolled, and at the page's end an entry that goes moves nothing", async () => {
    await shop.putsOnFeed("Tall entry F", tallText);
    await shop.putsOnFeed("Tall entry G", tallText);
    // Without the style that turned scroll anchoring off.
    await page.reload();
    await expect(entries).toContainText(["Tall entry E", "Tall entry F", "Tall entry G"]);
    await expect(entries).toHaveCount(3);
    const movedBy100 = (title: string, message: string) =>
      expect.poll(() => topOf(entry(title)), { message }).toBe(-400);

    await scrollEdgeTo(entry("Tall entry F"), "top", -300);
    await scrollAsEntriesChange(page);
    await shop.putsOnFeed("Tall entry H", tallText);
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

  await test.step("the entries change twice before the page draws, and what you are reading stays", async () => {
    await holdableFrames(page);
    await shop.putsOnFeed("Tall entry I", tallText);
    await page.reload();
    await noAnchoring(page);
    await expect(entries).toContainText(["Tall entry H", "Tall entry I"]);
    await scrollEdgeTo(entry("Tall entry I"), "top", -300);

    await holdFrames(page);
    await polled(page, ["f12"], () => readElsewhere(request, "f11"));
    await polled(page, ["f12", "f13"], () => shop.putsOnFeed("Tall entry J", tallText));
    await releaseFrames(page);

    await expect(entries).toContainText(["Tall entry I", "Tall entry J"]);
    await expect
      .poll(() => topOf(entry("Tall entry I")), { message: "the entry being read should not move" })
      .toBe(-300);

    // Emptied and filled again before a draw, then one change as usual.
    await holdFrames(page);
    await polled(page, ["f13"], () => readElsewhere(request, "f12"));
    await polled(page, [], () => readElsewhere(request, "f13"));
    await polled(page, ["f14"], () => shop.putsOnFeed("Tall entry K", tallText));
    await releaseFrames(page);
    await expect(entries).toContainText(["Tall entry K"]);
    await shop.putsOnFeed("Tall entry L", tallText);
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

// Starts a docket with the stand-in for bd, and a project of it, shop, with the
// bead sh-12. stop ends docket and removes the project.
async function startWithBead(): Promise<Server & { project: string }> {
  const tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const own = await startServer([], undefined, bdStandIn(tmp));
  const project = join(tmp, "shop");
  writeProject(project, "sh", [{ id: "sh-12", title: "Ship the cart", status: "open", priority: 1, issue_type: "task" }]);
  return {
    ...own,
    project,
    stop: () => {
      own.stop();
      rmSync(tmp, { recursive: true, force: true });
    },
  };
}

test("you open a bead from an entry", async ({ page }) => {
  const own = await startWithBead();
  server = own;
  const shop = session(server.url, "s1", own.project);
  await shop.putsOnFeed("The cart is in", "Landed sh-12");
  await page.goto(`${server.url}/feed`);
  const landedEntry = feedEntry(page, "The cart is in");
  const bead = openedBead(page);

  // The click waits for the link: sh-12 is one only once a later poll of the page
  // brings the prefix of the project, which docket looks up in the background.
  await landedEntry.getByRole("link", { name: "sh-12", exact: true }).click();

  await expect(whileShown(bead)).toHaveCount(1);
  await expect(beadTitle(bead)).toHaveText("Ship the cart");
  await expect(landedEntry).toBeVisible();
});
