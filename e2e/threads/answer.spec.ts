// That you answer or park a thread, by click or by key, take your last answer
// back and send, and that the session gets each answer you gave.
// The cases: the Elm and Go tests of threads.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { clearOfTheLine, frames, restingY, whollyInView } from "../helpers/screen";
import { session } from "../helpers/session";
import {
  activeLabel, answeredLabel, briefing, countFigure, countLabel, fields, option, park, parkedTag, pick, send, source,
  pressAndHold, sourceLine, stack, thread, type, typedAnswer, use, useButton, whileOn, whileOpen, whileParked, whilePickAnswered,
  whileTypeAnswered, whileTypingIn, withFocus,
} from "./you";

let server: Server;
const servers: Server[] = [];

async function start() {
  server = await startServer();
  servers.push(server);
}

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Asks of a session, each with the first of its options suggested.
const ask = (
  id: string,
  asks: { question: string; options: string[]; why?: string }[],
  from: { source?: string; briefing?: string } = {},
  project = "/work/shop",
) =>
  session(server.url, id, project).asks(
    asks.map((ask) => ({ why: "It is the simplest.", ...ask })),
    from,
  );

test("the session gets every answer you gave, and the other threads stay", async ({ page }) => {
  await start();
  const asking = session(server.url, "s1", "/work/shop");
  await asking.asks(
    [
      {
        question: "Which port?",
        options: ["8080", "9090"],
        recommendation: "Use 8080",
        why: "It is free on every machine.",
      },
      { question: "Which host?", options: ["localhost", "any"] },
    ],
    { source: "story-1", briefing: "The server story waits on c1; the docs carry on.\nCall: kept the default log path." },
  );
  await asking.asks(
    [
      { question: "Keep the old flag?", options: ["yes", "no"] },
      { question: "Rename the package?", options: ["yes", "no"] },
    ],
    { source: "story-2", briefing: "the README" },
  );

  const sent: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/api/threads/")) sent.push(r.url());
  });
  await page.goto(`${server.url}/`);

  const port = thread(page, "Which port?");
  await expect(port).toContainText("Use 8080");
  await expect(port).toContainText("It is free on every machine.");
  await expect(option(port, "8080 (suggested)")).toBeVisible();
  await expect(option(port, "9090")).toBeVisible();
  const story1 = source(page, "story-1");
  const story2 = source(page, "story-2");
  await expect(briefing(story1)).toHaveCount(1);
  await expect(sourceLine(story1)).toHaveText("story-1 · The server story waits on c1; the docs carry on.");
  await expect(briefing(story1).getByText("Call: kept the default log path."), "the whole briefing is open").toBeVisible();
  await expect(story1).not.toContainText("the README");
  await expect(sourceLine(story2)).toHaveText("story-2 · the README");

  await test.step("you pick an option, and the stack counts it as answered", async () => {
    await pick(port, "8080 (suggested)");

    await expect(countFigure(stack(page, "s1"))).toHaveText("1/4");
    await expect(countLabel(stack(page, "s1"))).toHaveText("answered");
  });
  await expect(answeredLabel(port)).toHaveText("Answered");
  await expect(option(port, "8080 (suggested) ✓")).toBeVisible();

  const flag = thread(page, "Keep the old flag?");
  await test.step("you press Enter after your pick, and it is not sent again", async () => {
    // A button you click keeps no focus for Enter to press again.
    await expect(withFocus(port)).toHaveCount(0);

    await page.keyboard.press("Enter");
    // The typed answer comes after any request that Enter would have sent, so
    // once it has landed, a second pick would show in the requests.
    await type(flag, "no, drop it");
    await page.keyboard.press("Enter");

    await expect(answeredLabel(flag)).toHaveText("Answered");
    expect(sent, "c1 and c3 should be answered once each").toEqual([
      `${server.url}/api/threads/c1/answer`,
      `${server.url}/api/threads/c3/answer`,
    ]);
  });
  await expect(typedAnswer(flag)).toHaveText("Typed no, drop it ✓");

  const rename = thread(page, "Rename the package?");
  await park(rename);
  await expect(parkedTag(rename)).toHaveText("parked");

  await test.step("you press Enter after parking a thread, and it is not parked again", async () => {
    await expect(withFocus(rename)).toHaveCount(0);

    await page.keyboard.press("Enter");
    // The send comes after any request that Enter would have sent, so once
    // it has landed, a second park would show in the requests.
    await send(page, 2);

    await expect(port).toHaveCount(0);
    expect(sent, "c4 should be parked once").toEqual([
      `${server.url}/api/threads/c1/answer`,
      `${server.url}/api/threads/c3/answer`,
      `${server.url}/api/threads/c4/park`,
    ]);
  });

  await expect(flag).toHaveCount(0);
  await expect(thread(page, "Which host?")).toBeVisible();
  await expect(rename).toBeVisible();

  expect((await asking.takes())?.text, "the session should get both answers").toBe("c1: a\nc3: no, drop it\n");
  expect(await asking.takes(), "nothing more should wait for the session").toBeUndefined();
});

