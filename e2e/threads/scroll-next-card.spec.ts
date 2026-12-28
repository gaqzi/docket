// Browser test of where docket scrolls the page when it moves the owner to a
// card, and whether it glides there. Layout, scrolling and motion are seen only
// by a browser, so this spec alone proves them: a card below the window ends
// wholly in view, a card taller than the window shows its top, a card
// already wholly in view does not move the page, and the page glides after an
// answer and an undo and goes straight on the owner's own move or under reduced
// motion. How a glide is interrupted is not tested in the browser (dk-gzc), but
// for a switch of tab during one, which is a step of e2e/page/sections.spec.ts.
// Which actions ask for a glide is tested in web/tests, as are that a glide
// measured for a card focus has left is not sent
// (web/tests/Threads/GlideTest.elm), which card focus moves to and the offset
// rule (web/tests/Page/KeyboardTest.elm) and that only the board change an
// answer causes scrolls (web/tests/Threads/FocusTest.elm).
// A click on an option, park and a typed answer move on as a does, and k, h and
// l move as j does, so they are not repeated.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/bar";
import { frames, restingY } from "../helpers/frames";

let server: Server;
const servers: Server[] = [];

test.use({
  viewport: { width: 1280, height: 800 },
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

async function openDocket(
  page: Page,
  request: Parameters<Parameters<typeof test>[2]>[0]["request"],
  why: { c1?: string; c2?: string; c3?: string } = {},
) {
  server = await startServer();
  servers.push(server);
  const ask = (
    question: string,
    options: string[],
    why = "It is the simplest.",
  ) => ({
    question,
    options,
    recommendation: options[0],
    why,
  });
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: [
        ask("Which port?", ["8080", "9090"], why.c1),
        ask("Which host?", ["localhost", "0.0.0.0"], why.c2),
        ask("Which user?", ["root", "docket"], why.c3),
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Which user?");
}

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

// The browser scrolls by whole pixels, so the card is put on one: a scroll to
// a top between two can leave a fraction of it above the window.
const putOnWholePixel = (page: Page, card: string) =>
  place(page, card).evaluate((el) => {
    const top = el.getBoundingClientRect().top + window.scrollY;
    // Added to the padding the page has, which keeps room for the top bar.
    const padding = parseFloat(getComputedStyle(document.body).paddingTop);
    document.body.style.paddingTop = `${padding + Math.ceil(top) - top}px`;
  });

const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

const edges = (page: Page, card: string) =>
  place(page, card).evaluate((el) => {
    const r = el.getBoundingClientRect();
    return { top: r.top, bottom: r.bottom, window: window.innerHeight };
  });

const whollyInView = async (page: Page, card: string) => {
  const e = await edges(page, card);
  return e.top >= (await barBottom(page)) - 0.5 && e.bottom <= e.window;
};

// The room the page keeps for the sync line at the window's bottom.
const syncRoom = 142;

type Seen = { y: number; short: boolean; place: string | null };

// Records every scroll position the page shows from now on, with whether the
// card is still short of its place above the sync line and how it is drawn.
// Returns the position the page starts at.
const recordScroll = (page: Page, card: string) =>
  page.evaluate(
    ({ card, syncRoom }) => {
      const seen: Seen[] = [];
      Object.assign(window, { seen });
      window.addEventListener("scroll", () => {
        const el = document.getElementById(`card-${card}`)!;
        seen.push({
          y: window.scrollY,
          short:
            el.getBoundingClientRect().bottom > window.innerHeight - syncRoom + 1,
          place: el.getAttribute("data-place"),
        });
      });
      return window.scrollY;
    },
    { card, syncRoom },
  );

const seenScrolls = (page: Page) =>
  page.evaluate(() => (window as unknown as { seen: Seen[] }).seen);

const between = (seen: Seen[], from: number, to: number) =>
  seen.filter((s) => s.y > Math.min(from, to) && s.y < Math.max(from, to));

// Waits for the first scroll after recordScroll and fails unless the page was
// then still on its way to the card.
async function expectGliding(page: Page) {
  await page.waitForFunction(
    () => (window as unknown as { seen: Seen[] }).seen.length > 0,
  );
  expect(
    (await seenScrolls(page))[0].short,
    "the page should be seen short of the card's place, still gliding",
  ).toBe(true);
}

async function focusFirstCard(page: Page) {
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await restingY(page, 10);
}

async function putC2BelowTheWindow(page: Page) {
  await page.evaluate(() => {
    const c2 = document.getElementById("card-c2")!.getBoundingClientRect();
    window.scrollBy(0, c2.bottom - (window.innerHeight + 300));
  });
  const e = await edges(page, "c2");
  expect(
    e.bottom - e.window,
    "c2's bottom edge should start 300 px below the window's bottom",
  ).toBeCloseTo(300, 0);
  await restingY(page, 10);
}

// Waits until the page has the reply to a board request it makes from now on.
async function nextBoard(page: Page) {
  const asking = page.waitForRequest((r) => r.url().includes("/api/board"));
  await page.clock.fastForward(1500);
  const asked = await asking;
  await asked.response();
  await frames(page, 6);
}

test("the page goes to the card docket moves the owner to", { tag: "@long" }, async ({
  page,
  request,
}) => {
  // From here on the page's clock can skip to its next board request.
  await page.clock.install();

  await test.step("a next card taller than the window shows its top", async () => {
    await openDocket(page, request, { c2: "MMMMMMM ".repeat(500) });
    expect(
      (await edges(page, "c2")).bottom - (await edges(page, "c2")).top,
    ).toBeGreaterThan(800);
    await page.keyboard.press("j");
    await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

    await page.keyboard.press("a");

    await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
    await expect
      .poll(async () => (await edges(page, "c2")).top - (await barBottom(page)), {
        message: "c2's top edge should be at the bar's bottom",
      })
      .toBeCloseTo(0, 0);
  });

  await test.step("at 800 px wide the glide ends with the card's top below the taller bar", async () => {
    const wide = await barBottom(page);
    await page.setViewportSize({ width: 800, height: 800 });
    await openDocket(page, request, { c1: "MMMMMMM ".repeat(500), c2: "MMMMMMM ".repeat(500) });
    expect(await barBottom(page), "the bar should be taller than at 1280 px").toBeGreaterThan(wide);
    await focusFirstCard(page);
    const from = await recordScroll(page, "c2");

    await page.keyboard.press("a");

    await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
    await expect
      .poll(async () => (await edges(page, "c2")).top - (await barBottom(page)), {
        message: "c2's top edge should be at the bar's bottom",
      })
      .toBeCloseTo(0, 0);
    const to = await restingY(page);
    expect((await edges(page, "c2")).top - (await barBottom(page)), "it should stay there").toBeCloseTo(0, 0);
    expect(between(await seenScrolls(page), from, to), "the page should have glided").not.toEqual([]);
    await page.setViewportSize({ width: 1280, height: 800 });
  });

  await test.step("a next card already wholly in view does not scroll the page", async () => {
    await openDocket(page, request, { c3: "MMMMMMM ".repeat(500) });
    const bottom = await barBottom(page);
    await page.evaluate((bottom) => {
      const c2 = document.getElementById("card-c2")!.getBoundingClientRect();
      window.scrollBy(0, c2.top - bottom - 20);
    }, bottom);
    await page.keyboard.press("j");
    await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
    await expect
      .poll(async () => (await edges(page, "c1")).top - bottom, {
        message: "j's own scroll should bring c1 under the bar before a is pressed",
      })
      .toBeCloseTo(0, 0);
    const e = await edges(page, "c2");
    expect(await scrollY(page), "the page should start scrolled").toBeGreaterThan(0);
    expect(e.top, "c2 should start under the bar").toBeGreaterThanOrEqual(bottom);
    expect(e.bottom, "c2 should start inside the window").toBeLessThanOrEqual(
      e.window,
    );
    const before = await scrollY(page);
    const taken = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.ok(),
    );

    await page.keyboard.press("a");

    await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
    await expect(place(page, "c1").locator(".answered-label")).toHaveText(
      "Answered",
    );
    await taken;
    // The board showing the answer scrolls once more.
    await nextBoard(page);
    expect(await restingY(page), "the scroll position should be unchanged").toBe(
      before,
    );
  });

  await test.step("the page glides to the next card after the a key", async () => {
    await openDocket(page, request, { c1: "MMMMMMM ".repeat(500) });
    await focusFirstCard(page);
    await putC2BelowTheWindow(page);
    const from = await recordScroll(page, "c2");

    await page.keyboard.press("a");

    await expectGliding(page);
    expect(
      (await seenScrolls(page))[0].place,
      "c2 should be focused before the page has stopped",
    ).toBe("focused");
    await expect.poll(() => whollyInView(page, "c2")).toBe(true);
    const to = await restingY(page);
    expect(between(await seenScrolls(page), from, to)).not.toEqual([]);
  });

  await test.step("the page glides back to the card an undo reopens", async () => {
    await openDocket(page, request, { c3: "MMMMMMM ".repeat(500) });
    await putOnWholePixel(page, "c1");
    await focusFirstCard(page);
    const taken = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.ok(),
    );
    await page.keyboard.press("a");
    await taken;
    // The board showing the answer scrolls to c2 once more.
    await nextBoard(page);
    await restingY(page, 10);
    await page.evaluate(() => {
      const c1 = document.getElementById("card-c1")!.getBoundingClientRect();
      window.scrollBy(0, c1.bottom + 20);
    });
    expect(
      (await edges(page, "c1")).bottom,
      "c1 should start wholly above the window",
    ).toBeLessThan(0);
    await restingY(page, 10);
    const from = await recordScroll(page, "c1");

    await page.keyboard.press("u");

    await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
    await expect.poll(() => whollyInView(page, "c1")).toBe(true);
    const to = await restingY(page);
    // A plain jump can record one position between, as scroll anchoring moves
    // the page; a glide records many.
    const passed = between(await seenScrolls(page), from, to).map((s) => s.y);
    expect(new Set(passed).size, `positions passed: ${passed}`).toBeGreaterThan(1);
  });

  await test.step("the owner's own move with j goes straight there", async () => {
    await openDocket(page, request, { c1: "MMMMMMM ".repeat(500) });
    await focusFirstCard(page);
    expect(
      (await edges(page, "c2")).top,
      "c2 should start wholly outside the window",
    ).toBeGreaterThan(800);
    const from = await recordScroll(page, "c2");

    await page.keyboard.press("j");

    await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
    await expect.poll(() => whollyInView(page, "c2")).toBe(true);
    const to = await restingY(page);
    expect(between(await seenScrolls(page), from, to)).toEqual([]);
  });

  await test.step("an owner who asks for reduced motion gets no glide", async () => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await openDocket(page, request, { c1: "MMMMMMM ".repeat(500) });
    await focusFirstCard(page);
    await putC2BelowTheWindow(page);
    const from = await recordScroll(page, "c2");

    await page.keyboard.press("a");

    await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
    await expect.poll(() => whollyInView(page, "c2")).toBe(true);
    const to = await restingY(page);
    expect(between(await seenScrolls(page), from, to)).toEqual([]);
  });
});
