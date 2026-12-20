// Browser tests of picking the focused card's option by its letter: the
// letters skip every key bound to an action (a b c e f g i m n), a pick
// moves focus on, and a letter past the last option does nothing. Which
// message each letter gives for a model, and the keys ignored in fields or
// with a modifier, are Elm unit tests of cardKeyDecoder; these are the paths
// through a real page, one per scenario of the story.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090", "7070", "6060"],
          recommendation: "8080",
          why: "It is the simplest.",
        },
        {
          question: "Which title?",
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

const option = (page: Page, card: string, name: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name, exact: true });

async function openOnFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("b picks the second option and moves on", async ({ page }) => {
  await openOnFirstCard(page);

  await page.keyboard.press("b");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(option(page, "c1", "9090 ✓")).toBeVisible();
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
});

test("the fourth option takes e, not d", async ({ page }) => {
  await openOnFirstCard(page);

  await page.keyboard.press("e");

  await expect(option(page, "c1", "6060 ✓")).toBeVisible();
});

test("a letter past the last option does nothing", async ({ page }) => {
  const answers: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/answer")) answers.push(r.url());
  });
  await openOnFirstCard(page);

  await page.keyboard.press("f");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  // A pick on c2 comes after any request f would have sent, so once it has
  // landed, an answer for c1 would show in the requests or on the board.
  await page.keyboard.press("j");
  await page.keyboard.press("a");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  expect(answers, "only the pick on c2 should reach the server").toHaveLength(1);
  expect(answers[0]).toContain("/api/cards/c2/answer");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
});

test("a letter re-picks an answered card", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("b");

  await expect(option(page, "c1", "9090 ✓")).toBeVisible();
});

test("a pick on the stack's last card keeps it focused", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("a");

  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
});
