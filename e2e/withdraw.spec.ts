// Browser test of a session withdrawing a card the owner has focused. Which
// cards a board hides, and the focus a board load clears, are Elm unit tests;
// the withdraw route's rules are Go tests. This is the path through the real
// server and poll.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeEach(async ({ request }) => {
  server = await startServer();
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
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
  server.stop();
});

test("the focused card leaves when it is withdrawn", async ({ page, request }) => {
  await page.clock.install();
  await page.goto(`${server.url}/`);
  await page.locator("#card-c1 textarea").focus();
  await page.keyboard.type("80");
  await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "typing");

  const withdrawn = await request.post(`${server.url}/api/sessions/s1/withdraw`, {
    data: { cards: ["c1"] },
  });
  expect(withdrawn.status(), "POST /api/sessions/s1/withdraw should succeed").toBe(200);
  await page.clock.runFor(1500);

  await expect(page.locator("#card-c1")).toHaveCount(0);
  await expect(page.locator("#card-c2")).toContainText("Which title?");
  await expect(page.locator('[data-place="focused"]')).toHaveCount(0);
  await expect(page.locator('[data-place="typing"]')).toHaveCount(0);
});
