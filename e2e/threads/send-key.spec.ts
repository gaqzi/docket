// Browser test of Shift+S: only a browser and a server show that the real
// keydown sends the focused card's stack and no other, so that the session's
// claim returns it, and only a browser shows that the card the send makes
// active, in a next stack below the window, ends wholly in view once the sent
// stack has left. When Shift+S gives nothing (s alone, nothing answered, a
// parked card only, fields and modifiers), a stack of two sources, which card a
// send makes active or leaves alone, by key or by click, and whether it scrolls
// are tested in web/tests (the elm tests); what a send takes and a claim carries
// in internal/board/board_test.go, and no undo of a sent card in
// internal/board/board_test.go. S typed in a field is a step in
// e2e/threads/keyboard.spec.ts.

import { test, expect, Page, APIRequestContext } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/bar";
import { frames, restingY } from "../helpers/frames";

let server: Server;
const servers: Server[] = [];

async function post(request: APIRequestContext, data: object) {
  const posted = await request.post(`${server.url}/api/asks`, { data });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  await post(request, {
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
  });
  await post(request, {
    session: "s2",
    project: "/work/blog",
    source: "post-7",
    kind: "story",
    briefing: "the post",
    asks: [
      {
        question: "Ship it?",
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      },
    ],
  });
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

const edges = (page: Page, card: string) =>
  place(page, card).evaluate((el) => {
    const r = el.getBoundingClientRect();
    return { top: r.top, bottom: r.bottom, window: window.innerHeight };
  });

const whollyInView = async (page: Page, card: string) => {
  const e = await edges(page, card);
  return e.top >= (await barBottom(page)) - 0.5 && e.bottom <= e.window;
};

// Opens a board of its own with three stacks in one lane, one below the other:
// s1's card c1, taller than the window, then s2's c2 and s3's c3.
async function openThreeStacks(page: Page, request: APIRequestContext) {
  server = await startServer();
  servers.push(server);
  for (const [session, question, why] of [
    ["s1", "Which user?", "MMMMMMM ".repeat(500)],
    ["s2", "Which port?", "It is the simplest."],
    ["s3", "Ship it?", "It is the simplest."],
  ]) {
    await post(request, {
      session,
      project: "/work/shop",
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: [{ question, options: ["yes", "no"], recommendation: "yes", why }],
    });
  }
  await page.goto(`${server.url}/`);
  await expect(place(page, "c3")).toContainText("Ship it?");
}

async function claim(request: APIRequestContext, session: string) {
  return request.post(`${server.url}/api/sessions/${session}/claim`);
}

// Opens the page, moves to c1 and picks 8080, which moves on to c2.
async function answeredFirst(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c3")).toContainText("Ship it?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
}

test("Shift+S sends the focused card's stack only and shows the card it moves on to", async ({
  page,
  request,
}) => {
  await test.step("only the focused card's stack is sent and claimed", async () => {
    await answeredFirst(page);
    await page.keyboard.press("l");
    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("a");
    await expect(place(page, "c3")).toHaveAttribute("data-state", "answered, picked");
    await page.keyboard.press("h");
    await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

    await page.keyboard.press("Shift+S");

    await expect(place(page, "c1")).toHaveCount(0);
    const claimed = await claim(request, "s1");
    expect(claimed.status(), "s1's claim should return the batch").toBe(200);
    expect((await claimed.json()).text).toBe("c1: a\n");
    const other = await claim(request, "s2");
    expect(other.status(), "s2 should have nothing sent").toBe(204);
    await expect(place(page, "c3")).toHaveAttribute("data-state", "answered, picked");
  });

  await test.step("a send of a finished stack shows the next stack's card, below the window, active and wholly in view", async () => {
    await openThreeStacks(page, request);
    await page.keyboard.press("j");
    await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("l");
    await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
    const taken = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.ok(),
    );
    await page.keyboard.press("a");
    await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
    // The board showing the answer may still scroll the page to c2.
    await taken;
    await page.waitForResponse(
      (r) => r.url().includes("/api/board"),
    );
    await frames(page, 6);
    await restingY(page);
    await page.evaluate(() => window.scrollTo(0, 0));
    await restingY(page, 10);
    const below = await edges(page, "c3");
    expect(below.top, "c3 should start below the window").toBeGreaterThan(below.window);

    await page.keyboard.press("Shift+S");

    await expect(place(page, "c2")).toHaveCount(0);
    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect(page.locator('#stack-s3 [data-part="active-label"]')).toHaveText("active");
    await expect
      .poll(() => whollyInView(page, "c3"), { message: "c3 should be wholly in view" })
      .toBe(true);
  });
});
