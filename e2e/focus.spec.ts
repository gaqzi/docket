// Browser tests of where the owner is on the board: the card with focus is
// marked focused and its stack active, the card with its answer field in
// focus is marked typing, a click on an option leaves its card focused, and
// a filed report restores the focus. Which message each focus event sends,
// the place each model gives a card and the stack's activity are Elm unit
// tests; these are the paths through a real browser's focus. The typing
// test's steps alone prove that a typing card's and a focused card's outline
// shows below it, above the next card.

import { test, expect, Page } from "@playwright/test";
import { cpSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "./server";
import { outlineBelow } from "./outline";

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

const answerField = (page: Page, card: string) => page.locator(`#card-${card} textarea`);

const firstOption = (page: Page, card: string) =>
  page.locator(`#card-${card} .options button`).first();

test("no stack is active before the owner is on a card", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await expect(page.locator("#card-c2")).toContainText("Which title?");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveCount(0);
  await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveCount(0);
});

test("the card the owner tabs into is focused and its stack active", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await park(page, "c2").focus();

  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveText("active");
  await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveCount(0);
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

test("focus moves to another stack's card", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await park(page, "c2").focus();
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");

  await firstOption(page, "c3").focus();

  await expect(page.locator("#card-c3")).toHaveAttribute("data-place", "focused");
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "none");
  await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveText("active");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveCount(0);
});

test("typing in a card's field locks it in and leaving the field ends typing", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await answerField(page, "c1").focus();

  await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "typing");
  await expect(page.locator("#card-c1 [data-part=tag]")).toHaveText("Typing");
  await test.step("a typing card's outline shows below it above the next card", async () => {
    const { seen, want } = await outlineBelow(page, "c1", 1);
    expect(seen, "the row under c1 should be its outline, not c2's ground").toEqual([want]);
  });

  await page.locator("#card-c1").getByRole("button", { name: "9090", exact: true }).focus();

  await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "focused");
  await expect(page.locator("#card-c1 [data-part=tag]")).toHaveCount(0);
  await test.step("a focused card's outline shows below it above the next card", async () => {
    const { seen, want } = await outlineBelow(page, "c1", 2);
    expect(seen, "both rows under c1 should be its outline, not c2's ground").toEqual([want, want]);
  });
});

test("a filed report restores the focus", async ({ page, browser, request }) => {
  await page.goto(`${server.url}/`);
  await park(page, "c2").focus();
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("~");
  await expect(page.locator("#report-text")).toBeFocused();
  await page.keyboard.type("where I was");
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText("Filed r1");

  const answered = await request.post(`${server.url}/api/cards/c1/answer`, {
    headers: { "Docket-Page": "reader" },
    data: { answer: "8080" },
  });
  expect(answered.status(), "answering c1 after filing should succeed").toBe(200);

  const folder = join(server.dir, "reports", "r1");
  const replay = join(server.dir, "replay");
  cpSync(folder, join(replay, "reports", "r1"), { recursive: true });
  const copiedLog = join(replay, "log.jsonl");
  const seq = Number(readFileSync(join(folder, "seq"), "utf8"));
  const logLines = readFileSync(join(server.dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  writeFileSync(copiedLog, logLines.slice(0, seq).join("\n") + "\n");
  const second = await startServer([], copiedLog);
  servers.push(second);
  const agent = await (await browser.newContext()).newPage();
  await agent.goto(`${second.url}/?report=r1`);

  await expect(agent.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await expect(stackOf(agent, "s1").locator('[data-part="active-label"]')).toHaveText("active");
  await expect(agent.locator("#card-c3")).toHaveAttribute("data-place", "none");
  expect(readFileSync(join(folder, "page.json"), "utf8")).toContain("CardFocused");
  expect(readFileSync(copiedLog, "utf8")).toBe(logLines.slice(0, seq).join("\n") + "\n");
});

const focusedColours = [
  { scheme: "dark", line: "rgb(240, 223, 175)", ground: "rgb(79, 79, 79)" },
  { scheme: "light", line: "rgb(17, 17, 17)", ground: "rgb(255, 241, 166)" },
] as const;

for (const { scheme, line, ground } of focusedColours) {
  test(`the focused card is drawn in the focused line and ground in ${scheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${server.url}/`);

    await park(page, "c2").focus();

    const c2 = page.locator("#card-c2");
    await expect(c2).toHaveAttribute("data-place", "focused");
    await expect(c2).toHaveCSS("outline-color", line);
    await expect(c2).toHaveCSS("outline-style", "solid");
    await expect(c2).toHaveCSS("outline-width", "2px");
    await expect(c2).toHaveCSS("background-color", ground);
  });

  test(`an answered or parked card keeps its state and takes the focused outline in ${scheme}`, async ({
    page,
  }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${server.url}/`);
    await page.locator("#card-c1").getByRole("button", { name: "8080 (suggested)" }).click();
    await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "focused");
    await expect(page.locator("#card-c1")).toContainText("Answered");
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
}
