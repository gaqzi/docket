// Browser tests of the page's layout on a phone: the layout viewport, the start
// button clear of the bar's heading and the masthead's summary, with and without
// its "Not sent yet" mark, a card
// and its answer field at 390 pixels, long words that must wrap, the bead
// panel and the report box 8 pixels inside each edge, where the narrow layout
// starts (600 against 601 pixels), and the desktop report box that keeps its
// width. Also the size of the text in the answer field and the report box's
// field: 16 pixels or more on the phone, upright and sideways, below which a
// phone zooms in on the field, and 14 pixels in the answer field with a mouse,
// at 1280 and 390. And 16 pixels or more on the phone in a text input added to
// a card, the page having none of its own. And, on the phone, upright and
// sideways, a card's opened detail: its paragraph at 13 pixels under the
// question's 16, and its size adjustment, like the html element's, 100%, without
// which an iPhone enlarges text by itself. These alone prove that layout, those
// sizes and that adjustment; all are seen only by a browser. The zoom and the
// enlarging themselves Chromium does not show. A phone is a context with isMobile (which is what makes Chromium
// honour the viewport tag), hasTouch and 390x844. That both shells carry the
// viewport tag is a go test (internal/server/styleguide_test.go). park and Use
// on the field's line in a wide window is e2e/threads/answer-field.spec.ts; which
// keycaps show on a touch screen is e2e/kit/keycaps-by-device.spec.ts. The steps on
// the bar alone prove its rows at 375, 800 and 801 with long tab names, each
// name whole on one line at 375 and 801, the start button, with and without its
// mark, on the heading's row at 375 and in the one row at 801, and that the bead panel and the report
// box open below it on the phone. And that with a mouse at 390 and 360, with
// every tab's name long, each part of the bar is inside it, the content below
// it.
//
// And, with a mouse and twelve unhandled reports: at 1080 and 1141 the bar is
// one row and each part inside it, with the longest names (an idle count,
// "Feed (10)" and "Reports (12)"). At 437, below the 450 where the taller mouse
// bar ends, the bar is 104 pixels with the usual names and 138 with
// "Feed (10)". At 451 it is 68 with the usual names, and 102 with "Feed (10)"
// and with the longest names: 102 is the height every "long" set of names gets
// up to 480, which the longest names need and "Feed (10)" does not. At 481 the
// bar is 68 with "Feed (10)". At each of these widths each part is inside it.
//
// Also, on the phone, that the page is told it is one: Shift then Enter leaves a
// new line in the answer field, and an Enter that carries Shift with no Shift
// keydown before it, which an iPhone sends when it turns Shift on by itself,
// answers the card. Chromium does not show the iPhone's keyboard. The other
// cases, in both text boxes, and Enter on a computer are elm-test
// (web/tests/Kit/ControlsTest.elm, web/tests/Threads/CardViewTest.elm,
// web/tests/Reports/ReporterViewTest.elm, web/tests/Threads/AnswerTest.elm,
// web/tests/Reports/ReporterTest.elm).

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
import { Server, startServer } from "../helpers/docket";
import { bar, barBottom } from "../helpers/screen";

// The stand-in bd of e2e/page/bead-modal.spec.ts: it knows prefix sh and bead sh-12.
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

const sizeAdjust = (l: Locator) =>
  l.evaluate((el) => getComputedStyle(el).getPropertyValue("text-size-adjust"));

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

// Whether the bar's start button is whole on the screen and covers none of the
// text of the bar's heading and the masthead's summary line.
async function expectHeadingAndSummaryClear(page: Page) {
  const button = page.locator('[data-piece="start-button"]');
  await expect(button).toBeInViewport({ ratio: 1 });
  const b = await box(button);
  for (const [name, text] of [
    ["heading", bar(page).getByRole("heading", { name: "Docket" })],
    ["summary line", page.locator('[data-piece="masthead"] [data-part="summary"]')],
  ] as const) {
    await expect(text).toBeVisible();
    const covered = await text.evaluate((el, b) => {
      const range = document.createRange();
      range.selectNodeContents(el);
      return [...range.getClientRects()].some(
        (r) =>
          r.left < b.right &&
          r.right > b.left &&
          r.top < b.bottom &&
          r.bottom > b.top,
      );
    }, b);
    expect(covered, `the start button should not cover the ${name}`).toBe(false);
  }
}

