// Browser tests of moving between cards by key: j to the next card, k to the
// previous, in the stack of the card the owner is on. Which card each key
// gives for a model, and the keys ignored in fields or with a modifier, are
// Elm unit tests of cardKeyDecoder; these are the paths through a real page.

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
    { question: "Keep the flag?", options: ["yes", "no"] },
  ]);
  await post("s2", "post-7", [{ question: "Ship it?", options: ["yes", "no"] }]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

const park = (page: Page, card: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name: "park", exact: true });

async function open(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c4")).toContainText("Ship it?");
}

test("j with nothing focused starts at Start here", async ({ page }) => {
  await open(page);

  await page.keyboard.press("j");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("j moves to the next card, k back", async ({ page }) => {
  await open(page);
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("j");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "none");

  await page.keyboard.press("k");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("k moves to the previous card", async ({ page }) => {
  await open(page);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("k");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "none");
});

test("j reaches a parked card", async ({ page }) => {
  await open(page);
  await park(page, "c2").click();
  await expect(place(page, "c2")).toContainText("parked");
  await open(page);
  await expect(place(page, "c2")).toContainText("parked");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("j");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
});

test("k on the first card stays put", async ({ page }) => {
  await open(page);
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("k");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("j on a stack's last card stays put", async ({ page }) => {
  await open(page);
  for (let i = 0; i < 3; i++) await page.keyboard.press("j");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("j");

  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c4")).toHaveAttribute("data-place", "none");
});

test("the card j moves to is scrolled into view", async ({ page }) => {
  await page.setViewportSize({ width: 1000, height: 300 });
  await open(page);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await page.keyboard.press("j");

  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c3")).toBeInViewport();
});

test("j typed in a card's answer field goes into the field", async ({ page }) => {
  await open(page);
  const field = page.locator("#card-c1 textarea");
  await field.focus();
  await expect(place(page, "c1")).toHaveAttribute("data-place", "typing");

  await page.keyboard.type("jk");

  await expect(field).toHaveValue("jk");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "typing");
});
