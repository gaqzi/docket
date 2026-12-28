// Browser test of u: only a browser and a server show that the real keydown
// takes back the last change and moves the focus to the card it was made to.
// When u is ignored (fields, modifiers, a held key) is tested in
// web/tests/Page/KeyboardTest.elm; what an undo restores in
// internal/board/board_test.go; nothing to undo, a sent card, a restart and
// another page id (a reload) in internal/board/board_test.go and internal/server/asks_test.go. u typed in a
// field is a step in e2e/threads/keyboard.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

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
      kind: "story",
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

async function openOnFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("u puts an answered card back and focuses it", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("b");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("u");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});
