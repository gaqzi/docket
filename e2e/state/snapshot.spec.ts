// Browser tests of the board's poll. The test of a new ask: the page asks the
// server for its board unasked and draws what changed. One path through the
// real server, with the page's clock held from before it loads: the page
// groups asks by project and session, no poll comes at 1.4 s and one comes at
// 1.5 s, a new ask is drawn under its session and counted in the tab's title
// without a reload, a later ask still arrives after a poll answered 304, and
// a card being typed in that is withdrawn leaves with its focus. It alone
// proves those through a real browser and server.
//
// Ordering rules are web/tests/Threads/StackAndCardTest.elm and FocusTest.elm.
// That a board with the same seq changes nothing is
// web/tests/Connection/SnapshotReadsTest.elm; so is that the poll interval is
// at most 1.5 s, which with the steps here holds the 3-second bound on a new
// ask appearing. The title's counting rules are web/tests/Page/TitleTest.elm
// and MainTest.elm, which also holds that the style guide's title is docket.
// That a board drops a withdrawn card and clears its focus and typing is
// StackAndCardTest.elm for a whole board and SnapshotReadsTest.elm for a
// changes reply. The request's If-None-Match is
// web/tests/Connection/RequestsTest.elm; the server's 304 and the withdraw
// route's rules are go tests (internal/server, internal/board).
//
// The test of a page out of step, on a docket and its restart, alone proves that
// a page whose server lost the end of its log catches up. Which requests get the
// whole board is internal/server/board_since_test.go.

import { test, expect, APIRequestContext, Browser, Page } from "@playwright/test";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { buildBoardF } from "../board-f";
import { restartServer, Server, startServer } from "../helpers/docket";
import { session } from "../helpers/session";

let server: Server;
// The servers the running test started.
const servers: Server[] = [];

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const clockStart = new Date("2030-01-01T00:00:00Z");
// The held page time at which the page loads, so its poll timer starts.
const loadedAt = clockStart.getTime() + 1000;

// The page draws on animation frames, which only the held clock gives; a
// response or an event may arrive before the page asks for its frame, so step
// the clock until the assertion holds. The assertion passes notYet as its
// timeout, so it gives up and lets the clock step: a timeout of 0 would wait
// for ever.
const notYet = { timeout: 100 };
const drawn = (page: Page, assertion: () => Promise<void>) =>
  expect(async () => {
    await page.clock.runFor(16);
    await assertion();
  }).toPass();

// Runs the held clock up to the given time after the load.
const runUntil = async (page: Page, sinceLoad: number) => {
  const now = await page.evaluate(() => Date.now());
  await page.clock.runFor(loadedAt + sinceLoad - now);
};