// Reloads the page holding a stored start that never gets through, so that the
// hidden form's mark stays on the start button.
async function reloadWithUnsentStart(page: Page) {
  await page.context().route("**/api/sessions/start", (route) => route.abort());
  await page.evaluate(() =>
    localStorage.setItem(
      "docket.unsent",
      JSON.stringify([
        { id: "p:s1", start: { project: "docket", mode: "auto", prompt: "go" } },
      ]),
    ),
  );

  await page.reload();

  await expect(page.locator('[data-piece="start-button"]')).toContainText("Not sent yet");
}

// The heading, the start button and Report share the bar's first row, side by
// side, and the tabs are below them.
async function expectButtonsOnFirstRow(page: Page) {
  const { title, start, links, report } = await barBoxes(page);
  for (const [name, button] of [
    ["the start button", start],
    ["Report", report],
  ] as const) {
    expect(button.top, `Docket and ${name} should share a row`).toBeLessThan(title.bottom);
    expect(title.top, `Docket and ${name} should share a row`).toBeLessThan(button.bottom);
    expect(button.top, `${name} should be inside the window`).toBeGreaterThanOrEqual(0);
    for (const link of links) {
      expect(link.top, `the tabs should be below ${name}`).toBeGreaterThanOrEqual(button.bottom - 0.5);
    }
  }
  expect(start.left, "the start button should be clear of Docket").toBeGreaterThanOrEqual(title.right - 0.5);
  expect(start.right, "the start button should be clear of Report").toBeLessThanOrEqual(report.left + 0.5);
  await expectNoSidewaysScroll(page);
}

// The start button's words and its mark, one entry each, take as many lines as
// startLines says: the mark is a second line of the button, and neither wraps.
async function expectOneRow(page: Page, startLines: number[]) {
  const { title, start, links, report } = await barBoxes(page);
  for (const link of links) expectTextFits(link);
  expect
    .soft(start.textLines, "neither the start button's words nor its mark should wrap")
    .toEqual(startLines);
  for (const part of [...links, report]) {
    expect.soft(part.lines, "nothing in the bar should wrap").toBe(1);
  }
  for (const part of [...links, start, report]) {
    expect(part.top, "the bar should be one row").toBeLessThan(title.bottom);
    expect(part.bottom, "the bar should be one row").toBeGreaterThan(title.top);
  }
  await expectNoSidewaysScroll(page);
}

