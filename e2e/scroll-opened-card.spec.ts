// Browser test of where the page scrolls when a section of a card is opened: a
// click on a summary, Shift+D and Shift with an option's letter each bring the
// whole card into view, and closing a section does not move the page. Layout,
// scrolling and the toggle event are seen only by a browser. Which messages
// scroll is tested in web/tests/KeyboardTest.elm, and so is the scroll rule,
// with a card taller than the window and one already wholly in view.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";
import { barBottom } from "./bar";

let server: Server;
const servers: Server[] = [];

test.use({ viewport: { width: 1280, height: 800 } });

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// One list item per line, so the body is that many lines on the page.
const body = (first: string, lines: number) =>
  [first, ...Array.from({ length: lines - 1 }, (_, i) => `line ${i + 2}`)]
    .map((line) => `- ${line}`)
    .join("\n");

async function openDocket(
  page: Page,
  request: Parameters<Parameters<typeof test>[2]>[0]["request"],
  lines = 20,
) {
  server = await startServer();
  servers.push(server);
  // c1 and c3 are long, so the page has room to scroll above and below c2.
  const long = "MMMMMMM ".repeat(500);
  const ask = (question: string, options: string[], why: string) => ({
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
        ask("Which port?", ["8080", "9090"], long),
        {
          ...ask("Which host?", ["localhost", "0.0.0.0"], "It is the simplest."),
          details: [
            { title: "Working", body: body("Case: keep the guard", lines) },
            {
              title: "Why localhost",
              body: body("Only this machine", lines),
              option: "localhost",
            },
          ],
        },
        ask("Which user?", ["root", "docket"], long),
        // More below, so closing a section never leaves the page too short to
        // stay where it is.
        ask("Which shell?", ["sh", "fish"], long),
        ask("Which editor?", ["vi", "ed"], long),
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Which user?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("j");
  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  // The jump is made some frames after the focus is drawn.
  await expect
    .poll(
      async () => {
        const e = await edges(page);
        return e.top >= 0 && e.bottom <= e.window;
      },
      { message: "j's scroll should have brought c2 into view" },
    )
    .toBe(true);
  await settled(page);
}

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const c2 = (page: Page) => card(page, "c2");
const working = (page: Page) =>
  c2(page).locator("details", {
    has: page.locator("summary", { hasText: "Working" }),
  });

const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

const edges = (page: Page) =>
  c2(page).evaluate((el) => {
    const r = el.getBoundingClientRect();
    return {
      top: r.top,
      bottom: r.bottom,
      height: r.height,
      window: window.innerHeight,
    };
  });

const twoFrames = (page: Page) =>
  page.evaluate(
    () =>
      new Promise<void>((done) =>
        requestAnimationFrame(() => requestAnimationFrame(() => done())),
      ),
  );

async function settled(page: Page) {
  await expect
    .poll(
      async () => {
        const first = await scrollY(page);
        await twoFrames(page);
        return first === (await scrollY(page));
      },
      { message: "the page's scroll should settle" },
    )
    .toBe(true);
}

async function opensIntoView(
  page: Page,
  open: () => Promise<void>,
  shown: string,
) {
  await page.evaluate(() => {
    const r = document.getElementById("card-c2")!.getBoundingClientRect();
    window.scrollBy(0, r.bottom - (window.innerHeight - 10));
  });
  const before = await edges(page);
  // Within a pixel: a browser scrolls by whole pixels and edges are fractions.
  expect(
    Math.abs(before.window - before.bottom - 10),
    "c2's bottom should start 10 px above the window's bottom",
  ).toBeLessThan(1);

  await open();

  // An option's text is also in its closed section, so only what shows counts.
  await expect(
    c2(page).getByText(shown, { exact: true }).locator("visible=true"),
  ).toBeVisible();
  expect(
    (await edges(page)).height - before.height,
    "c2 must grow by more than 10 px, to push its bottom out of the window",
  ).toBeGreaterThan(10);
  const under = await barBottom(page);
  await expect
    .poll(
      async () => {
        const e = await edges(page);
        return e.top >= under - 0.5 && e.bottom <= e.window;
      },
      { message: "c2 should be wholly inside the window, under the bar" },
    )
    .toBe(true);
}

test("opening a section of a card brings the whole card into view, and closing one does not move the page", async ({
  page,
  request,
}) => {
  await test.step("a click on the summary Working", async () => {
    await openDocket(page, request);
    await opensIntoView(
      page,
      () => working(page).locator("summary").click(),
      "Case: keep the guard",
    );
  });

  await test.step("Shift+D", async () => {
    // Shift+D opens both sections, and with 20 lines each c2 would be taller
    // than the window.
    await openDocket(page, request, 10);
    await opensIntoView(
      page,
      () => page.keyboard.press("Shift+D"),
      "Case: keep the guard",
    );
  });

  await test.step("Shift+A", async () => {
    // As for Shift+D, c2 stays shorter than the window.
    await openDocket(page, request, 10);
    await opensIntoView(
      page,
      () => page.keyboard.press("Shift+A"),
      "Only this machine",
    );
  });

  await test.step("closing a section does not move the page", async () => {
    await openDocket(page, request);
    // Opened near the bar, c2 stays wholly in view, so no scroll of the
    // opening can arrive after the page is placed below.
    const bottom = await barBottom(page);
    await page.evaluate((bottom) => {
      const r = document.getElementById("card-c2")!.getBoundingClientRect();
      window.scrollBy(0, r.top - bottom - 20);
    }, bottom);
    await working(page).locator("summary").click();
    await expect(working(page)).toHaveAttribute("open", "");
    await twoFrames(page);
    await settled(page);
    // The summary a little under the bar, so that c2's top is behind it.
    await working(page)
      .locator("summary")
      .evaluate((el, bottom) => window.scrollBy(0, el.getBoundingClientRect().top - bottom - 30), bottom);
    expect((await edges(page)).top, "c2 should start out of view").toBeLessThan(bottom);
    const summary = await working(page).locator("summary").boundingBox();
    expect(
      summary!.y,
      "the summary should be under the bar, so the click does not scroll",
    ).toBeGreaterThanOrEqual(bottom);
    expect(summary!.y + summary!.height).toBeLessThanOrEqual(800);
    const before = await scrollY(page);

    await working(page).locator("summary").click();

    await expect(working(page)).not.toHaveAttribute("open");
    await twoFrames(page);
    await settled(page);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollHeight - window.innerHeight,
      ),
      "the page should still be long enough to stay where it was",
    ).toBeGreaterThan(before);
    expect(await scrollY(page), "the scroll position should be unchanged").toBe(
      before,
    );
  });
});
