// That you open a bead from a thread, Work or Backlog, or point at its id for
// the title, and close it by ESC, Close or a click outside, on a phone too.
// The cases: the Elm and Go tests of page.

import { test, expect, Page } from "@playwright/test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { Bead, bdStandIn, projectKnown, writeProject } from "../helpers/project";
import {
  backlogProjects, barBottom, beadAcceptance, beadDescription, beadDesign, beadId, beadLinkIn, beadNotes, beadStatus,
  beadTitle, box, currentSection, feedSection, frames, indentBeadLinks, openedBead, openOnPhone, pointedTitle,
  reportButton, reportField, reportForm, sectionLinks, sidewaysBy, somethingAt, syncLine, whileFailed, whileShown,
  whileTitled, workSection,
} from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { fields, questionLine, suggestionOf, thread, whilePickAnswered } from "../threads/you";
import { unitInWork } from "../work/you";

let tmp: string;
let server: Server | undefined;

test.beforeEach(() => {
  tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
});

test.afterEach(() => {
  server?.stop();
  server = undefined;
  rmSync(tmp, { recursive: true, force: true });
});

// Starts a docket whose bd is the stand-in, with a project in the folder of
// that name, with that prefix and those beads.
async function startWithBeads(name: string, prefix: string, beads: Bead[]) {
  const project = join(tmp, name);
  writeProject(project, prefix, beads);
  server = await startServer([], undefined, bdStandIn(tmp));
  return { server, project };
}

const cart: Bead = {
  id: "sh-12",
  title: "Ship the cart",
  status: "open",
  description: "Carts are kept a day.",
  design: "",
  acceptance_criteria: "",
  notes: "",
};

const fromTheCartStory = { briefing: "the cart story" };

// Only a browser shows the parts together: a known id opens its bead, and one bd
// cannot find says so in the modal.
test("you open a bead from a thread, and hear when there is none", async ({ page }) => {
  const { server, project: shop } = await startWithBeads("shop", "sh", [cart]);
  const flag = "Does sh-12 need the flag?";
  const stillOpen = "Is sh-99 still open?";
  await session(server.url, "s1", shop).asks(
    [{ question: flag, why: "see sh-12" }, { question: stillOpen }],
    fromTheCartStory,
  );

  await page.goto(`${server.url}/`);
  const first = thread(page, flag);
  const second = thread(page, stillOpen);
  const link = beadLinkIn(questionLine(first), "sh-12");
  const bead = openedBead(page);

  await expect(link).toBeVisible();
  await link.click();
  await expect(whileShown(bead)).toHaveCount(1);
  await expect(beadId(bead)).toHaveText("sh-12");
  await expect(beadTitle(bead)).toHaveText("Ship the cart");
  await expect(beadStatus(bead)).toHaveText("open");
  await expect(beadDescription(bead)).toHaveText("Carts are kept a day.");
  await expect(beadDesign(bead)).toHaveCount(0);
  await expect(beadAcceptance(bead)).toHaveCount(0);
  await expect(beadNotes(bead)).toHaveCount(0);

  await page.keyboard.press("Escape");
  await expect(bead).toHaveCount(0);

  const missing = beadLinkIn(questionLine(second), "sh-99");
  await expect(missing).toBeVisible();
  await missing.click();
  await expect(whileFailed(bead)).toHaveCount(1);
  await expect(bead).toContainText(`sh-99 was not found in ${shop}`);

  // This step alone proves that after you type in one thread, another's why
  // still shows a bead's id as a link that opens its bead, and the field you
  // typed in still holds the typing.
  await test.step("you type in another thread, and a bead's id still opens the bead", async () => {
    await page.keyboard.press("Escape");
    await expect(bead).toHaveCount(0);
    const field = fields(second);
    await field.click();
    await page.keyboard.type("abc");

    await expect(field, "the second thread's field should hold the typing").toHaveValue("abc");
    const whyLink = beadLinkIn(suggestionOf(first), "sh-12");
    await expect(whyLink, "sh-12 in the first thread's why should still be a bead link").toBeVisible();
    await whyLink.click();
    await expect(whileShown(bead)).toHaveCount(1);
    await expect(beadId(bead)).toHaveText("sh-12");
    await expect(beadTitle(bead)).toHaveText("Ship the cart");
  });

  // The modal ends above the line at the window's bottom, and this step alone
  // proves that a press on the line beside its Reload button closes the bead.
  await test.step("you read to the end of a long bead, clear of the line at the window's bottom", async () => {
    await page.keyboard.press("Escape");
    await expect(bead).toHaveCount(0);
    const notes = Array.from({ length: 100 }, (_, i) => `Note ${i + 1}.`).join("\n\n");
    writeProject(shop, "sh", [{ ...cart, notes }]);
    await page.route(
      (url) => url.pathname === "/api/snapshot" || url.pathname.endsWith("/answer"),
      (route) => route.abort(),
    );
    await second.getByRole("button", { name: "Yes (suggested)" }).click();
    const line = syncLine(page);
    await expect(line).toContainText("the board may be out of date", { timeout: 10_000 });

    for (const viewport of [
      { width: 390, height: 844 },
      { width: 1280, height: 720 },
    ]) {
      await page.setViewportSize(viewport);
      await link.click();
      await expect(whileShown(bead)).toHaveCount(1);
      await expect(beadNotes(bead)).toContainText("Note 100.");
      await bead.evaluate((el) => (el.scrollTop = el.scrollHeight));

      const last = (await beadNotes(bead).boundingBox())!;
      const below = (await line.boundingBox())!;
      expect
        .soft(last.y + last.height, `the bead's last line should end above the line at the window's bottom, ${viewport.width} px wide`)
        .toBeLessThanOrEqual(below.y);

      // The line's top left holds its sentences, not Reload.
      await line.click({ position: { x: 20, y: 10 } });
      await expect(bead).toHaveCount(0);
    }
  });
});

