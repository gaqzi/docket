// Browser tests of the page's layout on a phone: the viewport tag, a card and
// its answer field at 390 pixels, the bead panel and the report box 8 pixels
// inside each edge, where the narrow layout starts (600 against 601 pixels),
// and the desktop report box that keeps its width. A layout is seen only by a
// browser, so these run in Chromium; a phone is a context with isMobile (which
// is what makes Chromium honour the viewport tag), hasTouch and 390x844.
// Which keycaps show on a touch screen is keycaps-by-device.spec.ts; the
// answer field's cap on a wide screen is answer-textarea.spec.ts. The widths
// 600, 601 and 1280 are the one Scenario Outline, each a row of one test.

import { test, expect, Browser, Locator, Page } from "@playwright/test";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "./server";

// The stand-in bd of bead-links.spec.ts: it knows prefix sh and bead sh-12.
const standIn = `#!/bin/sh
if [ "$1" = "config" ] && [ "$2" = "get" ] && [ "$3" = "issue_prefix" ]; then
  cat .fixture/prefix
  exit 0
fi
if [ "$1" = "show" ] && [ "$2" = "--json" ] && [ "$3" = "--" ]; then
  if [ -f ".fixture/$4.json" ]; then
    cat ".fixture/$4.json"
    exit 0
  fi
  echo "Error: no issue found matching \\"$4\\" (not found)" >&2
  exit 1
fi
echo "unexpected bd call: $*" >&2
exit 2
`;

const question =
  "Which port should the proxy listen on while the old one is still bound?";
const longAnswer =
  "port 8080 unless the proxy already holds it, in which case take 9090";

let server: Server;
let tmp: string;
let shop: string;
const servers: Server[] = [];

test.beforeAll(() => {
  tmp = mkdtempSync(join(tmpdir(), "docket-phone-"));
  const bin = join(tmp, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "bd"), standIn);
  chmodSync(join(bin, "bd"), 0o755);
  shop = join(tmp, "shop");
  mkdirSync(join(shop, ".fixture"), { recursive: true });
  writeFileSync(join(shop, ".fixture", "prefix"), "sh\n");
  writeFileSync(
    join(shop, ".fixture", "sh-12.json"),
    JSON.stringify([
      {
        id: "sh-12",
        title: "Ship the cart",
        status: "open",
        description: "Carts are kept a day.",
        design: "",
        acceptance_criteria: "",
        notes: "",
      },
    ]),
  );
});

test.afterAll(() => {
  rmSync(tmp, { recursive: true, force: true });
});

test.beforeEach(async ({ request }) => {
  server = await startServer([], undefined, {
    PATH: `${join(tmp, "bin")}:${process.env.PATH}`,
  });
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: shop,
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question,
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "Both are free; sh-12 holds the proxy.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const field = (page: Page) => card(page, "c1").locator("textarea");
const park = (page: Page) =>
  card(page, "c1").locator(".actions button", { hasText: "park" });
const use = (page: Page) =>
  card(page, "c1").locator(".actions button", { hasText: /^Use$/ });

async function openOnPhone(browser: Browser) {
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
  });
  const page = await context.newPage();
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText(question);
  return { page, context };
}

async function openAtWidth(page: Page, width: number) {
  await page.setViewportSize({ width, height: 800 });
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText(question);
}

type Box = { left: number; right: number; top: number; bottom: number };

async function box(l: Locator): Promise<Box> {
  await expect(l).toBeVisible();
  const b = (await l.boundingBox())!;
  return { left: b.x, right: b.x + b.width, top: b.y, bottom: b.y + b.height };
}

async function expectNoSidewaysScroll(page: Page) {
  const w = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(w.scroll, "the page should not scroll sideways").toBe(w.client);
}

for (const path of ["/", "/_internal/style-guide/"]) {
  test(`GET ${path} has the viewport tag`, async ({ request }) => {
    const res = await request.get(`${server.url}${path}`);

    expect(res.status(), `GET ${path} should succeed`).toBe(200);
    expect(await res.text()).toContain(
      '<meta name="viewport" content="width=device-width, initial-scale=1">',
    );
  });
}

test("the page fits a phone's width", async ({ browser }) => {
  const { page, context } = await openOnPhone(browser);

  expect(
    await page.evaluate(() => window.innerWidth),
    "the layout viewport should be the phone's 390 pixels",
  ).toBe(390);
  expect(
    await card(page, "c1")
      .locator('[data-part="question"]')
      .evaluate((el) => getComputedStyle(el).fontSize),
    "the question should be drawn at 16 pixels",
  ).toBe("16px");
  await expectNoSidewaysScroll(page);

  await context.close();
});

