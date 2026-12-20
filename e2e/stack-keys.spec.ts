// Browser tests of moving between stacks by key: l to the next session's
// first card, h to the previous one's, clamped at the ends. Which card each
// key gives for a model, and the keys ignored in fields or with a modifier,
// are Elm unit tests of cardKeyDecoder; these are the paths through a real page.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const post = async (
    session: string,
    source: string,
    asks: { question: string; options: string[] }[],
  ) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source,
        briefing: "the next step",
        asks: asks.map(({ question, options }) => ({
          question,
          options,
          recommendation: options[0],
          why: "It is the simplest.",
        })),
      },
    });
    expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
  };
  await post("s1", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?", options: ["yes", "no"] },
  ]);
  await post("s2", "post-7", [{ question: "Ship it?", options: ["yes", "no"] }]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

async function openOnSecondCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Ship it?");
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
}

test("l moves to the next stack's first card", async ({ page }) => {
  await openOnSecondCard(page);

  await page.keyboard.press("l");

  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "none");
});

test("h moves back to the previous stack's first card", async ({ page }) => {
  await openOnSecondCard(page);
  await page.keyboard.press("l");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("h");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "none");
});

test("l on the last stack stays put", async ({ page }) => {
  await openOnSecondCard(page);
  await page.keyboard.press("l");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("l");
  await page.keyboard.press("t");

  await expect(place(page, "c3")).toHaveAttribute("data-place", "typing");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "none");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "none");
});

test("h on the first stack leaves focus on the focused card", async ({ page }) => {
  await openOnSecondCard(page);

  await page.keyboard.press("h");
  await page.keyboard.press("t");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "typing");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "none");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "none");
});

test("a session with two sources is one stack for l and h", async ({ page, request }) => {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-2",
      briefing: "the next step",
      asks: [{ question: "Which colour?", options: ["red", "blue"], recommendation: "red", why: "It is the simplest." }],
    },
  });
  expect(posted.status(), "POST /api/asks for s1's second source should succeed").toBe(200);
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c4")).toContainText("Which colour?");
  for (let i = 0; i < 4; i++) await page.keyboard.press("j");
  await expect(place(page, "c4")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("l");

  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("h");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});
