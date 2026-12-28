// Browser tests of the board's lanes: each project's board is one lane, at
// most 800 pixels wide, lanes in a row share it equally, 32 pixels apart, a
// lane that does not fit wraps below, none goes under --lane-min, and on a
// phone each is the full width. A long path or URL in a question wraps there,
// and at 600 pixels park and Use go below the answer field, at 601 they are on
// its line. These alone prove that layout, one test per
// rule with a step per window width or case; a layout is seen only by a
// browser. --lane-min is read from the lanes, once, before the window is
// resized. Which lane a stack is in, and l walking a lane's stacks before the
// next lane, are elm-test rows (StackAndCardTest.elm, KeyboardTest.elm); l moving
// the focus on a real page is e2e/threads/move.spec.ts.

import { test, expect, Locator, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { openAtWidth, openOnPhone } from "../helpers/screen";
import { session } from "../helpers/session";

let server: Server;
const servers: Server[] = [];

async function freshServer(env: NodeJS.ProcessEnv = {}) {
  server = await startServer([], undefined, env);
  servers.push(server);
}

test.beforeEach(() => freshServer());

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

async function post(
  page: Page,
  session: string,
  project: string,
  question: string,
  source = "story-1",
  details: { title: string; body: string }[] = [],
) {
  const posted = await page.request.post(`${server.url}/api/asks`, {
    data: {
      session,
      project,
      source,
      kind: "story",
      briefing: "the next step",
      asks: [
        {
          question,
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "Both are free.",
          details,
        },
      ],
    },
  });
  expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
}

// The background: session s1 of /work/shop posted c1; each test adds the rest.
async function open(page: Page, width: number) {
  await page.setViewportSize({ width, height: 800 });
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c1")).toContainText("Which port?");
}

const lane = (page: Page, project: string) =>
  page.locator('[data-piece="board"]', {
    has: page.locator('[data-part="project"]', {
      hasText: new RegExp(`^${project.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&")}$`),
    }),
  });

type Box = { left: number; right: number; top: number; bottom: number; width: number };

async function box(l: Locator): Promise<Box> {
  await expect(l).toBeVisible();
  const b = (await l.boundingBox())!;
  return { left: b.x, right: b.x + b.width, top: b.y, bottom: b.y + b.height, width: b.width };
}

function near(actual: number, expected: number, what: string) {
  expect(Math.abs(actual - expected), `${what}: want ${expected}, got ${actual}`).toBeLessThanOrEqual(1);
}

const pageWidth = (page: Page) =>
  page.evaluate(() => document.documentElement.clientWidth);

async function expectNoSidewaysScroll(page: Page) {
  const w = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(w.scroll, "the page should not scroll sideways").toBe(w.client);
}

async function laneMin(page: Page): Promise<number> {
  const min = await page.evaluate(() =>
    parseFloat(
      getComputedStyle(document.querySelector('[data-piece="lanes"]')!).getPropertyValue(
        "--lane-min",
      ),
    ),
  );
  expect(min, "--lane-min should be set on the lanes, between 420 and 600 pixels").toBeGreaterThan(420);
  expect(min, "--lane-min should be set on the lanes, between 420 and 600 pixels").toBeLessThanOrEqual(600);
  return min;
}

test("one project's lane is the page's width up to 800", async ({ page }) => {
  await post(page, "s1", "/work/shop", "Which port?");
  await open(page, 700);

  for (const window of [700, 800, 801, 1920]) {
    await test.step(String(window), async () => {
      await page.setViewportSize({ width: window, height: 800 });

      const shop = await box(lane(page, "/work/shop"));

      near(shop.width, window < 800 ? await pageWidth(page) : 800, "the shop lane's width");
      near(shop.left, 0, "the shop lane's left edge");
    });
  }
});

const withDetails = [{ title: "More", body: "Some more." }];

// The widest state of a card's action row: details to open, then the field
// focused and Escape pressed, so the d and u hints show beside park and Use.
async function showHints(page: Page) {
  await page.locator("#card-c1 textarea").focus();
  await page.keyboard.press("Escape");
  await expect(
    page.locator('#card-c1 .actions [data-part="hint"]'),
    "the d hint should show after Escape",
  ).toHaveCount(1);
}

async function twoProjects(page: Page, details: { title: string; body: string }[] = []) {
  await post(page, "s1", "/work/shop", "Which port?", "story-1", details);
  await post(page, "s2", "/work/till", "Which title?", "story-1", details);
}

test("projects share a row up to 800 each", async ({ page }) => {
  await twoProjects(page);
  await open(page, 1600);

  for (const [window, width] of [
    [1600, 784],
    [1632, 800],
    [2560, 800],
  ]) {
    await test.step(String(window), async () => {
      await page.setViewportSize({ width: window, height: 800 });

      const shop = await box(lane(page, "/work/shop"));
      const till = await box(lane(page, "/work/till"));

      near(shop.width, width, "the shop lane's width");
      near(till.width, width, "the till lane's width");
      near(till.top, shop.top, "the till lane's top");
      near(till.left, shop.right + 32, "the till lane's left edge");
      near(shop.left, 0, "the shop lane's left edge");
    });
  }

  await post(page, "s3", "/work/cafe", "Keep the flag?");
  await expect(lane(page, "/work/cafe")).toBeVisible();

  for (const [window, width] of [
    [1920, (1920 - 64) / 3],
    [2560, 800],
  ]) {
    await test.step(`three at ${window}`, async () => {
      await page.setViewportSize({ width: window, height: 800 });

      const shop = await box(lane(page, "/work/shop"));
      const till = await box(lane(page, "/work/till"));
      const cafe = await box(lane(page, "/work/cafe"));

      for (const [name, b] of [["shop", shop], ["till", till], ["cafe", cafe]] as const) {
        near(b.width, width, `the ${name} lane's width`);
        near(b.top, shop.top, `the ${name} lane's top`);
      }
      near(till.left, shop.right + 32, "the till lane's left edge");
      near(cafe.left, till.right + 32, "the cafe lane's left edge");
      near(shop.left, 0, "the shop lane's left edge");
    });
  }

  await test.step("a wrap at 800", async () => {
    await page.setViewportSize({ width: 800, height: 800 });

    const shop = await box(lane(page, "/work/shop"));
    const till = await box(lane(page, "/work/till"));

    expect(till.top, "till should be at or below shop's bottom").toBeGreaterThanOrEqual(
      shop.bottom - 1,
    );
    near(till.left, shop.left, "the till lane's left edge");
    near(till.width, 800, "the wrapped till lane's width");
    await expectNoSidewaysScroll(page);
  });
});

test("two lanes at their narrowest keep a card's action row on one line", async ({ page }) => {
  await twoProjects(page, withDetails);
  await open(page, 1600);
  const min = await laneMin(page);
  await page.setViewportSize({ width: 2 * min + 32, height: 800 });

  await showHints(page);

  const shop = await box(lane(page, "/work/shop"));
  const till = await box(lane(page, "/work/till"));
  near(shop.width, min, "the shop lane's width");
  near(till.top, shop.top, "the till lane's top");
  const field = await box(page.locator("#card-c1 textarea"));
  const hints = page.locator('#card-c1 .actions [data-part="hint"]');
  for (const b of [
    await box(page.locator("#card-c1 .actions button", { hasText: "park" })),
    await box(page.locator("#card-c1 .actions button", { hasText: /^Use$/ })),
    await box(hints.nth(0)),
  ]) {
    expect(b.top, "park, Use and the hints should share the field's line").toBeLessThan(field.bottom);
    expect(b.bottom, "park, Use and the hints should share the field's line").toBeGreaterThan(
      field.top,
    );
  }
  const actions = await page
    .locator("#card-c1 .actions")
    .evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
  expect(actions.scroll, "the action row should not scroll sideways").toBe(actions.client);
  for (const l of [lane(page, "/work/shop"), lane(page, "/work/till")]) {
    const w = await l.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(w.scroll, "the lane should not scroll sideways").toBe(w.client);
  }
  await expectNoSidewaysScroll(page);

  await test.step("a long path and session id", async () => {
    // The page shows a path under the server's HOME as "~/...", so HOME is
    // fixed outside this project to keep its long path whole.
    await freshServer({ HOME: "/home/owner" });
    await post(
      page,
      "1d8474e7-b9e2-4f0c-8a8d-54cb3ad715d9",
      "/home/ba/workspace/bjornstack-app",
      "Which port?",
      "story-1",
      withDetails,
    );
    await post(page, "s2", "/work/till", "Which title?", "story-1", withDetails);
    await open(page, 1600);
    const min = await laneMin(page);
    await page.setViewportSize({ width: 2 * min + 32, height: 800 });
    await showHints(page);

    const first = lane(page, "/home/ba/workspace/bjornstack-app");

    await expect(first).toBeVisible();
    for (const l of [first, lane(page, "/work/till")]) {
      const w = await l.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
      expect(w.scroll, "the lane should not scroll sideways").toBe(w.client);
    }
    const actions = await page
      .locator("#card-c1 .actions")
      .evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(actions.scroll, "the action row should not scroll sideways").toBe(actions.client);
    const till = await box(lane(page, "/work/till"));
    near(till.top, (await box(first)).top, "the till lane's top");
    await expectNoSidewaysScroll(page);
  });
});

test("a lane never goes under the minimum width", async ({ page }) => {
  await twoProjects(page);
  await open(page, 1600);
  const min = await laneMin(page);
  await page.setViewportSize({ width: Math.ceil(2 * min + 32) - 2, height: 800 });

  const shop = await box(lane(page, "/work/shop"));
  const till = await box(lane(page, "/work/till"));

  expect(till.top, "till should wrap below shop").toBeGreaterThanOrEqual(shop.bottom - 1);
  expect(shop.width, "the shop lane should not be under the minimum").toBeGreaterThanOrEqual(
    min - 1,
  );
  await expectNoSidewaysScroll(page);

  await test.step("three lanes", async () => {
    await post(page, "s3", "/work/cafe", "Keep the flag?");
    await expect(lane(page, "/work/cafe")).toBeVisible();
    await page.setViewportSize({ width: Math.ceil(3 * min + 64) - 2, height: 800 });

    const shop = await box(lane(page, "/work/shop"));
    const till = await box(lane(page, "/work/till"));
    const cafe = await box(lane(page, "/work/cafe"));

    near(till.top, shop.top, "the till lane's top");
    expect(cafe.top, "cafe should wrap below shop").toBeGreaterThanOrEqual(shop.bottom - 1);
    await expectNoSidewaysScroll(page);
  });
});

test("on a phone every lane is the full width", async ({ page }) => {
  await twoProjects(page);
  await open(page, 600);

  const w = await pageWidth(page);
  const shop = await box(lane(page, "/work/shop"));
  const till = await box(lane(page, "/work/till"));

  near(shop.width, w, "the shop lane's width");
  near(till.width, w, "the till lane's width");
  expect(till.top, "till should be at or below shop's bottom").toBeGreaterThanOrEqual(
    shop.bottom - 1,
  );

  await test.step("400", async () => {
    await page.setViewportSize({ width: 400, height: 800 });

    const w = await pageWidth(page);
    const shop = await box(lane(page, "/work/shop"));
    const till = await box(lane(page, "/work/till"));

    near(shop.width, w, "the shop lane's width");
    near(till.width, w, "the till lane's width");
    await expectNoSidewaysScroll(page);
  });
});

// A question long enough to wrap, and its ask.
const longQuestion = "Which port should the proxy listen on while the old one is still bound?";
const askLongQuestion = () =>
  session(server.url, "s1", "/work/shop").asks([
    { question: longQuestion, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
  ]);

test("a long path in a question does not push the page sideways", async ({
  browser,
}) => {
  const path =
    "/home/ba/workspace/docket/.claude/worktrees/feature-dk-5lb.43-phone-layout";
  const ask = (id: string, question: string) =>
    session(server.url, id, "/work/shop").asks(
      [{ question, options: ["yes", "no"], why: "It is still in use." }],
      { source: "story-2" },
    );
  await askLongQuestion();
  await ask("s2", `Should ${path} be kept?`);
  const { page, context } = await openOnPhone(browser, server.url);
  await expect(page.locator("#card-c1")).toContainText(longQuestion);

  await expect(page.locator("#card-c2")).toContainText(path);

  await expectNoSidewaysScroll(page);

  await test.step("a long URL", async () => {
    const url = "https://example.com/" + "a".repeat(100);

    await ask("s3", `Should ${url} be kept?`);

    await expect(page.locator("#card-c3")).toContainText(url);
    await expectNoSidewaysScroll(page);
  });

  await context.close();
});

test("park and Use are below the field at 600", async ({ page }) => {
  await askLongQuestion();
  await openAtWidth(page, server.url, 600);
  await expect(page.locator("#card-c1")).toContainText(longQuestion);
  const field = page.locator("#card-c1 textarea");
  const park = page.locator("#card-c1 .actions button", { hasText: "park" });
  const use = page.locator("#card-c1 .actions button", { hasText: /^Use$/ });

  await field.focus();

  await expect(field).toBeFocused();
  const f = await box(field);
  for (const b of [await box(park), await box(use)]) {
    expect(b.top, "park and Use should be below the field").toBeGreaterThanOrEqual(
      f.bottom - 0.5,
    );
  }

  await test.step("601", async () => {
    await page.setViewportSize({ width: 601, height: 800 });

    const f = await box(field);
    for (const b of [await box(park), await box(use)]) {
      expect(b.top, "park and Use should share the field's line").toBeLessThan(
        f.bottom,
      );
      expect(b.bottom, "park and Use should share the field's line").toBeGreaterThan(
        f.top,
      );
    }
  });
});
