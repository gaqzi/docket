// Browser tests of where the page scrolls when an answer moves focus to the
// next card: a card the answer pushed down is scrolled wholly into view, a
// card taller than the window shows its top, and a card already wholly in
// view does not move the page. Which card focus moves to, and the offset
// rule itself, are Elm unit tests; layout and scrolling are seen only by a
// browser. Three cases are the acceptance scenarios, a fourth and fifth show that
// only the board change an answer causes scrolls; the option
// key and park share the answer path of the Enter case, so they are not
// repeated.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.use({ viewport: { width: 1280, height: 800 } });

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

async function openDocket(
  page: Page,
  request: Parameters<Parameters<typeof test>[2]>[0]["request"],
  whyOfC2 = "It is the simplest.",
  whyOfC3 = "It is the simplest.",
) {
  server = await startServer();
  servers.push(server);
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
      briefing: "the next step",
      asks: [
        ask("Which port?", ["8080", "9090"], "It is the simplest."),
        ask("Which host?", ["localhost", "0.0.0.0"], whyOfC2),
        ask("Which user?", ["root", "docket"], whyOfC3),
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Which user?");
}

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

const pageOffset = (page: Page, card: string) =>
  place(page, card).evaluate(
    (el) => el.getBoundingClientRect().top + window.scrollY,
  );

const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

const edges = (page: Page, card: string) =>
  place(page, card).evaluate((el) => {
    const r = el.getBoundingClientRect();
    return { top: r.top, bottom: r.bottom, window: window.innerHeight };
  });

test("the next card is wholly in view after the answered card grew", async ({
  page,
  request,
}) => {
  await openDocket(
    page,
    request,
    "MMMMMMM ".repeat(150),
    "MMMMMMM ".repeat(500),
  );
  const field = page.locator("#card-c1 textarea");
  await field.focus();
  await field.fill("word ".repeat(120));
  await expect(place(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.evaluate(() => {
    const c2 = document.getElementById("card-c2")!.getBoundingClientRect();
    window.scrollBy(0, c2.bottom - (window.innerHeight - 10));
  });
  expect(
    (await edges(page, "c2")).window - (await edges(page, "c2")).bottom,
  ).toBeCloseTo(10, 0);

  const offsetBefore = await pageOffset(page, "c2");

  await page.keyboard.press("Enter");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect
    .poll(() => pageOffset(page, "c2"), {
      message:
        "the answer must grow c1 by more than 10 px, to push c2's bottom out of the window",
    })
    .toBeGreaterThan(offsetBefore + 10);
  await expect
    .poll(
      async () => {
        const e = await edges(page, "c2");
        return e.top >= 0 && e.bottom <= e.window;
      },
      { message: "c2's top and bottom edges should both be inside the window" },
    )
    .toBe(true);
});

test("a next card taller than the window shows its top", async ({
  page,
  request,
}) => {
  await openDocket(page, request, "MMMMMMM ".repeat(500));
  expect(
    (await edges(page, "c2")).bottom - (await edges(page, "c2")).top,
  ).toBeGreaterThan(800);
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("a");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect
    .poll(async () => (await edges(page, "c2")).top, {
      message: "c2's top edge should be at the window's top",
    })
    .toBeCloseTo(0, 0);
});

test("a next card already wholly in view does not scroll the page", async ({
  page,
  request,
}) => {
  await openDocket(page, request, undefined, "MMMMMMM ".repeat(500));
  await page.evaluate(() => {
    const c2 = document.getElementById("card-c2")!.getBoundingClientRect();
    window.scrollBy(0, c2.top - 20);
  });
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect
    .poll(
      async () => {
        const first = await scrollY(page);
        await page.evaluate(
          () =>
            new Promise<void>((done) =>
              requestAnimationFrame(() => requestAnimationFrame(() => done())),
            ),
        );
        return first === (await scrollY(page));
      },
      { message: "j's own scroll should settle before a is pressed" },
    )
    .toBe(true);
  const e = await edges(page, "c2");
  expect(await scrollY(page), "the page should start scrolled").toBeGreaterThan(0);
  expect(e.top, "c2 should start inside the window").toBeGreaterThanOrEqual(0);
  expect(e.bottom, "c2 should start inside the window").toBeLessThanOrEqual(
    e.window,
  );
  const before = await scrollY(page);

  await page.keyboard.press("a");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c1").locator(".answered-label")).toHaveText(
    "Answered",
  );
  expect(await scrollY(page), "the scroll position should be unchanged").toBe(
    before,
  );
});

async function postNewAsk(
  request: Parameters<Parameters<typeof test>[2]>[0]["request"],
  question: string,
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-2",
      briefing: "another step",
      asks: [
        {
          question,
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

test("a board change the owner did not cause does not pull the focused card back", async ({
  page,
  request,
}) => {
  await openDocket(page, request, undefined, "MMMMMMM ".repeat(500));
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.evaluate(() => window.scrollTo(0, 400));
  const before = await scrollY(page);
  expect(before, "the page should be scrolled away").toBeGreaterThan(0);

  await postNewAsk(request, "Which database?");

  await expect(page.getByText("Which database?")).toBeVisible();
  expect(await scrollY(page), "the scroll position should be unchanged").toBe(
    before,
  );
});

test("a board change after the answer's own does not scroll back to the focused card", async ({
  page,
  request,
}) => {
  await openDocket(page, request, undefined, "MMMMMMM ".repeat(500));
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c1").locator(".answered-label")).toHaveText(
    "Answered",
  );
  await page.evaluate(() => window.scrollTo(0, 400));
  const before = await scrollY(page);
  expect(before, "the page should be scrolled away").toBeGreaterThan(0);

  await postNewAsk(request, "Which database?");

  await expect(page.getByText("Which database?")).toBeVisible();
  expect(await scrollY(page), "the scroll position should be unchanged").toBe(
    before,
  );
});
