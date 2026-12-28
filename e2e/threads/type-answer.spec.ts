// Browser tests of typing an answer from the keyboard and of editing a typed
// one: only a browser shows that t puts the cursor in the focused card's field
// without typing itself there, that Enter, Escape and Use leave the cursor and
// the focus where the page says, and that a used two-line answer keeps its new
// line on the server and shows on two lines in its chip. It alone proves that a
// click on the chip of another card puts the typed text back in that card's box
// with the cursor after its last letter, that the changed text reaches the
// server, that t and a click on the box put it back too, and that the chip
// shows a pointer. Which message t and Escape give for a model, when they are
// ignored, and what a typed or blank answer does to the focus and the requests
// are tested in web/tests/Page/KeyboardTest.elm; what t, the chip and the box
// put in the box for each state of a card in web/tests/Page/KeyboardTest.elm,
// web/tests/Threads/AnswerTest.elm and web/tests/Threads/StackAndCardTest.elm,
// and the chip's view in web/tests/Threads/CardViewTest.elm.
// Shift+Enter in the field is e2e/threads/answer-field.spec.ts; other keys typed in a
// field are in e2e/threads/keyboard.spec.ts. The step on a second Use click alone proves
// that a Use click on a card already answered by typing leaves no browser focus
// on it.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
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
      asks: ["Which title?", "Which port?", "Keep the flag?"].map((question) => ({
        question,
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      })),
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const field = (page: Page, id: string) => card(page, id).getByRole("textbox");

const chip = (page: Page, id: string) => card(page, id).locator("div.chip-typed");

async function answerOf(request: APIRequestContext, id: string) {
  const board = await (await request.get(`${server.url}/api/board`)).json();
  const cards = board.sessions.flatMap((x: { cards: { id: string; answer: string }[] }) => x.cards);
  return cards.find((c: { id: string }) => c.id === id)?.answer;
}

const selection = (box: Locator) =>
  box.evaluate((el: HTMLTextAreaElement) => [el.selectionStart, el.selectionEnd]);

async function focusFirst(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c2")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("t puts the cursor in the focused card's field", async ({ page, request }) => {
  await focusFirst(page);

  await page.keyboard.press("t");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(field(page, "c1")).toBeFocused();
  await expect(field(page, "c1")).toHaveValue("");

  await test.step("the t is not typed", async () => {
    await page.keyboard.type("ab");

    await expect(field(page, "c1")).toHaveValue("ab");
  });

  await test.step("Enter uses the typed answer and moves on", async () => {
    await page.keyboard.press("Enter");

    await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, typed");
    await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  });

  await test.step("the move keys work again", async () => {
    await page.keyboard.press("k");

    await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("j");
    await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  });

  await test.step("Use answers a typed card and moves on", async () => {
    await field(page, "c2").fill("Ledger\nor Journal");

    await card(page, "c2").getByRole("button", { name: "Use", exact: true }).click();

    await expect(card(page, "c2")).toHaveAttribute("data-state", "answered, typed");
    await expect(card(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect
      .poll(() => answerOf(request, "c2"), "GET /api/board should show c2 answered with Ledger, a newline and or Journal")
      .toBe("Ledger\nor Journal");
    await expect(chip(page, "c2")).toHaveCSS("white-space", "pre-wrap");
    await expect(chip(page, "c2"), "the break falls between Ledger and or Journal").toHaveText("Typed Ledger\nor Journal ✓", { useInnerText: true });
    const lines = await chip(page, "c2").evaluate((el) => {
      const r = document.createRange();
      r.selectNodeContents(el);
      return new Set(Array.from(r.getClientRects()).map((x) => Math.round(x.top))).size;
    });
    expect(lines, "the typed chip shows the answer on exactly two lines").toBe(2);
  });

  // The first typed answer adds the chip, which redraws the actions row and
  // drops the focus by itself, so only a second Use shows where the click leaves it.
  await test.step("a second Use click on c2 leaves no focus on it", async () => {
    // An answered card shows its field only while the owner is on it.
    await page.keyboard.press("k");
    await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
    await field(page, "c2").fill("Journal");

    await card(page, "c2").getByRole("button", { name: "Use", exact: true }).click();

    await expect(card(page, "c2").locator(".chip-typed")).toContainText("Journal");
    await expect(card(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect(page.locator("#card-c2:focus-within")).toHaveCount(0);
  });
});

test("a click on another card's typed chip edits the answer", async ({ page, request }) => {
  await focusFirst(page);
  await page.keyboard.press("t");
  await expect(field(page, "c1")).toBeFocused();
  await field(page, "c1").fill("Ledger\nor Journal");
  await page.keyboard.press("Enter");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect.soft(chip(page, "c1"), "the chip shows a pointer under a mouse").toHaveCSS("cursor", "pointer");

  await chip(page, "c1").click();

  await expect(field(page, "c1")).toHaveValue("Ledger\nor Journal");
  await expect(field(page, "c1")).toBeFocused();
  await expect.poll(() => selection(field(page, "c1")), "the cursor is after the last letter").toEqual([17, 17]);
  await page.keyboard.type(" (or both)");
  await page.keyboard.press("Enter");
  await expect
    .poll(() => answerOf(request, "c1"), "GET /api/board should show c1 answered with the changed text")
    .toBe("Ledger\nor Journal (or both)");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");

  await test.step("t puts the text back with the cursor after its last letter", async () => {
    await page.keyboard.press("k");
    await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
    await expect(field(page, "c1")).toHaveValue("");

    await page.keyboard.press("t");

    await expect(field(page, "c1")).toHaveValue("Ledger\nor Journal (or both)");
    await expect(field(page, "c1")).toBeFocused();
    await expect.poll(() => selection(field(page, "c1"))).toEqual([27, 27]);
  });

  await test.step("a click on the box puts the text back and keeps the cursor in it", async () => {
    // Sending the text unchanged empties the box again.
    await page.keyboard.press("Enter");
    await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("k");
    await expect(field(page, "c1")).toHaveValue("");

    await field(page, "c1").click();

    await expect(field(page, "c1")).toHaveValue("Ledger\nor Journal (or both)");
    await expect(field(page, "c1")).toBeFocused();
  });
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
