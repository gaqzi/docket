// That on a phone and where the bar changes its rows, each part of it is inside
// it, whole and clear of the others, and that the page fits the phone's width.
// The cases: the Elm and Go tests of page.

import { test, expect, Browser, Page } from "@playwright/test";
import { entries } from "../feed/you";
import { outOfReach } from "../helpers/connection";
import { Server, startServer } from "../helpers/docket";
import {
  bar, barBottom, box, openAtWidth, openOnPhone, reportsButton, sectionLinks, sidewaysBy, stacksLine, startSessionButton,
} from "../helpers/screen";
import { session } from "../helpers/session";
import { putChanges } from "../state/you";
import { questionLine, thread } from "../threads/you";
import { barBoxes, barRows, liesOverText, longNamesFit, outsideBar, type SectionBox, sectionsDrawn } from "./you";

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

async function openPhone(browser: Browser) {
  const phone = await openOnPhone(browser, server.url);
  await expect(thread(phone.page, question)).toBeVisible();
  return phone;
}

async function openAt(page: Page, width: number) {
  await openAtWidth(page, server.url, width);
  await expect(thread(page, question)).toBeVisible();
}

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

// Whether the bar's start button is whole on the screen and covers none of the
// text of the bar's heading and of the line that sums up the stacks.
async function expectHeadingAndSummaryClear(page: Page) {
  const button = startSessionButton(page);
  await expect(button).toBeInViewport({ ratio: 1 });
  const b = await box(button);
  for (const [name, text] of [
    ["heading", bar(page).getByRole("heading", { name: "Docket" })],
    ["summary line", stacksLine(page)],
  ] as const) {
    await expect(text).toBeVisible();
    const covered = await liesOverText(text, b);
    expect(covered, `the start button should not cover the ${name}`).toBe(false);
  }
}

// Reloads the page holding a stored start that never gets through, so that the
// hidden form's mark stays on the start button.
async function reloadWithUnsentStart(page: Page) {
  await outOfReach(page, "**/api/sessions/start");
  await putChanges(page, [{ id: "p:s1", start: { project: "docket", mode: "auto", prompt: "go" } }]);

  await page.reload();

  await expect(startSessionButton(page)).toContainText("Not sent yet");
}

// The heading, the start button and Report share the bar's first row, side by
// side, and the links to the sections are below them.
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
      expect(link.top, `the section names should be below ${name}`).toBeGreaterThanOrEqual(button.bottom - 0.5);
    }
  }
  expect(start.left, "the start button should be clear of Docket").toBeGreaterThanOrEqual(title.right - 0.5);
  expect(start.right, "the start button should be clear of Report").toBeLessThanOrEqual(report.left + 0.5);
  await expectNoSidewaysScroll(page);
}

