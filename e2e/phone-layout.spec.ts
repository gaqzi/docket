// Browser tests of the page's layout on a phone: the layout viewport, a card
// and its answer field at 390 pixels, long words that must wrap, the bead
// panel and the report box 8 pixels inside each edge, where the narrow layout
// starts (600 against 601 pixels), and the desktop report box that keeps its
// width. Also the size of the text in the answer field and the report box's
// field: 16 pixels or more on the phone, upright and sideways, below which a
// phone zooms in on the field, and 14 pixels in the answer field with a mouse,
// at 1280 and 390. And 16 pixels or more on the phone in a text input added to
// a card, the page having none of its own. These alone prove that layout and
// those sizes; both are seen only by a browser. The zoom itself Chromium does
// not show. A phone is a context with isMobile (which is what makes Chromium
// honour the viewport tag), hasTouch and 390x844. That both shells carry the
// viewport tag is a go test (internal/server/styleguide_test.go). park and Use
// on the field's line in a wide window is answer-textarea.spec.ts; which
// keycaps show on a touch screen is keycaps-by-device.spec.ts.
//
// Also, on the phone, that the page is told it is one: Shift then Enter leaves a
// new line in the answer field, and an Enter that carries Shift with no Shift
// keydown before it, which an iPhone sends when it turns Shift on by itself,
// answers the card. Chromium does not show the iPhone's keyboard. The other
// cases, in both text boxes, and Enter on a computer are elm-test
// (web/tests/PieceTest.elm, MainTest.elm, ReporterTest.elm).

import {
  test,
  expect,
  APIRequestContext,
  Browser,
  Locator,
  Page,
} from "@playwright/test";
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
      kind: "story",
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

const fontSize = (l: Locator) =>
  l.evaluate((el) => parseFloat(getComputedStyle(el).fontSize));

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

async function postQuestion(
  request: APIRequestContext,
  session: string,
  question: string,
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session,
      project: shop,
      source: "story-2",
      kind: "story",
      briefing: "the next step",
      asks: [
        {
          question,
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is still in use.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

test("a long path in a question does not push the page sideways", async ({
  browser,
  request,
}) => {
  const path =
    "/home/ba/workspace/docket/.claude/worktrees/feature-dk-5lb.43-phone-layout";
  await postQuestion(request, "s2", `Should ${path} be kept?`);
  const { page, context } = await openOnPhone(browser);

  await expect(card(page, "c2")).toContainText(path);

  await expectNoSidewaysScroll(page);

  await test.step("a long URL", async () => {
    const url = "https://example.com/" + "a".repeat(100);

    await postQuestion(request, "s3", `Should ${url} be kept?`);

    await expect(card(page, "c3")).toContainText(url);
    await expectNoSidewaysScroll(page);
  });

  await context.close();
});

test("a card and its answer field take the screen's width", async ({
  browser,
  page: mouse,
}) => {
  const { page, context } = await openOnPhone(browser);

  await field(page).tap();
  await field(page).fill(longAnswer);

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

  for (const width of [1280, 390]) {
    await test.step(`with a mouse at ${width}, the field's text stays 14 pixels`, async () => {
      await openAtWidth(mouse, width);

      expect(await fontSize(field(mouse)), "the answer field's font size").toBe(14);
    });
  }

  await test.step("the field's text is big enough not to zoom the phone", async () => {
    expect(
      await fontSize(field(page)),
      "the answer field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("a text input added to the card is big enough not to zoom the phone", async () => {
    await card(page, "c1").evaluate((el) => {
      const input = document.createElement("input");
      input.type = "text";
      el.append(input);
    });

    expect(
      await fontSize(card(page, "c1").locator('input[type="text"]')),
      "the added input's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("held sideways, the answer field's text is big enough not to zoom the phone", async () => {
    await page.setViewportSize({ width: 844, height: 390 });

    expect(
      await fontSize(field(page)),
      "the answer field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("Shift then Enter leaves a new line in the box", async () => {
    await field(page).fill("port 8080");
    await field(page).press("Shift");
    await field(page).press("Enter");

    await expect(field(page)).toHaveValue("port 8080\n");
    await expect(card(page, "c1")).toHaveAttribute("data-state", "open");
  });

  await test.step("Enter with the phone's own Shift answers the card", async () => {
    await field(page).fill("port 9090");
    // press("Shift+Enter") would send a Shift keydown first, as a tap does.
    await field(page).dispatchEvent("keydown", { key: "Enter", shiftKey: true });

    await expect(card(page, "c1")).toHaveAttribute(
      "data-state",
      "answered, typed",
    );
  });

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

  await test.step("the report box", async () => {
    await panel.getByRole("button", { name: "Close" }).tap();
    await expect(panel).toHaveCount(0);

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
  });

  const reportText = page.locator('#report-box textarea[data-part="text"]');

  await test.step("the report box's field is big enough not to zoom the phone", async () => {
    expect(
      await fontSize(reportText),
      "the report field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("held sideways, the report box's field is big enough not to zoom the phone", async () => {
    await page.setViewportSize({ width: 844, height: 390 });

    expect(
      await fontSize(reportText),
      "the report field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await context.close();
});

test("park and Use are below the field at 600", async ({ page }) => {
  await openAtWidth(page, 600);

  await field(page).focus();

  await expect(field(page)).toBeFocused();
  const f = await box(field(page));
  for (const b of [await box(park(page)), await box(use(page))]) {
    expect(b.top, "park and Use should be below the field").toBeGreaterThanOrEqual(
      f.bottom - 0.5,
    );
  }

  await test.step("601", async () => {
    await page.setViewportSize({ width: 601, height: 800 });

    const f = await box(field(page));
    for (const b of [await box(park(page)), await box(use(page))]) {
      expect(b.top, "park and Use should share the field's line").toBeLessThan(
        f.bottom,
      );
      expect(b.bottom, "park and Use should share the field's line").toBeGreaterThan(
        f.top,
      );
    }
  });
});

test("a desktop window keeps its report box width", async ({ page }) => {
  await openAtWidth(page, 1280);

  await page.locator("#report-button").click();

  const b = await box(page.locator("#report-box"));
  expect(b.right - b.left, "the report box should be 320 pixels wide").toBe(320);
});