// A server with one stack of three threads, c1 to c3, each with the ports to
// pick from.
async function startWithPorts() {
  await start();
  await ask(
    "s1",
    ["Which port?", "Which title?", "Keep the flag?"].map((question) => ({ question, options: ["8080", "9090"] })),
  );
}

test("you pick by letter, and go on to the next thread", async ({ page }) => {
  await startWithPorts();
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");
  await page.goto(`${server.url}/`);
  await expect(title).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(port)).toHaveCount(1);

  await page.keyboard.press("b");

  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(option(port, "9090 ✓")).toBeVisible();
  await expect(whileOn(title)).toHaveCount(1);

  await test.step("you park by letter, and go on to the next thread", async () => {
    await page.keyboard.press("p");

    await expect(whileParked(title)).toHaveCount(1);
    await expect(whileOn(flag)).toHaveCount(1);
    await expect(whileOpen(flag)).toHaveCount(1);
  });
});

// A server with one stack of three threads, c1 to c3, each a yes or no.
async function startWithYesOrNo() {
  await start();
  await ask(
    "s1",
    ["Which title?", "Which port?", "Keep the flag?"].map((question) => ({ question, options: ["yes", "no"] })),
  );
}

// Opens the page and moves to the first thread.
async function onTitle(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Which port?")).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(thread(page, "Which title?"))).toHaveCount(1);
}

// What docket holds as a thread's answer, by the thread's id.
async function answerOf(request: APIRequestContext, id: string) {
  const board = await (await request.get(`${server.url}/api/snapshot`)).json();
  const cards = board.sessions.flatMap((x: { cards: { id: string; answer: string }[] }) => x.cards);
  return cards.find((c: { id: string }) => c.id === id)?.answer;
}

const selection = (box: Locator) =>
  box.evaluate((el: HTMLTextAreaElement) => [el.selectionStart, el.selectionEnd]);

test("you type an answer from the keyboard, use it, and go on", async ({ page, request }) => {
  await startWithYesOrNo();
  const title = thread(page, "Which title?");
  const port = thread(page, "Which port?");
  const flag = thread(page, "Keep the flag?");
  await onTitle(page);

  await page.keyboard.press("t");

  await expect(whileTypingIn(title)).toHaveCount(1);
  await expect(fields(title)).toBeFocused();
  await expect(fields(title)).toHaveValue("");

  await test.step("the t you pressed is not typed", async () => {
    await page.keyboard.type("ab");

    await expect(fields(title)).toHaveValue("ab");
  });

  await test.step("you press another thread's option while typing, it is answered, and your text stays without the cursor", async () => {
    await pressAndHold(option(port, "no"));
    await page.mouse.up();

    await expect(whilePickAnswered(port)).toHaveCount(1);
    await expect(option(port, "no ✓")).toBeVisible();
    await expect(whileOn(flag)).toHaveCount(1);
    await expect(withFocus(title)).toHaveCount(0);
    await expect(fields(title)).toHaveValue("ab");
    await page.keyboard.press("u");
    await expect(whileOpen(port)).toHaveCount(1);
    await page.keyboard.press("k");
    await expect(whileOn(title)).toHaveCount(1);
    await page.keyboard.press("t");
    await expect(fields(title)).toBeFocused();
  });

  await test.step("you press Enter, your answer is used, and you go on", async () => {
    await page.keyboard.press("Enter");

    await expect(whileTypeAnswered(title)).toHaveCount(1);
    await expect(whileOn(port)).toHaveCount(1);
  });

  await test.step("you move with k and j again", async () => {
    await page.keyboard.press("k");

    await expect(whileOn(title)).toHaveCount(1);
    await page.keyboard.press("j");
    await expect(whileOn(port)).toHaveCount(1);
  });

  await test.step("you press Use while typing and release it elsewhere, and are still typing", async () => {
    await fields(port).fill("Ledger");

    await pressAndHold(useButton(port));
    await page.mouse.move(1, 1);
    await page.mouse.up();
    await frames(page, 6);

    await expect(whileOpen(port)).toHaveCount(1);
    await expect(fields(port)).toBeFocused();
    await expect(fields(port)).toHaveValue("Ledger");
  });

  await test.step("you press Use while typing and hold it, and your typed answer is used", async () => {
    await pressAndHold(useButton(port));
    await page.mouse.up();

    await expect(typedAnswer(port)).toHaveText("Typed Ledger ✓");
    await expect(withFocus(port)).toHaveCount(0);
    await page.keyboard.press("u");
    await expect(whileOpen(port)).toHaveCount(1);
  });

  await test.step("you press an option while typing and hold it, and that option is the answer", async () => {
    await fields(port).fill("Ledger");

    await pressAndHold(option(port, "no"));
    await page.mouse.up();

    await expect(whilePickAnswered(port)).toHaveCount(1);
    await expect(option(port, "no ✓")).toBeVisible();
    await expect(withFocus(port)).toHaveCount(0);
    await page.keyboard.press("u");
    await expect(whileOpen(port)).toHaveCount(1);
  });

  await test.step("you click Use, your typed answer is used, and you go on", async () => {
    await fields(port).fill("Ledger\nor Journal");

    await use(port);

    await expect(whileTypeAnswered(port)).toHaveCount(1);
    await expect(whileOn(flag)).toHaveCount(1);
    await expect
      .poll(() => answerOf(request, "c2"), "GET /api/snapshot should show c2 answered with Ledger, a newline and or Journal")
      .toBe("Ledger\nor Journal");
    await expect(typedAnswer(port)).toHaveCSS("white-space", "pre-wrap");
    await expect(typedAnswer(port), "the break falls between Ledger and or Journal").toHaveText("Typed Ledger\nor Journal ✓", { useInnerText: true });
    const lines = await typedAnswer(port).evaluate((el) => {
      const r = document.createRange();
      r.selectNodeContents(el);
      return new Set(Array.from(r.getClientRects()).map((x) => Math.round(x.top))).size;
    });
    expect(lines, "the typed answer shows on exactly two lines").toBe(2);
  });

  // The first typed answer is drawn on the thread, which redraws the actions row
  // and drops the focus by itself, so only a second Use shows where the click
  // leaves it.
  await test.step("you click Use a second time, and the thread keeps no focus", async () => {
    // An answered thread shows its field only while you are on it.
    await page.keyboard.press("k");
    await expect(whileOn(port)).toHaveCount(1);
    // The focused field takes the old answer back on its next frame, which
    // would move the cursor past what is filled in before that.
    await fields(port).focus();
    await expect(fields(port)).toHaveValue("Ledger\nor Journal");
    await fields(port).fill("Journal");

    await use(port);

    await expect(typedAnswer(port)).toHaveText("Typed Journal ✓");
    await expect(whileOn(flag)).toHaveCount(1);
    await expect(withFocus(port)).toHaveCount(0);
  });
});

