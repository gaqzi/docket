// Browser tests of the stacks on the board: each session is a stack that
// shows how many of its cards are answered. Three paths, one per way the
// count moves: an answered card, a parked card and a sent card. Which
// state each card takes, the stack's markup and the order of projects,
// sessions and sources are Elm unit tests.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeEach(async ({ request }) => {
  server = await startServer();
  const post = async (
    session: string,
    source: string,
    asks: { question: string }[],
  ) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source,
        briefing: "the server story",
        asks: asks.map(({ question }) => ({
          question,
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        })),
      },
    });
    expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
  };
  await post("s1", "story-1", [
    { question: "Which port?" },
    { question: "Which title?" },
    { question: "Keep the flag?" },
  ]);
  await post("s3", "story-4", [{ question: "Keep the flag?" }]);
});

test.afterEach(() => {
  server?.stop();
});

function stackOf(page: Page, session: string) {
  return page.locator('[data-piece="stack"]', {
    has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
  });
}

test("a stack counts its answered cards", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await page.locator("#card-c1").getByRole("button", { name: "yes (suggested)" }).click();

  await expect(stackOf(page, "s1").locator('[data-part="count"]')).toHaveText("1/3 answered");
  await expect(stackOf(page, "s3").locator('[data-part="count"]')).toHaveText("0/1 answered");
});

test("a parked card counts as left", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await page.locator("#card-c2").getByRole("button", { name: "park", exact: true }).click();

  await expect(page.locator("#card-c2")).toContainText("parked");
  await expect(stackOf(page, "s1").locator('[data-part="count"]')).toHaveText("0/3 answered");
});

test("a sent card leaves the count", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await page.locator("#card-c1").getByRole("button", { name: "yes (suggested)" }).click();

  await stackOf(page, "s1").getByRole("button", { name: "Send 1 answer" }).click();

  await expect(page.locator("#card-c1")).toHaveCount(0);
  await expect(stackOf(page, "s1").locator('[data-part="count"]')).toHaveText("0/2 answered");
});