test("the page fits a phone's width", async ({ browser, request, page: mouse }) => {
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

  const opener = page.getByRole("button", { name: /^Start a session/ });

  await test.step("the start button leaves the heading and summary clear", async () => {
    await expect(opener).not.toContainText("Not sent yet");

    await expectHeadingAndSummaryClear(page);
  });

  await test.step("marked as not sent, the start button still leaves them clear", async () => {
    await reloadWithUnsentStart(page);

    await expect(card(page, "c1")).toContainText(question);
    await expectHeadingAndSummaryClear(page);
  });

  await test.step("at 375 the long tab names are on one line, under Docket and the buttons", async () => {
    for (let i = 0; i < 11; i++) await postQuestion(request, "s1", `Which one, ${i + 2}?`);
    await showLongTabNames(page);
    await page.setViewportSize({ width: 375, height: 812 });

    // Without the stored start of the step above.
    await page.evaluate(() => localStorage.removeItem("docket.unsent"));
    await page.reload();

    await expect(opener).not.toContainText("Not sent yet");
    await expectTabNames(page);
    const { title, links, report } = await barBoxes(page);
    for (const link of links) {
      expect.soft(link.lines, "a tab's name should not wrap").toBe(1);
      expectTextFits(link);
      expect(link.top, "the tabs should share one line").toBe(links[0].top);
      expect(link.top, "the tabs should be below Docket").toBeGreaterThanOrEqual(title.bottom - 0.5);
      expect(link.top, "the tabs should be below Report").toBeGreaterThanOrEqual(report.bottom - 0.5);
    }
    expect(report.top, "Docket and Report should share a row").toBeLessThan(title.bottom);
    expect(title.top, "Docket and Report should share a row").toBeLessThan(report.bottom);
    await expect(bar(page).locator('[data-piece="tabs"] a').first()).toHaveCSS("font-size", "13px");
    await expectButtonsOnFirstRow(page);

    await test.step("with the start button marked as not sent", async () => {
      await reloadWithUnsentStart(page);

      await expectTabNames(page);
      await expectButtonsOnFirstRow(page);
    });
  });

  await test.step("with a mouse the bar is two rows at 800 and one at 801, and with the longest names one at 1080 and 1141", async () => {
    await showLongTabNames(mouse);
    await openAtWidth(mouse, 801);
    await expectTabNames(mouse);

    await test.step("801", async () => {
      await expectOneRow(mouse, [1]);
    });

    await test.step("801 with the start button marked as not sent", async () => {
      await reloadWithUnsentStart(mouse);

      await expectTabNames(mouse);
      await expectOneRow(mouse, [1, 1]);
    });

    await test.step("800", async () => {
      await mouse.setViewportSize({ width: 800, height: 800 });

      const { title, links } = await barBoxes(mouse);
      for (const link of links) {
        expect(link.top, "the tabs should be on a second row").toBeGreaterThanOrEqual(title.bottom - 0.5);
      }
    });

    const longest = await openWithNames(browser, 1080, longestNames);
    for (const width of [1080, 1141]) {
      await test.step(`${width} with the longest names`, async () => {
        await longest.setViewportSize({ width, height: 800 });

        expect.soft(await outsideBar(longest), "each part should be inside the bar").toEqual([]);
        await expectOneRow(longest, [1]);
      });
    }
  });

  // Last, as the entries stay on the server and give the Feed tab a count.
  await test.step("at 390 and 360, with every tab's name long, the tabs and the entries are whole and clear of each other", async () => {
    for (let i = 1; i <= 10; i++) {
      const posted = await request.post(`${server.url}/api/feed`, {
        headers: { "Docket-Change": `setup:f${i}` },
        data: { session: "s1", project: shop, title: `Landed sh-${i}`, text: "It is on main." },
      });
      expect(posted.status(), "POST /api/feed should succeed").toBe(200);
    }

    for (const width of [390, 360]) {
      await test.step(`${width}`, async () => {
        await page.setViewportSize({ width, height: 800 });
        await page.goto(`${server.url}/feed`);

        await expect(bar(page).locator('[data-piece="tabs"] a')).toHaveText([
          "Threads (12)",
          "Work (12 blocked)",
          "Backlog (123 ready)",
          "Feed (10)",
        ]);
        await expect(page.locator('[data-piece="feed-entry"]')).toHaveCount(10);
        expect(await longTabsFit(page, width)).toEqual({ sideways: false, unwhole: [], underBar: false });
      });
    }
  });

  await test.step("with a mouse at 390 and 360, with every tab's name long, all of the bar is inside it and the content below it", async () => {
    // Without the stored start of the mouse's step above.
    await mouse.evaluate(() => localStorage.removeItem("docket.unsent"));

    for (const width of [390, 360]) {
      await test.step(`${width}`, async () => {
        await mouse.setViewportSize({ width, height: 800 });
        await mouse.goto(`${server.url}/feed`);

        await expect(bar(mouse).locator('[data-piece="tabs"] a')).toHaveText([
          "Threads (12)",
          "Work (12 blocked)",
          "Backlog (123 ready)",
          "Feed (10)",
        ]);
        await expect(mouse.locator('[data-piece="feed-entry"]')).toHaveCount(10);
        expect({
          ...(await longTabsFit(mouse, width)),
          outsideBar: await outsideBar(mouse),
        }).toEqual({ sideways: false, unwhole: [], underBar: false, outsideBar: [] });
      });
    }
  });

  await test.step("with a mouse the bar holds its rows on both sides of 450", async () => {
    for (const { names, label, heights } of [
      { names: usualNames, label: "the usual names", heights: [[437, 104], [451, 68]] },
      { names: longNames, label: "long names", heights: [[437, 138], [451, 102], [481, 68]] },
      { names: longestNames, label: "the longest names", heights: [[451, 102]] },
    ]) {
      const sized = await openWithNames(browser, heights[0][0], names);
      for (const [width, height] of heights) {
        await test.step(`${width} with ${label}`, async () => {
          await sized.setViewportSize({ width, height: 800 });

          expect.soft(await outsideBar(sized), `at ${width} with ${label} each part should be inside the bar`).toEqual([]);
          expect.soft(await barBottom(sized), `at ${width} with ${label} the bar's height`).toBe(height);
        });
      }
    }
  });

  // A handler of showLongTabNames may still be fetching, and closing its
  // context disposes what it fetched, so that fulfilling with it throws.
  for (const routed of browser.contexts()) {
    await routed.unrouteAll({ behavior: "ignoreErrors" });
    // Playwright closes the context of its own page.
    if (routed !== mouse.context()) await routed.close();
  }
});