test("you open an answer you typed, and change it", async ({ page, request }) => {
  await startWithYesOrNo();
  const title = thread(page, "Which title?");
  const port = thread(page, "Which port?");
  await onTitle(page);
  await page.keyboard.press("t");
  await expect(fields(title)).toBeFocused();
  await fields(title).fill("Ledger\nor Journal");
  await page.keyboard.press("Enter");
  await expect(whileOn(port)).toHaveCount(1);
  await expect.soft(typedAnswer(title), "the typed answer shows a pointer under a mouse").toHaveCSS("cursor", "pointer");

  await typedAnswer(title).click();

  await expect(fields(title)).toHaveValue("Ledger\nor Journal");
  await expect(fields(title)).toBeFocused();
  await expect.poll(() => selection(fields(title)), "the cursor is after the last letter").toEqual([17, 17]);
  await page.keyboard.type(" (or both)");
  await page.keyboard.press("Enter");
  await expect
    .poll(() => answerOf(request, "c1"), "GET /api/snapshot should show c1 answered with the changed text")
    .toBe("Ledger\nor Journal (or both)");
  await expect(whileOn(port)).toHaveCount(1);

  await test.step("you press t, and your text is back with the cursor after its last letter", async () => {
    await page.keyboard.press("k");
    await expect(whileOn(title)).toHaveCount(1);
    await expect(fields(title)).toHaveValue("");

    await page.keyboard.press("t");

    await expect(fields(title)).toHaveValue("Ledger\nor Journal (or both)");
    await expect(fields(title)).toBeFocused();
    await expect.poll(() => selection(fields(title))).toEqual([27, 27]);
  });

  await test.step("you click in the field, and your text is back with the cursor in it", async () => {
    // Sending the text unchanged empties the field again.
    await page.keyboard.press("Enter");
    await expect(whileOn(port)).toHaveCount(1);
    await page.keyboard.press("k");
    await expect(fields(title)).toHaveValue("");

    await fields(title).click();

    await expect(fields(title)).toHaveValue("Ledger\nor Journal (or both)");
    await expect(fields(title)).toBeFocused();
  });
});

