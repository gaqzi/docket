// Browser tests of the board: the page's grouping of asks by project and
// session, and its live updates. One main path: the page groups asks and an
// ask posted while it is open appears without a reload.
// Ordering rules, update-keeps-state and the poll's seq check are Elm unit
// tests, so this stays one path. The 3-second bound on a new ask appearing
// is held by the Elm unit test of the poll interval (the page polls, so a
// 1.5 s interval shows a new ask within 3 s); this test uses the default
// expect timeout.

import { test, expect } from "@playwright/test";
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