// Only a browser shows that pointing at an id puts its title box below the link
// and that moving off takes it away.
test("you point at a bead's id, and see its title", async ({ page }) => {
  const { server, project: shop } = await startWithBeads("shop", "sh", [cart]);
  const question = "Build sh-12 or sh-99 first?";
  await session(server.url, "s1", shop).asks([{ question, options: ["sh-12", "sh-99"] }], fromTheCartStory);
  const link = (id: string) => beadLinkIn(questionLine(thread(page, question)), id);

  await page.goto(`${server.url}/`);
  const sh12 = link("sh-12");
  const title = pointedTitle(page);
  await expect(sh12).toBeVisible();

  await sh12.hover();

  await expect(whileTitled(title)).toHaveCount(1);
  await expect(title).toHaveText("Ship the cart");
  const linkBox = (await sh12.boundingBox())!;
  const titleBox = (await title.boundingBox())!;
  expect(Math.abs(titleBox.y - (linkBox.y + linkBox.height))).toBeLessThanOrEqual(1);
  expect(Math.abs(titleBox.x - linkBox.x)).toBeLessThanOrEqual(1);
  expect(titleBox.width).toBeLessThanOrEqual(320);
  await expect(openedBead(page)).toHaveCount(0);

  await page.mouse.move(0, 0);

  await expect(title).toHaveCount(0);

  // Only a browser shows that a long error near the window's right edge is kept
  // inside it, wrapped and drawn over the text around it.
  await test.step("you point at a bead bd cannot find, and read why inside the window's right edge", async () => {
    await page.setViewportSize({ width: 700, height: 600 });
    await page.goto(`${server.url}/`);
    await indentBeadLinks(page, "calc(100vw - 260px)");
    const sh99 = link("sh-99");
    await expect(sh99).toBeVisible();
    const linkBox = (await sh99.boundingBox())!;
    expect(
      linkBox.x + 320,
      "the link should be near enough to the right edge that a 320px box would not fit",
    ).toBeGreaterThan(700);

    await sh99.hover();

    await expect(whileFailed(title)).toHaveCount(1);
    await expect(title).toHaveText(`sh-99 was not found in ${shop}`);
    const titleBox = (await title.boundingBox())!;
    const linkNow = (await sh99.boundingBox())!;
    expect(Math.abs(titleBox.y - (linkNow.y + linkNow.height))).toBeLessThanOrEqual(1);
    expect(Math.abs(titleBox.x + titleBox.width - 700)).toBeLessThanOrEqual(1);
    expect(titleBox.x).toBeLessThan(linkNow.x);
    expect(
      Math.abs(titleBox.width - 320),
      "a text longer than a line is as wide as the box may be",
    ).toBeLessThanOrEqual(1);
    const lines = await title.evaluate((el) => {
      const range = document.createRange();
      range.selectNodeContents(el);
      return new Set(
        Array.from(range.getClientRects()).map((r) => Math.round(r.top)),
      ).size;
    });
    expect(lines, "the text wraps onto more than one line").toBeGreaterThan(1);
    const onTop = await title.evaluate((el) => {
      el.style.pointerEvents = "auto"; // elementFromPoint skips pointer-events: none
      const r = el.getBoundingClientRect();
      const hit = document.elementFromPoint(
        r.x + r.width / 2,
        r.y + r.height / 2,
      );
      return hit !== null && el.contains(hit);
    });
    expect(onTop, "the box is drawn over the text around it").toBe(true);
    await expect(openedBead(page)).toHaveCount(0);
  });
});