// What does not fit at this width, on a page not yet scrolled: a tab or an
// entry reaching outside the window, a tab whose name runs out of its box, that
// reaches below the bar or lies under something, and content under the bar.
const longTabsFit = (page: Page, width: number) =>
  page.evaluate((width) => {
    const bar = document.querySelector('[data-piece="bar"]')!.getBoundingClientRect();
    const tabs = [...document.querySelectorAll('[data-piece="tabs"] a')];
    const entries = [...document.querySelectorAll('[data-piece="feed-entry"]')];
    const outside = (r: DOMRect) => r.left < -0.5 || r.right > width + 0.5;
    const unwhole = tabs.filter((tab) => {
      const box = tab.getBoundingClientRect();
      const text = document.createRange();
      text.selectNodeContents(tab);
      const atMiddle = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
      return (
        outside(box) ||
        box.bottom > bar.bottom + 0.5 ||
        !tab.contains(atMiddle) ||
        [...text.getClientRects()].some((r) => r.left < box.left - 0.5 || r.right > box.right + 0.5)
      );
    });
    return {
      sideways: document.documentElement.scrollWidth > width,
      unwhole: [...unwhole, ...entries.filter((e) => outside(e.getBoundingClientRect()))].map(
        (el) => el.textContent?.slice(0, 40),
      ),
      underBar: entries[0].getBoundingClientRect().top < bar.bottom - 0.5,
    };
  }, width);

// The bar's children and tab links that are not drawn wholly inside the bar.
const outsideBar = (page: Page) =>
  bar(page).evaluate((el) => {
    const around = el.getBoundingClientRect();
    return [...el.querySelectorAll(':scope > *, [data-piece="tabs"] a')]
      .filter((part) => {
        const r = part.getBoundingClientRect();
        return (
          r.width === 0 ||
          r.top < around.top - 0.5 ||
          r.bottom > around.bottom + 0.5 ||
          r.left < around.left - 0.5 ||
          r.right > around.right + 0.5
        );
      })
      .map((part) => part.textContent?.slice(0, 40));
  });

type Names = { tabs: string[]; size: string; unread: number; idle: number };

const usualNames: Names = {
  tabs: ["Threads (12)", "Work (12 blocked)", "Backlog (123 ready)", "Feed"],
  size: "full",
  unread: 0,
  idle: 0,
};
const longNames: Names = {
  tabs: ["Threads (12)", "Work (12 blocked)", "Backlog (123 ready)", "Feed (10)"],
  size: "long",
  unread: 10,
  idle: 0,
};
const longestNames: Names = {
  tabs: ["Threads (12)", "Work (12 blocked, 3 idle)", "Backlog (123 ready)", "Feed (10)"],
  size: "long",
  unread: 10,
  idle: 3,
};

// A page with a mouse, in a context of its own so that it holds no board yet,
// whose tabs read these names and whose Reports button counts twelve.
async function openWithNames(browser: Browser, width: number, names: Names) {
  const page = await (await browser.newContext()).newPage();
  await showLongTabNames(page, (board) => {
    board.reports = Array.from({ length: 12 }, (_, i) => ({ id: `r${i + 1}` }));
    board.feed = Array.from({ length: names.unread }, (_, i) => ({
      id: `f${i}`,
      at: 0,
      session: "s1",
      name: "",
      project: shop,
      projectName: "shop",
      title: "Landed",
      titleDoc: [],
      doc: [],
    }));
    board.sessions.push(
      ...Array.from({ length: names.idle }, (_, i) => ({
        session: `idle-${i}`,
        project: shop,
        cards: [],
        idleSince: 0,
      })),
    );
  });
  await openAtWidth(page, width);

  const tabs = page.locator('[data-piece="bar"] [data-piece="tabs"]');
  await expect(tabs.locator("a")).toHaveText(names.tabs);
  await expect(tabs).toHaveAttribute("data-names", names.size);
  await expect(page.locator('[data-piece="reports-button"]')).toHaveText("Reports (12)");
  return page;
}

// Twelve open threads, twelve units blocked in their terminal and 123 ready
// beads: the board and the backlog as docket answers them, with those added,
// and with whatever else alter changes on the board.
async function showLongTabNames(page: Page, alter: (board: any) => void = () => {}) {
  const unit = (i: number) => ({
    unit: `sh-${i}`,
    project: shop,
    title: "Blocked",
    standing: "blocked",
    step: "",
    waitingOn: "human",
  });
  const bead = (i: number) => ({
    id: `sh-${i}`,
    title: "Ready",
    status: "open",
    priority: 2,
    type: "task",
    labels: [],
    ready: true,
  });
  await page.context().route(
    (url) => url.pathname === "/api/board",
    async (route) => {
      const response = await route.fetch();
      if (response.status() !== 200) return route.fulfill({ response });
      const board = await response.json();
      board.units = Array.from({ length: 12 }, (_, i) => unit(i));
      alter(board);
      await route.fulfill({ response, json: board });
    },
  );
  await page.context().route(
    (url) => url.pathname === "/api/backlog",
    (route) =>
      route.fulfill({
        json: {
          projects: [{ project: shop, name: "shop", beads: Array.from({ length: 123 }, (_, i) => bead(i)) }],
        },
      }),
  );
}

