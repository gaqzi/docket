// What your eye sees: the page on a phone or in a window of a given width, a
// part's box and the size of its text, where the bar ends and what is under it,
// whether a part is painted over, sideways scrolling, the page at rest or behind
// another app, and an outline.

import { expect, Browser, Locator, Page } from "@playwright/test";

// The page at url on a phone. A phone is a context with isMobile (which is what
// makes Chromium honour the viewport tag; that both shells carry the tag is a go
// test, internal/server/styleguide_test.go), hasTouch and 390x844.
export async function openOnPhone(browser: Browser, url: string) {
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
  });
  const page = await context.newPage();
  await page.goto(`${url}/`);
  return { page, context };
}

// Loads the page at url in page, its window that wide.
export async function openAtWidth(page: Page, url: string, width: number) {
  await page.setViewportSize({ width, height: 800 });
  await page.goto(`${url}/`);
}

export type Box = { left: number; right: number; top: number; bottom: number };

// Where l is in the window, once it is visible.
export async function box(l: Locator): Promise<Box> {
  await expect(l).toBeVisible();
  const b = (await l.boundingBox())!;
  return { left: b.x, right: b.x + b.width, top: b.y, bottom: b.y + b.height };
}

export const fontSize = (l: Locator) =>
  l.evaluate((el) => parseFloat(getComputedStyle(el).fontSize));

export const bar = (page: Page) => page.locator('[data-piece="bar"]');

// Where the room under the bar starts, in the window's pixels.
export async function barBottom(page: Page): Promise<number> {
  await expect(bar(page)).toBeVisible();
  return bar(page).evaluate((el) => el.getBoundingClientRect().bottom);
}

// Whether all of target is inside the window, and under the bar. Half a pixel
// is allowed at the bar, as the browser scrolls by whole pixels and can leave a
// fraction of the target above it.
export async function whollyInView(target: Locator): Promise<boolean> {
  const under = await barBottom(target.page());
  return target.evaluate(
    (el, under) =>
      new Promise<boolean>((done) => {
        new IntersectionObserver(([seen], observer) => {
          observer.disconnect();
          done(seen.intersectionRatio > 1 - 1e-9 && seen.boundingClientRect.top >= under - 0.5);
        }).observe(el);
      }),
    under,
  );
}

// Whether nothing is painted over target: at points across it, up to 2 px from
// its edges, the topmost element is target or part of it. A point outside the
// window has none.
export const uncovered = (target: Locator) =>
  target.evaluate((el) => {
    const r = el.getBoundingClientRect();
    const across = (from: number, to: number) => [0, 0.25, 0.5, 0.75, 1].map((f) => from + 2 + f * (to - from - 4));
    return across(r.left, r.right).every((x) =>
      across(r.top, r.bottom).every((y) => el.contains(document.elementFromPoint(x, y))),
    );
  });

// How many pixels the page scrolls sideways, 0 when nothing reaches past the
// window.
export const sidewaysBy = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

// Waiting out drawn frames, for the specs that look at the page after them.

// Resolves once that many more frames have been drawn.
export const frames = (page: Page, count: number) =>
  page.evaluate(
    (count) =>
      new Promise<void>((done) => {
        const next = (left: number) =>
          left === 0 ? done() : requestAnimationFrame(() => next(left - 1));
        next(count);
      }),
    count,
  );

// The scroll position once it has held for that many frames. A settle before an
// assertion keeps 30; one that only sets a step up may take fewer.
export const restingY = (page: Page, hold = 30) =>
  page.evaluate(
    (hold) =>
      new Promise<number>((done) => {
        let last = window.scrollY;
        let held = 0;
        const next = () => {
          held = window.scrollY === last ? held + 1 : 0;
          last = window.scrollY;
          if (held === hold) done(last);
          else requestAnimationFrame(next);
        };
        requestAnimationFrame(next);
      }),
    hold,
  );

// Hides the page behind another app, or brings it back in front.
export const setHidden = (page: Page, hidden: boolean) =>
  page.evaluate((hidden) => {
    Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => (hidden ? "hidden" : "visible"),
    });
    document.dispatchEvent(new Event("visibilitychange"));
  }, hidden);

