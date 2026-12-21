// Browser tests of where the owner is on the board: the card with focus is
// marked focused and its stack active, a click on the board's ground leaves it
// so, a click on an option moves it on to the next card, and the focused card is
// drawn in the focused line and ground over its answered or parked state. They
// alone prove these through a real browser's focus and computed colours, in
// the dark scheme.
//
// Which message each focus event sends, the place each model gives a card, the
// stack's activity and that no stack is active before a card is focused are
// tested in web/tests/MainTest.elm. The light scheme's values and the focused
// rules' variables are tested in internal/server/styleguide_test.go. Typing in
// a card's field is a step in e2e/keyboard.spec.ts. Replaying the focus
// messages from a report is tested in web/tests/ReporterTest.elm, and
// restoring a filed report's focus end to end in e2e/reporter.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const post = async (
    session: string,
    project: string,
    source: string,
    asks: { question: string; options: string[] }[],
  ) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project,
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
  await post("s1", "/work/shop", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?", options: ["yes", "no"] },
  ]);
  await post("s3", "/work/blog", "post-7", [
    { question: "Keep the flag?", options: ["yes", "no"] },
  ]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

function stackOf(page: Page, session: string) {
  return page.locator('[data-piece="stack"]', {
    has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
  });
}

const park = (page: Page, card: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name: "park", exact: true });

const firstOption = (page: Page, card: string) =>
  page.locator(`#card-${card} .options button`).first();

test("the card the owner tabs into is focused and its stack active", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await park(page, "c2").focus();

  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveText("active");
  await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveCount(0);

  await test.step("focus moves to another stack's card", async () => {
    await firstOption(page, "c3").focus();

    await expect(page.locator("#card-c3")).toHaveAttribute("data-place", "focused");
    await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "none");
    await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveText("active");
    await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveCount(0);
  });
});

test("focus stays on the card when the owner clicks the board's ground", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await park(page, "c2").focus();
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");

  await page.mouse.click(1, 1);

  await expect(park(page, "c2")).not.toBeFocused();
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveText("active");
});

test("an answered or parked card keeps its state and takes the focused outline", async ({ page }) => {
  const line = "rgb(240, 223, 175)";
  const ground = "rgb(79, 79, 79)";
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(`${server.url}/`);

  await test.step("a plain focused card's line and ground", async () => {
    await park(page, "c2").focus();

    const c2 = page.locator("#card-c2");
    await expect(c2).toHaveAttribute("data-place", "focused");
    await expect(c2).toHaveCSS("outline-color", line);
    await expect(c2).toHaveCSS("outline-style", "solid");
    await expect(c2).toHaveCSS("outline-width", "2px");
    await expect(c2).toHaveCSS("background-color", ground);
  });

  await page.locator("#card-c1").getByRole("button", { name: "8080 (suggested)" }).click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await park(page, "c2").click();
  await expect(page.locator("#card-c2")).toContainText("parked");

  await firstOption(page, "c1").focus();

  const c1 = page.locator("#card-c1");
  await expect(c1).toHaveAttribute("data-state", "answered, picked");
  await expect(c1).toHaveAttribute("data-place", "focused");
  await expect(c1).toHaveCSS("outline-color", line);
  await expect(c1).toHaveCSS("outline-style", "solid");
  await expect(c1).toHaveCSS("outline-width", "2px");

  await page.locator("#card-c2").locator("button").first().focus();

  const c2 = page.locator("#card-c2");
  await expect(c2).toHaveAttribute("data-state", "parked");
  await expect(c2).toHaveAttribute("data-place", "focused");
  await expect(c2).toHaveCSS("outline-color", line);
  await expect(c2).toHaveCSS("outline-style", "solid");
  await expect(c2).toHaveCSS("outline-width", "2px");
});