// A point where the page shows nothing.
const emptyGround = async (page: Page) => {
  const point = { x: 20, y: page.viewportSize()!.height - 30 };
  expect(await somethingAt(page, point), "the point should be on empty ground").toBe(false);
  return point;
};

// Only a browser shows what a click or a tap outside the modal does. Elm draws
// on the next animation frame, so a check that something is still open has to
// wait for one, or it passes before a close is drawn.
test("a click outside an open bead closes it, and still does what it did", async ({ page, browser }) => {
  const { server, project: shop } = await startWithBeads("shop", "sh", [
    cart,
    { ...cart, id: "sh-13", title: "Price the cart" },
  ]);
  const flag = "Does sh-12 or sh-13 need the flag?";
  await session(server.url, "s1", shop).asks(
    [{ question: flag }, { question: "Which port?", options: ["80", "8080"] }],
    fromTheCartStory,
  );

  const first = (page: Page) => thread(page, flag);
  const link = (page: Page, id: string) => beadLinkIn(questionLine(first(page)), id);
  const title = (page: Page) => beadTitle(openedBead(page));
  const openBead = async (page: Page) => {
    await link(page, "sh-12").click();
    await expect(title(page)).toHaveText("Ship the cart");
  };
  const bead = openedBead(page);

  await page.goto(`${server.url}/`);

  // A click on empty ground reaches the page. This step alone proves that a
  // press there leaves the bead open until it is let go.
  await test.step("you click empty ground, and the bead closes", async () => {
    await openBead(page);
    const ground = await emptyGround(page);

    await page.mouse.move(ground.x, ground.y);
    await page.mouse.down();
    await frames(page, 2);
    await expect(bead, "a press alone should leave the bead open").toBeVisible();
    await page.mouse.up();

    await expect(bead).toHaveCount(0);
  });

  // This step alone proves that a tap on a touch screen reaches the page from
  // empty ground, and that the body has the styles for it while a bead is open.
  await test.step("you tap empty ground on a touch screen 390 px wide, and the bead closes", async () => {
    const context = await browser.newContext({
      hasTouch: true,
      // Taller than the threads, or they fill the screen without the rule.
      viewport: { width: 390, height: 1200 },
    });
    const phone = await context.newPage();
    await phone.goto(`${server.url}/`);
    await link(phone, "sh-12").tap();
    await expect(title(phone)).toHaveText("Ship the cart");
    // An iPhone may send no click for a tap on ground that does not take
    // one. Chromium sends it either way, so only the styles show the rule.
    await expect(
      phone.locator("body"),
      "the empty ground should take a tap while the bead is open",
    ).toHaveCSS("cursor", "pointer");
    await expect(
      phone.locator("body"),
      "the body should fill the screen, so a tap below the threads lands on it",
    ).toHaveCSS("height", "1200px");
    const ground = await emptyGround(phone);

    await phone.touchscreen.tap(ground.x, ground.y);

    await expect(openedBead(phone)).toHaveCount(0);
    await context.close();
  });

  await test.step("you click another bead's id, and that bead opens in its place", async () => {
    await openBead(page);

    await link(page, "sh-13").click();

    await frames(page, 2);
    await expect(title(page)).toHaveText("Price the cart");
  });

  // This step alone proves that a selection dragged out of the bead leaves it
  // open.
  await test.step("you drag a selection out of the bead, and it stays open", async () => {
    await openBead(page);
    await beadDescription(bead).click();
    await frames(page, 2);
    await expect(bead, "a click inside the bead should leave it open").toBeVisible();
    const text = (await beadDescription(bead).boundingBox())!;
    const ground = await emptyGround(page);

    await page.mouse.move(text.x + 40, text.y + text.height / 2);
    await page.mouse.down();
    await page.mouse.move(ground.x, ground.y, { steps: 5 });
    await page.mouse.up();

    await frames(page, 2);
    await expect(bead).toBeVisible();
  });

  // This step alone proves that the report keeps its text when a click or ESC
  // closes the bead, and its cursor when ESC does.
  await test.step("you write a report beside the bead, and keep its text and cursor after ESC", async () => {
    const report = reportForm(page);
    const text = reportField(page);
    await reportButton(page).click();
    await expect(report).toBeVisible();
    await frames(page, 2);
    await expect(bead, "the Report button should leave the bead open").toBeVisible();
    await text.fill("The total is off by one");
    await text.click();
    await frames(page, 2);
    await expect(bead, "a click in the report should leave the bead open").toBeVisible();

    const ground = await emptyGround(page);
    await page.mouse.click(ground.x, ground.y);
    await expect(bead, "a click outside both should close the bead").toHaveCount(0);
    await expect(text).toHaveValue("The total is off by one");

    await openBead(page);
    await text.click();
    await page.keyboard.press("Escape");

    await expect(bead).toHaveCount(0);
    await expect(text).toHaveValue("The total is off by one");
    await expect(text).toBeFocused();
  });

  // Last: it answers the first thread, which the steps above need open. An
  // option keeps its click to itself, and this step alone proves that the click
  // still reaches the page.
  await test.step("you click an option, and the bead closes with the option picked", async () => {
    await openBead(page);

    await first(page).getByRole("button", { name: "Yes (suggested)" }).click();

    await expect(bead).toHaveCount(0);
    await expect(whilePickAnswered(first(page))).toHaveCount(1);
    await expect(first(page).getByRole("button", { name: "Yes (suggested) ✓" })).toBeVisible();
  });
});

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