// The start button's words, its keycap and its mark, one entry each, take as many
// lines as startLines says: the mark is a second line of the button, and none
// wraps. A keycap that is not shown takes none.
async function expectOneRow(page: Page, startLines: number[]) {
  const { title, start, links, report } = await barBoxes(page);
  for (const link of links) expectTextFits(link);
  expect
    .soft(start.textLines, "nothing in the start button should wrap")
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

test("the bar holds its names and buttons on a phone and in any window", async ({ browser, page: mouse }) => {
  const { page, context } = await openPhone(browser);

  expect(
    await page.evaluate(() => window.innerWidth),
    "the layout viewport should be the phone's 390 pixels",
  ).toBe(390);
  expect(
    await questionLine(thread(page, question)).evaluate((el) => getComputedStyle(el).fontSize),
    "the question should be drawn at 16 pixels",
  ).toBe("16px");
  await expectNoSidewaysScroll(page);

  await test.step("the start button leaves the heading and summary clear", async () => {
    await expect(startSessionButton(page)).not.toContainText("Not sent yet");

    await expectHeadingAndSummaryClear(page);
  });

  await test.step("marked as not sent, the start button still leaves them clear", async () => {
    await reloadWithUnsentStart(page);

    await expect(thread(page, question)).toBeVisible();
    await expectHeadingAndSummaryClear(page);
  });

  await test.step("at 375 the long section names take two lines, under Docket and the buttons", async () => {
    for (let i = 0; i < 11; i++) await ask(`Which one, ${i + 2}?`);
    await showLongSectionNames(page);
    await page.setViewportSize({ width: 375, height: 812 });

    // Without the stored start of the step above.
    await putChanges(page, []);
    await page.reload();

    await expect(startSessionButton(page)).not.toContainText("Not sent yet");
    await expectSectionNames(page);
    const { title, links, report } = await barBoxes(page);
    for (const link of links) {
      expect.soft(link.lines, "a section's name should not wrap").toBe(1);
      expect.soft(link.textRight, `${link.name}: the text should end inside the bar's padding`).toBeLessThanOrEqual(link.barEnd + 0.5);
      expect(link.top, "the section names should be below Docket").toBeGreaterThanOrEqual(title.bottom - 0.5);
      expect(link.top, "the section names should be below Report").toBeGreaterThanOrEqual(report.bottom - 0.5);
    }
    expect(new Set(links.map((link) => link.top)).size, "the section names should take two lines").toBe(2);
    expect(report.top, "Docket and Report should share a row").toBeLessThan(title.bottom);
    expect(title.top, "Docket and Report should share a row").toBeLessThan(report.bottom);
    await expect(sectionLinks(page).first()).toHaveCSS("font-size", "13px");
    await expectButtonsOnFirstRow(page);

    await test.step("with the start button marked as not sent", async () => {
      await reloadWithUnsentStart(page);

      await expectSectionNames(page);
      await expectButtonsOnFirstRow(page);
    });
  });

  await test.step("with a mouse the bar is two rows at 800 and one at 801, and with the longest names one at 1080 and 1141", async () => {
    await showLongSectionNames(mouse);
    await openAt(mouse, 801);
    await expectSectionNames(mouse);

    await test.step("801", async () => {
      await expectOneRow(mouse, [1, 0]);
    });

    await test.step("801 with the start button marked as not sent", async () => {
      await reloadWithUnsentStart(mouse);

      await expectSectionNames(mouse);
      await expectOneRow(mouse, [1, 0, 1]);
    });

    await test.step("800", async () => {
      await mouse.setViewportSize({ width: 800, height: 800 });

      const { title, links } = await barBoxes(mouse);
      for (const link of links) {
        expect(link.top, "the section names should be on a second row").toBeGreaterThanOrEqual(title.bottom - 0.5);
      }
    });

    const longest = await openWithNames(browser, 1080, longestNames);
    for (const width of [1080, 1141]) {
      await test.step(`${width} with the longest names`, async () => {
        await longest.setViewportSize({ width, height: 800 });

        expect.soft(await outsideBar(longest), "each part should be inside the bar").toEqual([]);
        await expectOneRow(longest, [1, 1]);
      });
    }

    await test.step("1160 with the longest names and 99 reports, where the start button shows no keycap", async () => {
      const counted = await openWithNames(browser, 1160, longestNames, 99);

      await expectOneRow(counted, [1, 0]);
    });
  });

  // Last, as the entries stay on the server and give Feed a count.
  await test.step("at 390 and 360, with every section's name long, the names and the entries are whole and clear of each other", async () => {
    for (let i = 1; i <= 10; i++) {
      await session(server.url, "s1", shop).putsOnFeed(`Landed sh-${i}`, "It is on main.");
    }

    for (const width of [390, 360]) {
      await test.step(`${width}`, async () => {
        await page.setViewportSize({ width, height: 800 });
        await page.goto(`${server.url}/feed`);

        await expect(sectionLinks(page)).toHaveText([
          "Threads (12)",
          "Work (12 blocked)",
          "Backlog (123 ready)",
          "Feed (10)",
          "Trends",
        ]);
        await expect(entries(page)).toHaveCount(10);
        await expect.poll(() => longNamesFit(page, width)).toEqual({ sideways: false, unwhole: [], underBar: false });
      });
    }
  });

  await test.step("with a mouse at 390 and 360, with every section's name long, all of the bar is inside it and the content below it", async () => {
    // Without the stored start of the mouse's step above.
    await putChanges(mouse, []);

    for (const width of [390, 360]) {
      await test.step(`${width}`, async () => {
        await mouse.setViewportSize({ width, height: 800 });
        await mouse.goto(`${server.url}/feed`);

        await expect(sectionLinks(mouse)).toHaveText([
          "Threads (12)",
          "Work (12 blocked)",
          "Backlog (123 ready)",
          "Feed (10)",
          "Trends",
        ]);
        await expect(entries(mouse)).toHaveCount(10);
        await expect
          .poll(async () => ({
            ...(await longNamesFit(mouse, width)),
            outsideBar: await outsideBar(mouse),
          }))
          .toEqual({ sideways: false, unwhole: [], underBar: false, outsideBar: [] });
      });
    }
  });

  await test.step("with a mouse the bar holds its rows and heights, whatever it counts", async () => {
    // Each width with the bar's height and rows there.
    for (const { names, label, reports, sizes } of [
      { names: usualNames, label: "the usual names", reports: 12, sizes: [[437, 138, 3], [451, 102, 2], [500, 68, 2]] },
      { names: usualNames, label: "the usual names and no reports", reports: 0, sizes: [[420, 138, 2]] },
      { names: shortNames, label: "short names", reports: 12, sizes: [[460, 68, 2], [607, 68, 2]] },
      { names: longNames, label: "long names", reports: 12, sizes: [[437, 138, 3], [451, 102, 2], [481, 102, 2], [500, 68, 2]] },
      { names: longestNames, label: "the longest names", reports: 12, sizes: [[451, 102, 2]] },
    ]) {
      const sized = await openWithNames(browser, sizes[0][0], names, reports);
      for (const [width, height, rows] of sizes) {
        await test.step(`${width} with ${label}`, async () => {
          await sized.setViewportSize({ width, height: 800 });

          expect.soft(await outsideBar(sized), `at ${width} with ${label} each part should be inside the bar`).toEqual([]);
          expect.soft(await barBottom(sized), `at ${width} with ${label} the bar's height`).toBe(height);
          await expect.soft.poll(() => barRows(sized), { message: `at ${width} with ${label} the bar's rows` }).toBe(rows);
        });
      }
    }
  });

  // A handler of showLongSectionNames may still be fetching, and closing its
  // context disposes what it fetched, so that fulfilling with it throws.
  for (const routed of browser.contexts()) {
    await routed.unrouteAll({ behavior: "ignoreErrors" });
    // Playwright closes the context of its own page.
    if (routed !== mouse.context()) await routed.close();
  }
});

type Names = { sections: string[]; size: string; blocked: number; unread: number; idle: number };

const usualNames: Names = {
  sections: ["Threads (12)", "Work (12 blocked)", "Backlog (123 ready)", "Feed", "Trends"],
  size: "long",
  blocked: 12,
  unread: 0,
  idle: 0,
};
const shortNames: Names = {
  sections: ["Threads (12)", "Work", "Backlog (123 ready)", "Feed", "Trends"],
  size: "full",
  blocked: 0,
  unread: 0,
  idle: 0,
};
const longNames: Names = {
  sections: ["Threads (12)", "Work (12 blocked)", "Backlog (123 ready)", "Feed (10)", "Trends"],
  size: "long",
  blocked: 12,
  unread: 10,
  idle: 0,
};
const longestNames: Names = {
  sections: ["Threads (12)", "Work (12 blocked, 3 idle)", "Backlog (123 ready)", "Feed (10)", "Trends"],
  size: "long",
  blocked: 12,
  unread: 10,
  idle: 3,
};

// A page with a mouse, in a context of its own so that it has nothing from
// docket yet, whose sections read these names and whose Reports button counts
// reports.
async function openWithNames(browser: Browser, width: number, names: Names, reports = 12) {
  const page = await (await browser.newContext()).newPage();
  await showLongSectionNames(page, (reply) => {
    reply.reports = Array.from({ length: reports }, (_, i) => ({ id: `r${i + 1}` }));
    reply.units = reply.units.slice(0, names.blocked);
    reply.feed = Array.from({ length: names.unread }, (_, i) => ({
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
    reply.sessions.push(
      ...Array.from({ length: names.idle }, (_, i) => ({
        session: `idle-${i}`,
        project: shop,
        cards: [],
        idleSince: 0,
      })),
    );
  });
  await openAt(page, width);

  await expect(sectionLinks(page)).toHaveText(names.sections);
  await expect(sectionsDrawn(page, names.size)).toHaveCount(1);
  await expect(reportsButton(page)).toHaveText(reports === 0 ? "Reports" : `Reports (${reports})`);
  return page;
}

// Twelve open threads, twelve units blocked in their terminal and 123 ready
// beads: what docket answers at /api/snapshot and /api/backlog, with those added,
// and with whatever else alter changes in the first.
async function showLongSectionNames(page: Page, alter: (reply: any) => void = () => {}) {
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
    (url) => url.pathname === "/api/snapshot",
    async (route) => {
      const response = await route.fetch();
      if (response.status() !== 200) return route.fulfill({ response });
      const reply = await response.json();
      reply.units = Array.from({ length: 12 }, (_, i) => unit(i));
      alter(reply);
      await route.fulfill({ response, json: reply });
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

const expectSectionNames = (page: Page) =>
  expect(sectionLinks(page)).toHaveText([
    "Threads (12)",
    "Work (12 blocked)",
    "Backlog (123 ready)",
    "Feed",
    "Trends",
  ]);

function expectTextFits(section: SectionBox) {
  expect
    .soft(section.textRight, `${section.name}: the text should end inside its own box`)
    .toBeLessThanOrEqual(section.right + 0.5);
  expect
    .soft(section.textRight, `${section.name}: the text should end inside the bar's padding`)
    .toBeLessThanOrEqual(section.barEnd + 0.5);
  expect
    .soft(section.textRight, `${section.name}: the text should be clear of what follows`)
    .toBeLessThanOrEqual(section.nextLeft + 0.5);
}
