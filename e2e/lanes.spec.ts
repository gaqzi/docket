// Browser tests of the board's lanes: each project's board is one lane, at
// most 800 pixels wide, lanes in a row share it equally, 32 pixels apart, and
// a lane that does not fit wraps below. A layout is seen only by a browser,
// so these run in Chromium. The Scenario Outlines are one test per Examples
// row, each row chosen to pin one rule (the cap at 800, the equal share, the
// 32-pixel gap, the order, the wrap, the minimum width, the phone width). The
// minimum width is read from --lane-min on the lanes, once, before the window
// is resized. The two l scenarios are the lanes in page order; the Elm unit
// tests of cardKeyDecoder cover the keys' logic.

import { test, expect, Locator, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => {
  server?.stop();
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

for (const [window, want] of [
  [700, "the page's width"],
  [800, "800"],
  [801, "800"],
  [1920, "800"],
] as const) {
  test(`one project's lane is ${want} wide in a window ${window} pixels wide`, async ({ page }) => {
    await post(page, "s1", "/work/shop", "Which port?");
    await open(page, window);

    const shop = await box(lane(page, "/work/shop"));

    near(shop.width, want === "800" ? 800 : await pageWidth(page), "the shop lane's width");
    near(shop.left, 0, "the shop lane's left edge");
  });
}

const withDetails = [{ title: "More", body: "Some more." }];

// The widest state of a card's action row: details to open, then the field
// focused and Escape pressed, so the d and u hints show beside park and Use.
async function showHints(page: Page) {
  await page.locator("#card-c1 textarea").focus();
  await page.keyboard.press("Escape");
  await expect(
    page.locator('#card-c1 .actions [data-part="hint"]'),
    "the d and u hints should show after Escape",
  ).toHaveCount(2);
}

async function twoProjects(page: Page, details: { title: string; body: string }[] = []) {
  await post(page, "s1", "/work/shop", "Which port?", "story-1", details);
  await post(page, "s2", "/work/till", "Which title?", "story-1", details);
}

for (const [window, width] of [
  [1600, 784],
  [1632, 800],
  [2560, 800],
] as const) {
  test(`two projects sit side by side, ${width} wide each, in a window ${window} pixels wide`, async ({
    page,
  }) => {
    await twoProjects(page);
    await open(page, window);

    const shop = await box(lane(page, "/work/shop"));
    const till = await box(lane(page, "/work/till"));

    near(shop.width, width, "the shop lane's width");
    near(till.width, width, "the till lane's width");
    near(till.top, shop.top, "the till lane's top");
    near(till.left, shop.right + 32, "the till lane's left edge");
    near(shop.left, 0, "the shop lane's left edge");
  });
}

for (const [window, width] of [
  [1920, (1920 - 64) / 3],
  [2560, 800],
] as const) {
  test(`three projects share a row, ${width} wide each, in a window ${window} pixels wide`, async ({
    page,
  }) => {
    await twoProjects(page);
    await post(page, "s3", "/work/cafe", "Keep the flag?");
    await open(page, window);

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

test("a lane that does not fit beside the others wraps below them", async ({ page }) => {
  await twoProjects(page);
  await open(page, 800);

  const shop = await box(lane(page, "/work/shop"));
  const till = await box(lane(page, "/work/till"));

  expect(till.top, "till should be at or below shop's bottom").toBeGreaterThanOrEqual(
    shop.bottom - 1,
  );
  near(till.left, shop.left, "the till lane's left edge");
  near(till.width, 800, "the wrapped till lane's width");
  await expectNoSidewaysScroll(page);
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
    await box(hints.nth(1)),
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
});

test("a long project path and session id do not push a lane sideways at the narrowest", async ({
  page,
}) => {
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

test("a lane never goes under the minimum width: one pixel short, the second lane wraps", async ({
  page,
}) => {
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
});

test("a third lane wraps when three do not fit at the minimum width", async ({ page }) => {
  await twoProjects(page);
  await post(page, "s3", "/work/cafe", "Keep the flag?");
  await open(page, 1920);
  const min = await laneMin(page);
  await page.setViewportSize({ width: Math.ceil(3 * min + 64) - 2, height: 800 });

  const shop = await box(lane(page, "/work/shop"));
  const till = await box(lane(page, "/work/till"));
  const cafe = await box(lane(page, "/work/cafe"));

  near(till.top, shop.top, "the till lane's top");
  expect(cafe.top, "cafe should wrap below shop").toBeGreaterThanOrEqual(shop.bottom - 1);
  await expectNoSidewaysScroll(page);
});

test("on a phone every lane is the full width, one under another", async ({ page }) => {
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
});

test("a window narrower than the minimum width keeps each lane the full width", async ({
  page,
}) => {
  await twoProjects(page);
  await open(page, 400);

  const w = await pageWidth(page);
  const shop = await box(lane(page, "/work/shop"));
  const till = await box(lane(page, "/work/till"));

  near(shop.width, w, "the shop lane's width");
  near(till.width, w, "the till lane's width");
  await expectNoSidewaysScroll(page);
});

test("l walks a lane's stacks top to bottom, then the next lane", async ({ page }) => {
  await post(page, "s1", "/work/shop", "Which port?");
  await post(page, "s2", "/work/till", "Which title?");
  await post(page, "s3", "/work/shop", "Keep the flag?", "story-3");
  await open(page, 1600);
  await page.keyboard.press("j");
  await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("l");

  await expect(page.locator("#card-c3")).toHaveAttribute("data-place", "focused");
  const stack = (card: string) =>
    page.locator('[data-piece="stack"]', { has: page.locator(`#card-${card}`) });
  const first = await box(stack("c1"));
  const second = await box(stack("c3"));
  expect(second.top, "c3's stack should be under c1's stack").toBeGreaterThanOrEqual(
    first.bottom - 1,
  );
  const shop = await box(lane(page, "/work/shop"));
  expect(second.left, "c3's stack should be inside the shop lane").toBeGreaterThanOrEqual(
    shop.left - 1,
  );
  expect(second.right, "c3's stack should be inside the shop lane").toBeLessThanOrEqual(
    shop.right + 1,
  );
});

test("l from a lane's last stack moves to the lane on its right", async ({ page }) => {
  await post(page, "s1", "/work/shop", "Which port?");
  await post(page, "s2", "/work/till", "Which title?");
  await post(page, "s3", "/work/shop", "Keep the flag?", "story-3");
  await open(page, 1600);
  await page.keyboard.press("j");
  await page.keyboard.press("l");
  await expect(page.locator("#card-c3")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("l");

  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
});