// This test alone proves that the modal is 8 pixels inside each edge on a phone
// and opens below the bar.
test("the bead modal fits a phone", async ({ browser }) => {
  const { server, project: shop } = await startWithBeads("shop", "sh", [cart]);
  const question = "Which port should the proxy listen on while the old one is still bound?";
  await session(server.url, "s1", shop).asks([
    { question, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
  ]);
  const { page, context } = await openOnPhone(browser, server.url);
  const asked = thread(page, question);
  await expect(asked).toContainText(question);

  await beadLinkIn(asked, "sh-12").tap();

  const bead = openedBead(page);
  await expect(whileShown(bead)).toHaveCount(1);
  const b = await box(bead);
  expect(b.left, "the modal should be 8 pixels inside the left edge").toBeCloseTo(8, 1);
  expect(b.right, "the modal should be 8 pixels inside the right edge").toBeCloseTo(390 - 8, 1);
  await expectNoSidewaysScroll(page);

  await test.step("the bead modal opens below the bar", async () => {
    const bottom = await barBottom(page);
    expect((await box(bead)).top, "the modal's top").toBeGreaterThanOrEqual(bottom);
  });

  await bead.getByRole("button", { name: "Close" }).tap();
  await expect(bead).toHaveCount(0);

  await context.close();
});

const sectionNamed = (page: Page, name: RegExp) => sectionLinks(page).and(page.getByRole("link", { name }));
const threadsLink = (page: Page) => sectionNamed(page, /^Threads( \(\d+\))?$/);
const backlogLink = (page: Page) => sectionNamed(page, /^Backlog( \(\d+ ready\))?$/);
const port = "Which port?";

// What the page shows of where the owner is.
const where = async (page: Page) => ({
  path: new URL(page.url()).pathname + new URL(page.url()).search,
  current: (await currentSection(page).allTextContents()).map((name) =>
    name.replace(/ \(\d+( blocked| ready)?\)$/, ""),
  ),
  threads: await thread(page, port).isVisible(),
  work: await workSection(page).isVisible(),
  backlog: await backlogProjects(page).isVisible(),
  feed: await feedSection(page).isVisible(),
});

const onThreads = {
  path: "/",
  current: ["Threads"],
  threads: true,
  work: false,
  backlog: false,
  feed: false,
};
const onBacklog = {
  path: "/backlog",
  current: ["Backlog"],
  threads: false,
  work: false,
  backlog: true,
  feed: false,
};

const shows = (page: Page, expected: typeof onThreads) =>
  expect.poll(() => where(page)).toEqual(expected);

// A click outside an opened bead closes it and still does what it did: it opens
// the bead you pressed, or goes to the section you pressed.
test("you go from bead to bead in Work and Backlog", async ({ page, request }) => {
  const { server, project: alpha } = await startWithBeads(
    "alpha",
    "al",
    [1, 2, 3].map((n) => ({
      id: `al-${n}`,
      title: `Bead ${n}`,
      status: "open",
      priority: 2,
      issue_type: "task",
    })),
  );
  // The units Work lists, under one running session.
  writeSessionFile(server.sessions, { pid: process.pid, sessionId: "s-work", name: "Docket dispatch", cwd: alpha });
  const records = join(alpha, ".dispatch/tabs/work-status");
  mkdirSync(records, { recursive: true });
  for (const n of [2, 3]) {
    writeFileSync(
      join(records, `al-${n}`),
      [
        "version: 1",
        `project: ${alpha}`,
        `title: Unit ${n}`,
        "standing: working",
        "session: s-work",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );
  }
  // Its thread is what shows that Threads is on the page.
  await session(server.url, "s1", alpha).asks([
    { question: port, options: ["8080", "9090"], why: "It is the simplest." },
  ]);
  await projectKnown(request, server.url, "alpha");
  await page.setViewportSize({ width: 1280, height: 600 });

  const opened = openedBead(page);
  await page.goto(`${server.url}/work`);
  await beadLinkIn(unitInWork(page, "al-2"), "al-2").click();
  await expect(beadId(opened)).toHaveText("al-2");

  await beadLinkIn(unitInWork(page, "al-3"), "al-3").click();
  await expect(beadId(opened)).toHaveText("al-3");

  await backlogLink(page).click();
  await shows(page, onBacklog);
  await expect(opened).toHaveCount(0);

  await page.goto(`${server.url}/backlog`);
  const listed = (id: string) => backlogProjects(page).getByText(id, { exact: true });
  await listed("al-1").click();
  await expect(beadId(opened)).toHaveText("al-1");

  await listed("al-2").click();
  await expect(beadId(opened)).toHaveText("al-2");

  await threadsLink(page).click();
  await shows(page, onThreads);
  await expect(opened).toHaveCount(0);
});