// The colour of each pixel row in the strip just below a card's bottom edge,
// where the card's outline is drawn, and the outline colour the page gave
// the card. Read from a screenshot, so it is what the owner sees.
export async function outlineBelow(page: Page, card: string, rows: number) {
  const box = await page.locator(`#card-${card}`).boundingBox();
  if (!box) throw new Error(`card ${card} has no box`);
  const shot = await page.screenshot({
    // The card's top and height are rounded separately, because rounding their sum samples a row too high when the card sits at a fractional position.
    clip: { x: Math.round(box.x + 40), y: Math.round(box.y) + Math.round(box.height), width: 20, height: rows },
  });
  const want = await page
    .locator(`#card-${card}`)
    .evaluate((el) => getComputedStyle(el).outlineColor);
  const seen = await page.evaluate(async (b64) => {
    const img = new Image();
    img.src = `data:image/png;base64,${b64}`;
    await img.decode();
    const canvas = document.createElement("canvas");
    canvas.width = img.width;
    canvas.height = img.height;
    const ctx = canvas.getContext("2d")!;
    ctx.drawImage(img, 0, 0);
    const out: string[] = [];
    for (let y = 0; y < img.height; y++) {
      const [r, g, b] = ctx.getImageData(10, y, 1, 1).data;
      out.push(`rgb(${r}, ${g}, ${b})`);
    }
    return out;
  }, shot.toString("base64"));
  return { seen, want };
}

// The links to the sections in the bar, the line at the page's top that sums up
// the stacks, and the list of keys that ? opens.
export const sectionLinks = (page: Page) => bar(page).locator('[data-piece="tabs"] a');
export const stacksLine = (page: Page) => page.locator('[data-piece="masthead"] [data-part="summary"]');
export const keyList = (page: Page) => page.locator('[data-piece="key-list"]');

// The link to a section in the bar, and the one of the section you are on.
export const sectionLink = (page: Page, name: string) => sectionLinks(page).and(page.getByRole("link", { name }));
export const currentSection = (page: Page) => sectionLinks(page).and(page.locator('[aria-current="page"]'));

// What Work and the Feed show, and the part the Backlog shows for each project,
// one element a project.
export const workSection = (page: Page) => page.locator("#work");
export const backlogProjects = (page: Page) => page.locator('section[data-piece="backlog-project"]');
export const feedSection = (page: Page) => page.locator('[data-piece="feed"]');

// The sections by their addresses, as the bar's links name them.
export const sectionNames: Record<string, string> = {
  "/": "Threads",
  "/work": "Work",
  "/backlog": "Backlog",
  "/feed": "Feed",
  "/trends": "Trends",
};

export const pressSection = async (page: Page, address: string) => {
  await sectionLink(page, sectionNames[address]).click();
  await expect(page).toHaveURL(new RegExp(`:\\d+${address}$`));
};

// The line at the window's bottom about changes on their way to docket and
// whether docket can be reached.
export const syncLine = (page: Page) => page.locator('[data-piece="sync"]');

// The form that starts a session, which shows over every section, only while it
// is open.
export const startForm = (page: Page) => page.locator('[data-piece="start-box"]');

// The form you write a report in, only while it is open, and its text field.
export const reportForm = (page: Page) => page.locator("#report-box");
export const reportField = (page: Page) => page.locator("#report-text");

// The button that opens that form, and the line that says a report was filed.
export const reportButton = (page: Page) => page.locator("#report-button");
export const filedLine = (page: Page) => page.locator("#report-notice");

// The bar's button that opens the form to start a session.
export const startSessionButton = (page: Page) => page.locator('[data-piece="start-button"]');

// The button that opens and closes the list of reports, and the bar's three
// buttons.
export const reportsButton = (page: Page) => page.locator('[data-piece="reports-button"]');
export const barButtons = (page: Page) => [
  page.locator('[data-piece="start-button"]'),
  reportButton(page),
  reportsButton(page),
];

