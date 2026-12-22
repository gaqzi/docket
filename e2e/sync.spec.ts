// Browser test of a pick and then a Send on a patchy connection: the server
// takes each and its reply is lost. It alone proves that the page's failed
// request, its wait and its resend reach the real server, which applies the
// pick and the send once, that the card's mark and the sync line go when the
// resend lands, and that the send button's spinner is drawn while it sends.
//
// The waits, the line's and the button's texts, refusals, Undo and the order of
// queued changes are elm-test (web/tests); a resend's reply and the board's
// "undo" are go tests (internal/server).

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
  server?.stop();
});

const inLog = (action: string) =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === action)
    .map((line) => line.data);

// The card of each card.answered line in the server's log.
const answeredInLog = () => inLog("card.answered").map((data) => data.card);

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

  await test.step("a send whose reply is lost shows sending, then sent", async () => {
    let sends = 0;
    let look = () => {};
    const looked = new Promise<void>((done) => (look = done));
    let deliver = () => {};
    const delivered = new Promise<void>((done) => (deliver = done));
    await page.route("**/api/sessions/s1/send", async (route) => {
      sends += 1;
      if (sends === 1) {
        // Held so that the server has not taken it while the card is read.
        await looked;
        await route.fetch();
        await route.abort();
        return;
      }
      await delivered;
      await route.continue();
    });
    const send = page.locator('[data-piece="send"]');
    const button = send.getByRole("button");

    await button.click();

    await expect(send).toHaveAttribute("data-state", "sending");
    await expect(button).toBeDisabled();
    await expect(button).toContainText("Sending 1 answer…");
    await expect(send.locator(".spinner")).toBeVisible();
    await expect(unsent).toHaveText("Sending");

    look();
    await expect.poll(() => sends, { message: "the send should be sent again" }).toBe(2);
    await expect(button).toContainText("Sending 1 answer…");

    deliver();

    await expect(card).toHaveCount(0);
    await expect(sync).toHaveCount(0);
    await expect(button).toContainText("Send 0 answers");
    expect(
      inLog("session.sent").map((data) => data.session),
      "one session.sent line for s1",
    ).toEqual(["s1"]);
  });
});
