// Browser tests of parking the focused card with p: the card is put off, as
// its Later button does, and focus moves on to the next card. Which message p
// gives for a model, and its being ignored in fields, with a modifier or with
// nothing focused, are Elm unit tests of cardKeyDecoder; these are the paths
// through a real page.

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

test("p parks the focused card and moves on", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("p");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "parked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "open");
});

test("p parks nothing when no card is focused", async ({ page }) => {
  const parks: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/later")) parks.push(r.url());
  });
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");

  await page.keyboard.press("p");
  // A park on c1 comes after any request the first p would have sent, so once
  // it has landed, a park for another card would show in the requests or on
  // the board.
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("p");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "parked");
  expect(parks, "only the park on c1 should reach the server").toHaveLength(1);
  expect(parks[0]).toContain("/api/cards/c1/later");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "open");
});