const expectTabNames = (page: Page) =>
  expect(page.locator('[data-piece="bar"] [data-piece="tabs"] a')).toHaveText([
    "Threads (12)",
    "Work (12 blocked)",
    "Backlog (123 ready)",
    "Feed",
  ]);

// A part's box and its lines, counted by its height: a flex item is one box
// however its text wraps. A tab also gives where its text ends, which the box
// does not show when the text runs out of it, and where the text has to end:
// the next tab, or the bar's padding.
const barBoxes = (page: Page) =>
  bar(page).evaluate((el) => {
    const of = (e: Element) => {
      const r = e.getBoundingClientRect();
      const style = getComputedStyle(e);
      const around = [
        style.paddingTop,
        style.paddingBottom,
        style.borderTopWidth,
        style.borderBottomWidth,
      ].reduce((sum, width) => sum + parseFloat(width), 0);
      const lines = Math.round((r.height - around) / parseFloat(style.lineHeight));
      return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, lines };
    };
    const barEnd = el.getBoundingClientRect().right - parseFloat(getComputedStyle(el).paddingRight);
    const tabs = Array.from(el.querySelectorAll('[data-piece="tabs"] a'));
    return {
      title: of(el.querySelector("h1")!),
      start: {
        ...of(el.querySelector("#start-button")!),
        textLines: Array.from(el.querySelector("#start-button")!.childNodes, (node) => {
          const text = document.createRange();
          text.selectNodeContents(node);
          return text.getClientRects().length;
        }),
      },
      report: of(el.querySelector("#report-button")!),
      links: tabs.map((tab, i) => {
        const text = document.createRange();
        text.selectNodeContents(tab);
        const next = tabs[i + 1];
        return {
          ...of(tab),
          name: tab.textContent,
          textRight: text.getBoundingClientRect().right,
          nextLeft: next ? next.getBoundingClientRect().left : barEnd,
          barEnd,
        };
      }),
    };
  });

type Tab = Awaited<ReturnType<typeof barBoxes>>["links"][number];

function expectTextFits(tab: Tab) {
  expect
    .soft(tab.textRight, `${tab.name}: the text should end inside its own box`)
    .toBeLessThanOrEqual(tab.right + 0.5);
  expect
    .soft(tab.textRight, `${tab.name}: the text should end inside the bar's padding`)
    .toBeLessThanOrEqual(tab.barEnd + 0.5);
  expect
    .soft(tab.textRight, `${tab.name}: the text should be clear of what follows`)
    .toBeLessThanOrEqual(tab.nextLeft + 0.5);
}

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

async function postDetail(
  request: APIRequestContext,
  session: string,
  question: string,
  detail: { title: string; body: string },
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
          details: [detail],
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
  request,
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

  await postDetail(request, "s2", "Which port should the proxy listen on?", {
    title: "Today",
    body: "We use 4747.",
  });

  for (const [way, viewport] of [
    ["upright", { width: 390, height: 844 }],
    ["sideways", { width: 844, height: 390 }],
  ] as const) {
    await test.step(`held ${way}, a card's opened detail keeps the size the page gives it`, async () => {
      await page.setViewportSize(viewport);
      await page.reload();
      const detailed = card(page, "c2");
      const paragraph = detailed.locator("details p", { hasText: "We use 4747." });

      await detailed.locator("summary", { hasText: "Today" }).tap();

      await expect(paragraph).toBeVisible();
      expect
        .soft(
          {
            sizeAdjust: await sizeAdjust(paragraph),
            paragraphFontSize: await fontSize(paragraph),
            questionFontSize: await fontSize(detailed.locator('[data-part="question"]')),
          },
          `the detail's paragraph and the question, held ${way}`,
        )
        .toEqual({ sizeAdjust: "100%", paragraphFontSize: 13, questionFontSize: 16 });
    });
  }

  await test.step("the page's html element has the size adjustment 100%", async () => {
    expect(await sizeAdjust(page.locator("html")), "the html element's size adjustment").toBe("100%");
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

  await test.step("the bead panel opens below the bar", async () => {
    const bottom = await barBottom(page);
    expect((await box(panel)).top, "the panel's top").toBeGreaterThanOrEqual(bottom);
  });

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
    expect(b.top, "the box should open below the bar").toBeGreaterThanOrEqual(await barBottom(page));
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