test("Escape leaves the field and keeps your text", async ({ page }) => {
  await startWithYesOrNo();
  const title = thread(page, "Which title?");
  await onTitle(page);
  await page.keyboard.press("t");
  await expect(whileTypingIn(title)).toHaveCount(1);
  await page.keyboard.type("Ledg");

  await page.keyboard.press("Escape");

  await expect(whileOn(title)).toHaveCount(1);
  await expect(whileOpen(title)).toHaveCount(1);
  await expect(fields(title)).toHaveValue("Ledg");
  await page.keyboard.press("j");
  await expect(whileOn(thread(page, "Which port?"))).toHaveCount(1);
});

const portAndTitle = [
  { question: "Which port?", options: ["8080", "9090"] },
  { question: "Which title?", options: ["yes", "no"] },
];

test("you take back your last answer, and are on that thread again", async ({ page }) => {
  await start();
  await ask("s1", portAndTitle);
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  await page.goto(`${server.url}/`);
  await expect(title).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(port)).toHaveCount(1);
  await page.keyboard.press("b");
  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(whileOn(title)).toHaveCount(1);

  await page.keyboard.press("u");

  await expect(whileOpen(port)).toHaveCount(1);
  await expect(whileOn(port)).toHaveCount(1);
});

// Opens a docket of its own with three stacks in one project, one below the
// other: s1's thread, taller than the window, then s2's and s3's.
async function openThreeStacks(page: Page) {
  await start();
  for (const [id, question, why] of [
    ["s1", "Which user?", "MMMMMMM ".repeat(500)],
    ["s2", "Which port?", "It is the simplest."],
    ["s3", "Ship it?", "It is the simplest."],
  ]) {
    await ask(id, [{ question, options: ["yes", "no"], why }]);
  }
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Ship it?")).toHaveCount(1);
}

// Opens the page, moves to the first thread and picks 8080, which goes on to
// the next.
async function answeredFirst(page: Page) {
  const port = thread(page, "Which port?");
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Ship it?")).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(port)).toHaveCount(1);
  await page.keyboard.press("a");
  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(whileOn(thread(page, "Which title?"))).toHaveCount(1);
}

test("you send one stack by key, and are shown the thread you go on to", async ({ page }) => {
  await test.step("you send the stack you are on, and only its session gets its answers", async () => {
    await start();
    await ask("s1", portAndTitle);
    await ask("s2", [{ question: "Ship it?", options: ["yes", "no"] }], { source: "post-7", briefing: "the post" }, "/work/blog");
    const port = thread(page, "Which port?");
    const ship = thread(page, "Ship it?");
    await answeredFirst(page);
    await page.keyboard.press("l");
    await page.keyboard.press("j");
    await expect(whileOn(ship)).toHaveCount(1);
    await page.keyboard.press("a");
    await expect(whilePickAnswered(ship)).toHaveCount(1);
    await page.keyboard.press("h");
    await page.keyboard.press("j");
    await expect(whileOn(port)).toHaveCount(1);

    await page.keyboard.press("Shift+S");

    await expect(port).toHaveCount(0);
    expect((await session(server.url, "s1", "/work/shop").takes())?.text, "s1 should get its answers").toBe("c1: a\n");
    expect(await session(server.url, "s2", "/work/blog").takes(), "s2 should have nothing sent").toBeUndefined();
    await expect(whilePickAnswered(ship)).toHaveCount(1);
  });

  await test.step("you send a finished stack, and are shown the next stack's briefing from below the window, active and wholly in view", async () => {
    await openThreeStacks(page);
    const user = thread(page, "Which user?");
    const port = thread(page, "Which port?");
    const next = briefing(stack(page, "s3"));
    await page.keyboard.press("j");
    await page.keyboard.press("j");
    await expect(whileOn(user)).toHaveCount(1);
    await page.keyboard.press("l");
    await page.keyboard.press("j");
    await expect(whileOn(port)).toHaveCount(1);
    const taken = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.ok(),
    );
    await page.keyboard.press("a");
    await expect(whilePickAnswered(port)).toHaveCount(1);
    // The docket showing the answer may still scroll the page to that thread.
    await taken;
    await page.waitForResponse(
      (r) => r.url().includes("/api/snapshot"),
    );
    await frames(page, 6);
    await restingY(page);
    await page.evaluate(() => window.scrollTo(0, 0));
    await restingY(page, 10);
    const below = await next.evaluate((el) => ({ top: el.getBoundingClientRect().top, window: window.innerHeight }));
    expect(below.top, "the briefing over c3 should start below the window").toBeGreaterThan(below.window);

    await page.keyboard.press("Shift+S");

    await expect(port).toHaveCount(0);
    await expect(whileOn(next)).toHaveCount(1);
    await expect(activeLabel(stack(page, "s3"))).toHaveText("active");
    await expect
      .poll(() => whollyInView(next), { message: "the briefing over c3 should be wholly in view" })
      .toBe(true);
    await expect
      .poll(() => clearOfTheLine(next), { message: "the briefing over c3 should be clear of the line at the bottom" })
      .toBe(true);
  });
});
