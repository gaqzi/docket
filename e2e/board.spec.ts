// Browser tests of the board: the page's grouping of asks by project and
// session, and its live updates. One main path: the page groups asks and an
// ask posted while it is open appears without a reload.
// Ordering rules, update-keeps-state and the poll's seq check are Elm unit
// tests, so this stays one path. The 3-second bound on a new ask appearing
// is held by the Elm unit test of the poll interval (at most 1.5 s) together
// with the two clock tests below: with the page's clock held, no poll comes
// at 1.4 s and the poll comes at 1.5 s. The first test uses the default
// expect timeout.
// A second test holds that a change still reaches a page whose polls are
// being answered 304.

import { test, expect, APIRequestContext, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
let base: string;

test.beforeAll(async () => {
  server = await startServer();
  base = server.url;
});

test.afterAll(() => {
  server?.stop();
});

test("a new ask shows up under its session without a reload", async ({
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
    const posted = await request.post(`${base}/api/asks`, {
      data: {
        session,
        project,
        source,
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

  await page.goto(`${base}/`);
  await page.evaluate(() => {
    (window as unknown as { openedOnce: boolean }).openedOnce = true;
  });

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

  await post("s2", "/work/blog", "post-7", "Which tags?");

  await expect(page.locator("#card-c4")).toContainText("Which tags?");
  await expect(blog.locator("#card-c4")).toBeVisible();
  await expect(shop.locator("#card-c4")).toHaveCount(0);
  expect(
    await page.evaluate(
      () => (window as unknown as { openedOnce?: boolean }).openedOnce,
    ),
    "the page should not have reloaded",
  ).toBe(true);
});

test("a new ask still reaches a page whose polls come back 304", async ({
  page,
  request,
}) => {
  const own = await startServer();
  try {
    const post = async (session: string, source: string, question: string) => {
      const posted = await request.post(`${own.url}/api/asks`, {
        data: {
          session,
          project: "/work/shop",
          source,
          briefing: "the next step",
          asks: [
            {
              question,
              options: ["yes", "no"],
              recommendation: "yes",
              why: "It is the simplest.",
            },
          ],
        },
      });
      expect(posted.status(), `POST /api/asks for ${question} should succeed`).toBe(
        200,
      );
    };
    await post("s1", "story-1", "Which port?");

    const boardStatuses: number[] = [];
    page.on("response", (r) => {
      if (new URL(r.url()).pathname === "/api/board") {
        boardStatuses.push(r.status());
      }
    });
    await page.clock.install();
    await page.goto(`${own.url}/`);
    await expect(page.locator("#card-c1")).toContainText("Which port?");
    await page.clock.runFor(1500);
    await expect
      .poll(() => boardStatuses.includes(304), {
        message: "a poll with nothing new should be answered 304",
      })
      .toBe(true);

    await post("s1", "story-1", "Which host?");
    await page.clock.runFor(1500);

    await expect(page.locator("#card-c2")).toContainText("Which host?");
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
  } finally {
    own.stop();
  }
});

const clockStart = new Date("2030-01-01T00:00:00Z");

// Servers the held-clock tests start; the hook stops them, whether or not
// the test got past its setup.
const held: Server[] = [];

test.afterEach(() => {
  for (const s of held.splice(0)) s.stop();
});

const openHeldBoard = async (page: Page, request: APIRequestContext) => {
  const own = await startServer();
  held.push(own);
  const post = async (session: string, question: string) => {
    const posted = await request.post(`${own.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source: "story-1",
        briefing: "the next step",
        asks: [
          {
            question,
            options: ["yes", "no"],
            recommendation: "yes",
            why: "It is the simplest.",
          },
        ],
      },
    });
    expect(posted.status(), `POST /api/asks for ${question} should succeed`).toBe(
      200,
    );
  };
  await post("s1", "Which port?");
  await post("s3", "Keep the flag?");
  await post("s1", "Which host?");

  const boardRequests: string[] = [];
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/board") {
      boardRequests.push(r.url());
    }
  });
  await page.clock.install({ time: clockStart });
  await page.clock.pauseAt(new Date(clockStart.getTime() + 1000));
  const loaded = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/board",
  );
  await page.goto(`${own.url}/`);
  await loaded;
  const before = boardRequests.length;
  await post("s2", "Which tags?");
  return { requestsSincePost: () => boardRequests.length - before };
};

test("the page has not polled the board before 1.5 s pass", async ({
  page,
  request,
}) => {
  const { requestsSincePost } = await openHeldBoard(page, request);
  await page.clock.runFor(1400);

  expect(
    requestsSincePost(),
    "the page should make no GET /api/board request before 1.5 s pass",
  ).toBe(0);
  await expect(page.locator("#card-c4")).toHaveCount(0);
});

test("the page polls the board once 1.5 s pass", async ({ page, request }) => {
  await openHeldBoard(page, request);
  const polled = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/board",
    { timeout: 10_000 },
  );
  await page.clock.runFor(1500);
  await polled;

  // the page draws on animation frames, which only the held clock gives;
  // the response may arrive before the page asks for its frame, so step
  // the clock until the card is drawn
  await expect(async () => {
    await page.clock.runFor(16);
    await expect(page.locator("#card-c4")).toContainText("Which tags?", {
      timeout: 0,
    });
  }).toPass();
});