for (const [what, word] of [
  [
    "a long path",
    "/home/ba/workspace/docket/.claude/worktrees/feature-dk-5lb.43-phone-layout",
  ],
  ["a long URL", "https://example.com/" + "a".repeat(100)],
] as const) {
  test(`${what} in a question does not push the page sideways`, async ({
    browser,
    request,
  }) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s2",
        project: shop,
        source: "story-2",
        briefing: "the next step",
        asks: [
          {
            question: `Should ${word} be kept?`,
            options: ["yes", "no"],
            recommendation: "yes",
            why: "It is still in use.",
          },
        ],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
    const { page, context } = await openOnPhone(browser);

    await expect(page.locator("#card-c2")).toContainText(word);

    await expectNoSidewaysScroll(page);

    await context.close();
  });
}

test("a card and its answer field take the screen's width", async ({
  browser,
}) => {
  const { page, context } = await openOnPhone(browser);

  await field(page).tap();
  await page.keyboard.type(longAnswer);

  await expect(field(page)).toHaveValue(longAnswer);
  const pad = await page.evaluate(() => {
    const px = (e: Element, p: string) =>
      parseFloat(getComputedStyle(e).getPropertyValue(p));
    const side = (e: Element) => ({
      left: px(e, "margin-left") + px(e, "padding-left"),
      right: px(e, "margin-right") + px(e, "padding-right"),
    });
    const h = side(document.documentElement);
    const b = side(document.body);
    return { left: h.left + b.left, right: h.right + b.right };
  });
  const c = await box(card(page, "c1"));
  expect(c.left, "c1 should start at the page's left padding").toBeCloseTo(
    pad.left,
    1,
  );
  expect(c.right, "c1 should end at the page's right padding").toBeCloseTo(
    390 - pad.right,
    1,
  );
  const column = await box(card(page, "c1").locator(":scope > div"));
  const f = await box(field(page));
  expect(f.left, "the field should start at the text column").toBeCloseTo(
    column.left,
    1,
  );
  expect(f.right, "the field should end at the text column").toBeCloseTo(
    column.right,
    1,
  );
  const p = await box(park(page));
  const u = await box(use(page));
  for (const [name, b] of [
    ["park", p],
    ["Use", u],
  ] as const) {
    expect(b.top, `${name} should be below the field`).toBeGreaterThanOrEqual(
      f.bottom - 0.5,
    );
    expect(b.left, `${name} should be whole inside the page`).toBeGreaterThanOrEqual(
      0,
    );
    expect(b.right, `${name} should be whole inside the page`).toBeLessThanOrEqual(
      390,
    );
  }
  await expectNoSidewaysScroll(page);

  await context.close();
});

test("the bead panel fits a phone", async ({ browser }) => {
  const { page, context } = await openOnPhone(browser);

  await card(page, "c1")
    .locator('a[data-part="bead-link"]', { hasText: /^sh-12$/ })
    .tap();

  const panel = page.locator('[data-piece="bead-panel"]');
  await expect(panel).toHaveAttribute("data-state", "shown");
  const b = await box(panel);
  expect(b.left, "the panel should be 8 pixels inside the left edge").toBeCloseTo(
    8,
    1,
  );
  expect(
    b.right,
    "the panel should be 8 pixels inside the right edge",
  ).toBeCloseTo(390 - 8, 1);
  await expectNoSidewaysScroll(page);

  await context.close();
});

test("the report box fits a phone", async ({ browser }) => {
  const { page, context } = await openOnPhone(browser);

  await page.locator("#report-button").tap();

  const b = await box(page.locator("#report-box"));
  expect(b.left, "the box should be 8 pixels inside the left edge").toBeCloseTo(
    8,
    1,
  );
  expect(b.right, "the box should be 8 pixels inside the right edge").toBeCloseTo(
    390 - 8,
    1,
  );
  await expectNoSidewaysScroll(page);

  await context.close();
});

for (const [width, where] of [
  [600, "on the line below"],
  [601, "on the same line as"],
  [1280, "on the same line as"],
] as const) {
  test(`park and Use are ${where} the answer field in a window ${width} pixels wide`, async ({
    page,
  }) => {
    await openAtWidth(page, width);

    await field(page).focus();

    await expect(field(page)).toBeFocused();
    const f = await box(field(page));
    for (const b of [await box(park(page)), await box(use(page))]) {
      if (where === "on the line below") {
        expect(b.top, "park and Use should be below the field").toBeGreaterThanOrEqual(
          f.bottom - 0.5,
        );
      } else {
        expect(b.top, "park and Use should share the field's line").toBeLessThan(
          f.bottom,
        );
        expect(b.bottom, "park and Use should share the field's line").toBeGreaterThan(
          f.top,
        );
      }
    }
  });
}

test("a desktop window keeps its report box width", async ({ page }) => {
  await openAtWidth(page, 1280);

  await page.locator("#report-button").click();

  const b = await box(page.locator("#report-box"));
  expect(b.right - b.left, "the report box should be 320 pixels wide").toBe(320);
});
