// Browser test of a held key: an action key acts on its first keydown and
// not on the repeats the browser sends while it is held. Which keys ignore a
// repeat is a table of Elm unit tests of cardKeyDecoder; this is the path
// through a real page, one scenario of the story.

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
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

test("a held letter picks once and its repeat answers nothing", async ({ page }) => {
  const answers: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/answer")) answers.push(r.url());
  });
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.evaluate(() => {
    for (const repeat of [false, true]) {
      document.body.dispatchEvent(
        new KeyboardEvent("keydown", { key: "a", repeat, bubbles: true }),
      );
    }
  });

  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  // A pick on c2 comes after any request the repeat would have sent, so once
  // it has landed, a second answer for c2 would show in the requests.
  await page.keyboard.press("b");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  expect(answers, "only the first keydown and the later b should reach the server").toHaveLength(2);
  expect(answers[0]).toContain("/api/cards/c1/answer");
  expect(answers[1]).toContain("/api/cards/c2/answer");
});
