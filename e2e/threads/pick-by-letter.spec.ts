// Browser test of acting on the focused card by key: only a browser and a
// server show that b picks through the server and p parks, each moving focus
// on. Which message each letter gives for a model (every letter, one past the
// last option, an answered card, a held key, fields and modifiers) and when p
// does nothing are tested in web/tests/Page/KeyboardTest.elm; the eighth
// option's missing keycap in web/tests/Threads/AnswerTest.elm.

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
      asks: ["Which port?", "Which title?", "Keep the flag?"].map((question) => ({
        question,
        options: ["8080", "9090"],
        recommendation: "8080",
        why: "It is the simplest.",
      })),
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

  await test.step("p parks the card and moves on", async () => {
    await page.keyboard.press("p");

    await expect(place(page, "c2")).toHaveAttribute("data-state", "parked");
    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect(place(page, "c3")).toHaveAttribute("data-state", "open");
  });
});
