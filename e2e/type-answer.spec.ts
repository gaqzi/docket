// Browser tests of typing an answer from the keyboard: t puts the cursor in
// the focused card's field, Enter uses the typed answer and moves on, Escape
// leaves the field with its text. Which message t and Escape give for a model,
// and their being ignored in fields, with a modifier or with nothing focused,
// are Elm unit tests of cardKeyDecoder; these are the paths through a real
// page.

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
          question: "Which title?",
          options: ["Docket", "Queue"],
          recommendation: "Docket",
          why: "It is the simplest.",
        },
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
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const field = (page: Page, id: string) => card(page, id).getByRole("textbox");

async function focusFirst(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c2")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("t puts the cursor in the focused card's field", async ({ page }) => {
  await focusFirst(page);

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(field(page, "c1")).toBeFocused();
  await expect(field(page, "c1")).toHaveValue("");
});

test("Enter uses the typed answer and moves on", async ({ page }) => {
  await focusFirst(page);
  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.type("Ledger");

  await page.keyboard.press("Enter");

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, typed");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
});

test("Escape leaves the field and keeps the text", async ({ page }) => {
  await focusFirst(page);
  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.type("Ledg");

  await page.keyboard.press("Escape");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(card(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(field(page, "c1")).toHaveValue("Ledg");
  await page.keyboard.press("j");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
});

test("the t that starts typing is not typed into the field", async ({ page }) => {
  await focusFirst(page);

  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.type("ab");

  await expect(field(page, "c1")).toHaveValue("ab");
});

test("Enter on blank text sends nothing and stays in the field", async ({ page }) => {
  const answers: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/answer")) answers.push(r.url());
  });
  await focusFirst(page);
  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.type("  ");

  await page.keyboard.press("Enter");
  // An answer to c1 comes after any request the blank Enter would have sent,
  // so once it has landed, a request for it would show in the requests.
  await page.keyboard.type("Ledger");
  await page.keyboard.press("Enter");

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, typed");
  expect(answers, "only the answer to c1 with text should reach the server").toHaveLength(1);
  expect(answers[0]).toContain("/api/cards/c1/answer");
});

test("after Enter the move keys work again", async ({ page }) => {
  await focusFirst(page);
  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.type("Ledger");
  await page.keyboard.press("Enter");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("k");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("j");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
});

test("clicking Use answers the card and leaves focus where it was", async ({ page }) => {
  await focusFirst(page);
  await field(page, "c1").fill("Ledger");

  await card(page, "c1").getByRole("button", { name: "Use", exact: true }).click();

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, typed");
  await expect(card(page, "c2")).not.toHaveAttribute("data-place", "focused");
});
