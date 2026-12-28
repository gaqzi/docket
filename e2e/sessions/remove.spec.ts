// The browser test of "Remove" on a session's stack. It alone proves a remove
// end to end: that the press asks and Yes puts "Removed s1" where the stack
// was before docket has the remove, that the page keeps the remove in the
// browser's storage and the stack away over a reload, on a board that still
// holds the session, and that a remove whose reply is lost reaches the real
// server again under its change id, so that one line is logged.
//
// No, Esc, a refusal, how long the line stays, Undo and a partial reply are
// elm-test (web/tests); the withdrawn cards, a repeat, a resend's reply, a
// restart and a session that posts again are go tests (internal/server,
// internal/board).

import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { Server, startServer } from "../helpers/docket";

let server: Server;

const removedInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "session.removed")
    .map((line) => line.data.session);

// Session s1 has card c1 open and card c2 answered, not sent. Session s2 is
// there so that the page shows when it has drawn a board.
test.beforeEach(async ({ request }) => {
  server = await startServer();
  for (const session of ["s1", "s2"]) {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source: "story-1",
        kind: "story",
        briefing: "the next step",
        asks: (session === "s1" ? ["Which port?", "Which title?"] : ["Which name?"]).map(
          (question) => ({
            question,
            options: ["yes", "no"],
            recommendation: "yes",
            why: "It is the simplest.",
          }),
        ),
      },
    });
    expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
  }
  const answered = await request.post(`${server.url}/api/cards/c2/answer`, {
    headers: { "Docket-Page": "setup" },
    data: { answer: "yes" },
  });
  expect(answered.status(), "answering c2 should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
});

test("Remove takes a session's stack off the page once, though the reply is lost", async ({
  page,
}) => {
  let link: "down" | "loses the next reply" | "holds" = "down";
  const changes: string[] = [];
  let held = 0;
  let deliver = () => {};
  const delivered = new Promise<void>((done) => (deliver = done));
  await page.context().route("**/api/sessions/s1/remove", async (route) => {
    changes.push(route.request().headers()["docket-change"]);
    if (link === "down") {
      await route.abort();
      return;
    }
    if (link === "loses the next reply") {
      link = "holds";
      await route.fetch();
      await route.abort();
      return;
    }
    // Held so that the line can be read before the resend lands.
    held += 1;
    await delivered;
    await route.continue();
  });
  await page.goto(`${server.url}/`);
  const stackOf = (session: string) =>
    page.locator('[data-piece="stack"]').filter({
      has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
    });
  const stack = stackOf("s1");
  const removed = page.locator('[data-part="removed"]');
  const unsent = page.locator('[data-part="unsent"]');

  await test.step("Remove asks, and Yes takes the stack away before docket has the remove", async () => {
    await stack.getByRole("button", { name: "Remove", exact: true }).click();

    const question = stack.locator('[data-part="remove-question"]');
    await expect(question).toContainText("Remove s1 from the docket?");
    await question.getByRole("button", { name: "Yes", exact: true }).click();

    await expect(stack).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");
  });

  await test.step("a reload before the remove is sent keeps the stack away", async () => {
    await page.reload();

    await expect(stackOf("s2")).toBeVisible();
    await expect(stack).toHaveCount(0);
    await expect(page.locator("#card-c1, #card-c2")).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");
    expect(removedInLog(), "docket should not have the remove yet").toEqual([]);
  });

  await test.step("a remove whose reply is lost is sent again and logged once", async () => {
    link = "loses the next reply";

    // The page waits up to 10 s between two attempts.
    await expect
      .poll(() => held, { message: "the remove should be sent again", timeout: 30_000 })
      .toBe(1);
    await expect(stack).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");

    deliver();

    await expect(unsent).toHaveCount(0);
    await expect(stack).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(page.locator('[data-part="refused"]')).toHaveCount(0);
    expect(new Set(changes).size, "every attempt should carry the same change id").toBe(1);
    expect(removedInLog(), "one session.removed line for s1").toEqual(["s1"]);
  });
});