// The line that offers a newer version of the page.
export const newerLine = (page: Page) => page.locator('[data-piece="reload"]');

export const clockStart = new Date("2030-01-01T00:00:00Z");
// The held page time at which the page loads, so its poll timer starts.
export const loadedAt = clockStart.getTime() + 1000;

// The page draws on animation frames, which only the held clock gives; a
// response or an event may arrive before the page asks for its frame, so step
// the clock until the assertion holds. The assertion passes notYet as its
// timeout, so it gives up and lets the clock step: a timeout of 0 would wait
// for ever.
export const notYet = { timeout: 100 };
export const drawn = (page: Page, assertion: () => Promise<void>) =>
  expect(async () => {
    await page.clock.runFor(16);
    await assertion();
  }).toPass();

// A bead you have opened.
export const openedBead = (page: Page) => page.locator('[data-piece="bead-panel"]');

// The title of a bead you have opened, and the bead only while it is shown.
export const beadTitle = (bead: Locator) => bead.locator('[data-part="title"]');
export const whileShown = (bead: Locator) => bead.and(bead.page().locator('[data-state="shown"]'));

// A bead's id where a text names it, which you press or point at.
export const beadLinkIn = (within: Page | Locator, id: string) =>
  within.locator('a[data-part="bead-link"]', { hasText: new RegExp(`^${id}$`) });

// Moves every bead's id that far to the right of where its text would put it.
export const indentBeadLinks = (page: Page, by: string) =>
  page.addStyleTag({ content: `a[data-part="bead-link"] { margin-left: ${by}; }` });

// The id, status and fields of a bead you have opened.
export const beadId = (bead: Locator) => bead.locator('[data-part="id"]');
export const beadStatus = (bead: Locator) => bead.locator('[data-part="status"]');
export const beadDescription = (bead: Locator) => bead.locator('[data-part="description"]');
export const beadDesign = (bead: Locator) => bead.locator('[data-part="design"]');
export const beadAcceptance = (bead: Locator) => bead.locator('[data-part="acceptance-criteria"]');
export const beadNotes = (bead: Locator) => bead.locator('[data-part="notes"]');

// What shows by a bead's id while you point at it.
export const pointedTitle = (page: Page) => page.locator('[data-piece="bead-title"]');

// An opened bead or a pointed title, only while it reads why there is no bead,
// and a pointed title only while it reads the title.
export const whileFailed = (shown: Locator) => shown.and(shown.page().locator('[data-state="error"]'));
export const whileTitled = (shown: Locator) => shown.and(shown.page().locator('[data-state="title"]'));

// Whether the point of the window has something on it that you can press or
// read, rather than the page's empty ground.
export const somethingAt = (page: Page, point: { x: number; y: number }) =>
  page.evaluate(
    ({ x, y }) =>
      document
        .elementFromPoint(x, y)!
        .closest("a, button, textarea, [data-piece]:not([data-piece='lanes'], [data-piece='board'])") !== null,
    point,
  );

// A file you have opened, its path, and its text.
export const openedFile = (page: Page) => page.locator('[data-piece="file-panel"]');
export const filePath = (file: Locator) => file.locator('[data-part="path"]');
export const fileText = (file: Locator) => file.locator('[data-part="text"]');

// The lines of an opened file, the marked one, and a line only while it is the
// one of that number.
export const fileLines = (file: Locator) => file.locator('[data-part="line"]');
export const markedLine = (file: Locator) => file.locator('[data-part="line"][data-marked="true"]');
export const whileNumbered = (line: Locator, number: number) =>
  line.and(line.page().locator(`[data-line="${number}"]`));

// What the page keeps free at the window's bottom for the sync line, while no
// reload bar shows.
export const ROOM_KEPT = 142;

// Whether target ends above the room kept for the line at the window's bottom.
// One pixel is allowed, as the browser scrolls by whole pixels.
export const clearOfTheLine = (target: Locator) =>
  target.evaluate((el, room) => el.getBoundingClientRect().bottom <= window.innerHeight - room + 1, ROOM_KEPT);
