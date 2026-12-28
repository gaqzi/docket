// Browser test of the board's poll: the page asks the server for its board
// unasked and draws what changed. One path through the real server, with the
// page's clock held from before it loads: the page groups asks by project and
// session, no poll comes at 1.4 s and one comes at 1.5 s, a new ask is drawn
// under its session and counted in the tab's title without a reload, a later
// ask still arrives after a poll answered 304, and a card being typed in that
// is withdrawn leaves with its focus. It alone proves those through a real
// browser and server.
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
// The waiting step alone proves that a waiting state posted to the server
// reaches the flag and the last message, drawn as markdown, in that session's
// stack in a real browser at a poll, and that a long message starts folded to
// its first line and opens on a press of that line, and that the flag keeps its
// box and text size there, folded and opened. Its cases, such as the flag
// leaving, another waitingFor text, a session with no card, which message is
// sent, a one-line message and folding again at the next wait, are go test,
// elm-test and mod tests (decision dk-gzc).
//
// The idle step alone proves that an idle state posted to the server
// reaches a real browser at a poll and leaves a session with an open card
// unflagged, so the Work tab's link counts no idle session. The idle flag of a session without threads is on its Work line,
// which e2e/work/lines.spec.ts holds. The other cases of the flag, the name, the
// messages and the fold are go test, elm-test and mod tests.

import { test, expect, Locator, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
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

// The flag's computed box and text size.
const flagStyle = (flag: Locator) =>
  flag.evaluate((element) => {
    const style = getComputedStyle(element);
    return {
      marginTop: style.marginTop,
      marginBottom: style.marginBottom,
      padding: style.padding,
      borderLeft: style.borderLeft,
      backgroundColor: style.backgroundColor,
      fontSize: style.fontSize,
    };
  });

// Runs the held clock up to the given time after the load.
const runUntil = async (page: Page, sinceLoad: number) => {
  const now = await page.evaluate(() => Date.now());
  await page.clock.runFor(loadedAt + sinceLoad - now);
};

test("the page's poll shows a new ask under its session without a reload", async ({
  page,
  request,
}) => {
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

  await test.step("a session waiting on a permission prompt is flagged in its stack with its last message folded to its first line, which opens on a press", async () => {
    const steps = Array.from({ length: 12 }, (_, i) => `Migrate table ${i + 1}.`);
    const stateSet = await request.post(`${server.url}/api/sessions/s2/state`, {
      data: {
        status: "waiting",
        waitingFor: "permission prompt",
        lastMessage: [
          "I'll run the **migration** now.",
          "",
          ...steps.map((step, i) => `${i + 1}. ${step}`),
        ].join("\n"),
        project: "/work/blog",
      },
    });
    expect(stateSet.status(), "POST /api/sessions/s2/state should succeed").toBe(200);
    await page.clock.runFor(1500);

    const waiting = blog
      .locator('[data-piece="stack"]', {
        has: page.locator('[data-part="session"]', { hasText: /^s2$/ }),
      })
      .locator('[data-part="waiting"]');
    await drawn(page, () =>
      expect(waiting.locator('[data-part="waiting-for"]')).toHaveText(
        "waiting: permission prompt",
        notYet,
      ),
    );
    const firstLine = waiting.locator('summary [data-part="first-line"]');
    const rest = waiting.locator('[data-part="rest"]');
    const items = rest.locator('[data-part="rich-text"] ol > li');
    await expect(firstLine).toHaveText("I'll run the migration now.");
    await expect(firstLine.locator("strong")).toHaveText("migration");
    await expect(items).toHaveText(steps);
    await expect(rest).toBeHidden();
    // The colours are the light palette's error ink and card ground.
    const boxed = {
      marginTop: "12px",
      marginBottom: "12px",
      padding: "8px 12px",
      borderLeft: "4px solid rgb(192, 40, 28)",
      backgroundColor: "rgb(246, 246, 244)",
      fontSize: "14px",
    };
    expect(await flagStyle(waiting), "the folded flag's style").toEqual(boxed);

    await firstLine.click();

    await drawn(page, () => expect(items.first()).toBeVisible(notYet));
    await expect(items.last()).toBeVisible();
    expect(await flagStyle(waiting), "the opened flag's style").toEqual(boxed);
  });

  await test.step("a session that goes idle with a card open is not flagged", async () => {
    const stateSet = await request.post(`${server.url}/api/sessions/s2/state`, {
      data: { status: "idle", project: "/work/blog" },
    });
    expect(stateSet.status(), "POST /api/sessions/s2/state should succeed").toBe(200);
    await page.clock.runFor(1500);

    const stack = blog.locator('[data-piece="stack"]', {
      has: page.locator('[data-part="session"]', { hasText: /^s2$/ }),
    });
    // The waiting flag leaving shows that the page has drawn the idle state.
    await drawn(page, () =>
      expect(stack.locator('[data-part="waiting"]')).toHaveCount(0, notYet),
    );
    await expect(stack.locator("#card-c2")).toBeVisible();
    await expect(page.locator('[data-piece="tabs"] a[href="/work"]')).toHaveText("Work");
  });

});