test("the page's poll shows a new ask under its session without a reload", async ({
  page,
  request,
}) => {
  server = await startServer();
  servers.push(server);
  const post = async (
    session: string,
    project: string,
    source: string,
    question: string,
    details?: { title: string; body: string }[],
  ) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project,
        source,
        kind: "story",
        briefing: "the next step",
        asks: [
          {
            question,
            options: ["yes", "no"],
            recommendation: "yes",
            why: "It is the simplest.",
            ...(details ? { details } : {}),
          },
        ],
      },
    });
    expect(posted.status(), `POST /api/asks for ${question} should succeed`).toBe(
      200,
    );
  };
  await post("s1", "/work/shop", "story-1", "Which port?", [
    { title: "Today", body: "We use 4747." },
  ]);
  await post("s2", "/work/blog", "post-7", "Which title?");
  await post("s3", "/work/shop", "story-4", "Keep the flag?");

  const boardRequests: string[] = [];
  const boardStatuses: number[] = [];
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/board") {
      boardRequests.push(r.url());
    }
  });
  page.on("response", (r) => {
    if (new URL(r.url()).pathname === "/api/board") {
      boardStatuses.push(r.status());
    }
  });
  await page.clock.install({ time: clockStart });
  await page.clock.pauseAt(new Date(loadedAt));
  const loaded = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/board",
  );
  await page.goto(`${server.url}/`);
  await loaded;
  await page.evaluate(() => {
    (window as unknown as { openedOnce: boolean }).openedOnce = true;
  });

  await drawn(page, () =>
    expect(page.locator("#card-c3")).toContainText("Keep the flag?", notYet),
  );
  await expect(page).toHaveTitle("(3) docket");
  await expect(page.getByRole("heading", { level: 2 })).toHaveText([
    "/work/shop",
    "/work/blog",
  ]);
  const shop = page.locator('[data-piece="board"]', {
    has: page.getByRole("heading", { level: 2, name: "/work/shop", exact: true }),
  });
  const blog = page.locator('[data-piece="board"]', {
    has: page.getByRole("heading", { level: 2, name: "/work/blog", exact: true }),
  });
  await expect(shop.locator('[data-part="session"]', { hasText: /^s1$/ })).toBeVisible();
  await expect(shop.locator('[data-part="session"]', { hasText: /^s3$/ })).toBeVisible();
  await expect(shop.locator('[data-part="session"]', { hasText: /^s2$/ })).toHaveCount(0);
  await expect(blog.locator('[data-part="session"]', { hasText: /^s2$/ })).toBeVisible();

  const requestsAtLoad = boardRequests.length;
  await post("s2", "/work/blog", "post-7", "Which tags?");

  await test.step("it has not polled at 1.4 s", async () => {
    await runUntil(page, 1400);

    expect(
      boardRequests.length - requestsAtLoad,
      "the page should make no GET /api/board request before 1.5 s pass",
    ).toBe(0);
    await expect(page.locator("#card-c4")).toHaveCount(0);
  });

  await test.step("it polls once 1.5 s pass", async () => {
    const polled = page.waitForResponse(
      (r) => new URL(r.url()).pathname === "/api/board",
      { timeout: 10_000 },
    );
    await runUntil(page, 1500);
    await polled;

    await drawn(page, () =>
      expect(page.locator("#card-c4")).toContainText("Which tags?", notYet),
    );
    await expect(blog.locator("#card-c4")).toBeVisible();
    await expect(shop.locator("#card-c4")).toHaveCount(0);
    expect(
      await page.evaluate(
        () => (window as unknown as { openedOnce?: boolean }).openedOnce,
      ),
      "the page should not have reloaded",
    ).toBe(true);
  });

  await test.step("the tab's title counts the new ask", async () => {
    await expect(page).toHaveTitle("(4) docket");
  });

  await test.step("a poll answered 304 still brings a later ask", async () => {
    await page.clock.runFor(1500);
    await expect
      .poll(() => boardStatuses.includes(304), {
        message: "a poll with nothing new should be answered 304",
      })
      .toBe(true);

    await post("s1", "/work/shop", "story-1", "Which host?");
    await page.clock.runFor(1500);

    await drawn(page, () =>
      expect(page.locator("#card-c5")).toContainText("Which host?", notYet),
    );
    const seen = boardStatuses.length;
    await page.clock.runFor(1500);
    await expect
      .poll(() => boardStatuses.length > seen, {
        message: "the page should poll again after the change",
      })
      .toBe(true);
    expect(
      boardStatuses[seen],
      "the page's next poll after the change should be answered 304",
    ).toBe(304);
  });

  await test.step("a card being typed in that is withdrawn leaves at the next poll and nothing stays focused", async () => {
    await page.locator("#card-c1 textarea").focus();
    await page.keyboard.type("80");
    await drawn(page, () =>
      expect(page.locator("#card-c1")).toHaveAttribute("data-place", "typing", notYet),
    );

    const withdrawn = await request.post(`${server.url}/api/sessions/s1/withdraw`, {
      data: { cards: ["c1"] },
    });
    expect(withdrawn.status(), "POST /api/sessions/s1/withdraw should succeed").toBe(200);
    await page.clock.runFor(1500);

    await drawn(page, () =>
      expect(page.locator("#card-c1")).toHaveCount(0, notYet),
    );
    await expect(page.locator("#card-c5")).toContainText("Which host?");
    await expect(page.locator('[data-place="focused"]')).toHaveCount(0);
    await expect(page.locator('[data-place="typing"]')).toHaveCount(0);

    // The page takes nothing more until the dialog about it is closed.
    await page.getByRole("alertdialog").getByRole("button", { name: "OK" }).click();
    await drawn(page, () => expect(page.getByRole("alertdialog")).toHaveCount(0, notYet));
  });
});

async function outOfStepPageCatchesUp(browser: Browser, request: APIRequestContext) {
  const full = await startServer();
  servers.push(full);
  const shown = await buildBoardF(request, full.url, "/work/shop");
  // The line the restarted server's log will not hold.
  await session(full.url, "f13", "/work/shop").asks([{ question: "Which disk?", options: ["a", "b"] }]);

  const context = await browser.newContext({ viewport: { width: 800, height: 300 } });
  const page = await context.newPage();
  await page.goto(`${full.url}/`);
  await expect(page.getByText("Which disk?", { exact: true })).toBeVisible();
  const answer = page.locator(`#card-${shown} textarea`);
  await answer.click();
  await page.keyboard.type("half an answer");
  await expect(answer).toHaveValue("half an answer");

  // No poll reaches a server until the new ask is posted, so the first one
  // finds the restarted server back at the page's seq.
  await page.route("**/api/board*", (route) => route.abort());
  const cut = mkdtempSync(join(tmpdir(), "docket-cut-"));
  try {
    const lines = readFileSync(full.log, "utf8").split("\n").filter((l) => l !== "");
    const log = join(cut, "log.jsonl");
    writeFileSync(log, lines.slice(0, -1).join("\n") + "\n");
    full.stop();
    await expect
      .poll(
        () =>
          fetch(`${full.url}/app.js`).then(
            () => "up",
            () => "down",
          ),
        { message: "the first server should free its port" },
      )
      .toBe("down");
    servers.push(await restartServer(full.url, [], log));

    await session(full.url, "f12", "/work/shop").asks([{ question: "Which host?", options: ["a", "b"] }]);
    await page.unroute("**/api/board*");

    const host = page.getByText("Which host?", { exact: true });
    await expect(host, "Which host? should be shown within 3 seconds").toBeVisible({ timeout: 3000 });
    await expect(page.getByText("Which disk?", { exact: true }), "the ask the log lost should be gone").toHaveCount(0);
    await expect(host, "Which host? should be shown once").toHaveCount(1);
    await expect(answer, "the typed text should be kept").toHaveValue("half an answer");
  } finally {
    rmSync(cut, { recursive: true, force: true });
    await context.close();
  }
}

// Alone proves that a page showing a full board, whose server comes back on the
// same address with a log one line shorter and takes a new ask before the page
// polls again (so the server is back at the page's seq), shows that ask once
// within 3 seconds, drops what the log lost and keeps the typed text.
test("a page out of step with the server catches up once", async ({ browser, request }) => {
  test.setTimeout(120_000);
  await outOfStepPageCatchesUp(browser, request);
});
