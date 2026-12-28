// Browser tests of the bar on a phone and at the widths where it changes its
// rows. They alone prove the layout viewport and that each part of the bar is
// inside it, whole and clear of the others.
// The cases: the Elm and Go tests of page.

import { test, expect, Browser, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { bar, barBottom, box, openAtWidth, openOnPhone, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";

const question =
  "Which port should the proxy listen on while the old one is still bound?";
const shop = "/work/shop";

let server: Server;

const ask = (question: string, options = ["yes", "no"], why = "It is still in use.") =>
  session(server.url, "s1", shop).asks([{ question, options, why }]);

test.beforeEach(async () => {
  server = await startServer();
  await ask(question, ["8080", "9090"], "Both are free; sh-12 holds the proxy.");
});

test.afterEach(() => server?.stop());

const card = (page: Page, id: string) => page.locator(`#card-${id}`);

async function openPhone(browser: Browser) {
  const phone = await openOnPhone(browser, server.url);
  await expect(card(phone.page, "c1")).toContainText(question);
  return phone;
}

async function openDocketAt(page: Page, width: number) {
  await openAtWidth(page, server.url, width);
  await expect(card(page, "c1")).toContainText(question);
}

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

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

test("the page fits a phone's width", async ({ browser, page: mouse }) => {
  const { page, context } = await openPhone(browser);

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
    for (let i = 0; i < 11; i++) await ask(`Which one, ${i + 2}?`);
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
    await openDocketAt(mouse, 801);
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
      await session(server.url, "s1", shop).putsOnFeed(`Landed sh-${i}`, "It is on main.");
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
  await openDocketAt(page, width);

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
