// Browser tests of the order the open page keeps: a lane, stack or card that
// appears while the page is open goes after every one of its kind already
// shown, so the card the owner is answering does not move. Each test opens
// the same background: s2 of /work/till and s5 of /work/shop are answered
// and sent, then s1 of /work/shop has two cards of two sources. The three
// that stay black-box are the first lane, the stack and the card scenario;
// the other three (a lane after every lane, l and j in shown order) are here
// because the story names them, and the order itself is also an Elm unit test.

import { test, expect, Locator, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeEach(async ({ page }) => {
  server = await startServer();
  await post(page, "s2", "/work/till", "Which title?", "copy"); // c1
  await post(page, "s5", "/work/shop", "Which tag?", "release"); // c2
  await post(page, "s1", "/work/shop", "Which port?", "build"); // c3
  await post(page, "s1", "/work/shop", "Which host?", "deploy"); // c4
  await page.goto(`${server.url}/`);
  await sendStack(page, "s2", "c1");
  await sendStack(page, "s5", "c2");
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Which port?");
  await expect(page.locator("#card-c1")).toHaveCount(0);
  await expect(page.locator("#card-c2")).toHaveCount(0);
});

test.afterEach(() => {
  server?.stop();
});

async function post(page: Page, session: string, project: string, question: string, source: string) {
  const posted = await page.request.post(`${server.url}/api/asks`, {
    data: {
      session,
      project,
      source,
      briefing: `the ${source} step: ${question}`,
      asks: [{ question, options: ["yes", "no"], recommendation: "yes", why: "It is the simplest." }],
    },
  });
  expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
}

const stackOf = (page: Page, session: string) =>
  page.locator('[data-piece="stack"]', {
    has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
  });

async function sendStack(page: Page, session: string, card: string) {
  await page.locator(`#card-${card}`).getByRole("button", { name: "yes (suggested)" }).click();
  await stackOf(page, session).getByRole("button", { name: "Send 1 answer" }).click();
  await expect(page.locator(`#card-${card}`)).toHaveCount(0);
}

const lane = (page: Page, project: string) =>
  page.locator('[data-piece="board"]', {
    has: page.locator('[data-part="project"]', {
      hasText: new RegExp(`^${project.replace(/\//g, "\\/")}$`),
    }),
  });

// Puts the owner on a card whatever order the page shows: into its field, then Escape.
async function focusCard(page: Page, card: string) {
  await page.locator(`#card-${card} textarea`).click();
  await page.keyboard.press("Escape");
  await expect(page.locator(`#card-${card}`)).toHaveAttribute("data-place", "focused");
}

async function shown(page: Page, card: string, question: string) {
  await expect(page.locator(`#card-${card}`)).toContainText(question);
}

async function lanesLeftToRight(page: Page): Promise<string[]> {
  return page.locator('[data-piece="board"]').evaluateAll((els) =>
    els
      .map((el) => {
        const r = el.getBoundingClientRect();
        return {
          name: el.querySelector('[data-part="project"]')!.textContent!,
          top: Math.round(r.top),
          left: r.left,
        };
      })
      .sort((a, b) => a.top - b.top || a.left - b.left)
      .map((e) => e.name),
  );
}

async function stacksTopToBottom(lane: Locator): Promise<string[]> {
  return lane.locator('[data-piece="stack"]').evaluateAll((els) =>
    els
      .map((el) => ({
        name: el.querySelector('[data-part="session"]')!.textContent!,
        top: el.getBoundingClientRect().top,
      }))
      .sort((a, b) => a.top - b.top)
      .map((e) => e.name),
  );
}

async function cardsTopToBottom(stack: Locator): Promise<string[]> {
  return stack.locator('[data-piece="card"]').evaluateAll((els) =>
    els
      .map((el) => ({ id: el.id.replace("card-", ""), top: el.getBoundingClientRect().top }))
      .sort((a, b) => a.top - b.top)
      .map((e) => e.id),
  );
}

async function sourcesTopToBottom(stack: Locator): Promise<string[]> {
  return stack.locator('[data-part="source"]').evaluateAll((els) =>
    els
      .map((el) => ({
        name: el.querySelector("span")!.textContent!,
        top: el.getBoundingClientRect().top,
      }))
      .sort((a, b) => a.top - b.top)
      .map((e) => e.name),
  );
}

test("a lane that comes back opens right of the lane shown", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 900 });

  await post(page, "s2", "/work/till", "Which subtitle?", "copy"); // c5
  await shown(page, "c5", "Which subtitle?");

  expect(await lanesLeftToRight(page)).toEqual(["/work/shop", "/work/till"]);
});

test("a lane that comes back opens after every lane shown", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 900 });
  await post(page, "s4", "/work/cafe", "Keep the flag?", "flags"); // c5
  await shown(page, "c5", "Keep the flag?");

  await post(page, "s2", "/work/till", "Which subtitle?", "copy"); // c6
  await shown(page, "c6", "Which subtitle?");

  expect(await lanesLeftToRight(page)).toEqual(["/work/shop", "/work/cafe", "/work/till"]);
});

test("l walks the lanes in the order they are shown", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 900 });
  await post(page, "s2", "/work/till", "Which subtitle?", "copy"); // c5
  await shown(page, "c5", "Which subtitle?");
  await focusCard(page, "c3");

  await page.keyboard.press("l");

  await expect(page.locator("#card-c5")).toHaveAttribute("data-place", "focused");
});

test("a stack that comes back opens below every stack shown in its lane", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 900 });

  await post(page, "s5", "/work/shop", "Which tag now?", "release"); // c5
  await shown(page, "c5", "Which tag now?");

  expect(await stacksTopToBottom(lane(page, "/work/shop"))).toEqual(["s1", "s5"]);
});

test("a card of an earlier source opens below every card shown in its stack", async ({ page }) => {
  await post(page, "s1", "/work/shop", "Which branch?", "build"); // c5
  await shown(page, "c5", "Which branch?");

  const s1 = stackOf(page, "s1");
  expect(await cardsTopToBottom(s1)).toEqual(["c3", "c4", "c5"]);
  expect(await sourcesTopToBottom(s1)).toEqual(["build", "deploy", "build"]);
});

test("j walks a stack's cards in the order they are shown", async ({ page }) => {
  await post(page, "s1", "/work/shop", "Which branch?", "build"); // c5
  await shown(page, "c5", "Which branch?");
  await focusCard(page, "c4");

  await page.keyboard.press("j");

  await expect(page.locator("#card-c5")).toHaveAttribute("data-place", "focused");
});

test("a card of an earlier source starts its own group under its own briefing", async ({ page }) => {
  await post(page, "s1", "/work/shop", "Which branch?", "build"); // c5
  await shown(page, "c5", "Which branch?");

  const groups = stackOf(page, "s1").locator('[data-part="source"]');
  await expect(groups).toHaveCount(3);
  await expect(groups.nth(0)).toContainText("the build step: Which port?");
  await expect(groups.nth(0).locator("#card-c3")).toHaveCount(1);
  await expect(groups.nth(2)).toContainText("the build step: Which branch?");
  await expect(groups.nth(2).locator("#card-c5")).toHaveCount(1);
});
