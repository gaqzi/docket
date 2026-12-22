// Browser test of a pick on a patchy connection: the server takes the pick and
// its reply is lost. It alone proves that the page's failed request, its wait
// and its resend reach the real server, which applies the pick once, and that
// the card's mark and the sync line go when the resend lands.
//
// The waits, the line's texts, refusals, Undo and the order of queued changes
// are elm-test (web/tests); a resend's reply and the board's "undo" are go
// tests (internal/server).

import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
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
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
});

// The card of each card.answered line in the server's log.
const answeredInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "card.answered")
    .map((line) => line.data.card);

test("a pick whose reply is lost is marked, sent again and applied once", async ({
  page,
}) => {
  let attempts = 0;
  let release = () => {};
  const released = new Promise<void>((done) => (release = done));
  await page.route("**/api/cards/c1/answer", async (route) => {
    attempts += 1;
    if (attempts === 1) {
      await route.fetch();
      await route.abort();
      return;
    }
    // Held so that the mark and the line can be read before the pick lands.
    await released;
    await route.continue();
  });
  await page.goto(`${server.url}/`);
  const card = page.locator("#card-c1");
  const unsent = card.locator('[data-part="unsent"]');
  const sync = page.locator('[data-piece="sync"]');

  await card.getByRole("button", { name: "8080 (suggested)" }).click();

  await expect(unsent).toHaveText("Not sent yet");
  await expect.poll(() => attempts, { message: "the pick should be sent again" }).toBe(2);
  await expect(card).toHaveAttribute("data-state", "answered, picked");
  await expect(unsent).toHaveText("Not sent yet");
  await expect(sync).toHaveText("Sending 1 change…");

  release();

  await expect(unsent).toHaveCount(0);
  await expect(sync).toHaveCount(0);
  await expect(card).toHaveAttribute("data-state", "answered, picked");
  expect(answeredInLog(), "one card.answered line for c1").toEqual(["c1"]);
});
