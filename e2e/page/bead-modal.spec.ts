// Browser tests of bead links through a real page, server and a stand-in bd on
// PATH. Only a browser shows that pointing at an id puts its title box below the
// link and moving off takes it away, and that a long error near the window's
// right edge is kept inside it, wrapped and drawn over the text around it. The
// click run also proves the pieces together: a known id opens its bead and one
// bd cannot find says so in the panel.
// Which texts of an ask hold bead links, other projects' and unknown prefixes
// are tested in web/tests/Kit/LinkifyTest.elm,
// web/tests/Kit/RichViewBeadTest.elm, web/tests/Kit/RichViewTest.elm and
// internal/server/beads_test.go. The 404 and 502 replies are tested in
// internal/server/beads_test.go and web/tests/State/Snapshot/BeadTest.elm.
// Escape and the panel's states are tested in web/tests/Page/BeadPanelTest.elm,
// and kept titles, failed lookups asked again and a title that arrives after
// the pointer left in web/tests/Page/BeadHoverTest.elm. The first test's last
// step, "a bead link still opens after typing in another card", alone proves
// that after the owner types in c2, c1's why still shows a bead id as a link
// that opens its bead and c2's field still holds the typing. The step on the
// sync line proves that the panel ends above it, and alone that a press on the
// line beside its Reload button closes the bead. The test of closing an opened
// bead by a click outside it alone proves what only a browser shows: that a
// click or a tap on a touch screen reaches the page from empty ground and from
// an option that keeps its click to itself, that a press on empty ground leaves
// the bead open until it is let go, that a selection dragged out of the bead
// leaves it open, that the report box keeps its text and cursor, and that on a
// touch screen the page's body fills the screen and has a pointer cursor while
// a bead is open, for an iPhone's sake. The order in which ESC closes the key
// list, the bead and the report is tested in web/tests/Page/KeyHintsTest.elm,
// what ESC does with only a bead open in web/tests/Page/BeadPanelTest.elm, and
// ESC in a card's answer field in web/tests/Page/KeyboardTest.elm. The test of
// a phone alone proves that the panel is 8 pixels inside each edge there and
// opens below the bar, and the test of a bead opened on Work or Backlog that a
// click outside it closes it and still does what it did.

import { test, expect, Page } from "@playwright/test";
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
import { bdStandIn, projectKnown, writeProject } from "../helpers/project";
import { barBottom, box, openOnPhone, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";

// The stand-in answers `bd config get issue_prefix` from <cwd>/.fixture/prefix
// and `bd show --json -- <id>` from <cwd>/.fixture/<id>.json, or "not found".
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

test.describe("bead links", () => {
  let server: Server;
  let tmp: string;
  let shop: string;
  let base: string;

  test.beforeAll(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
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

    server = await startServer([], undefined, {
      PATH: `${bin}:${process.env.PATH}`,
    });
    base = server.url;
  });

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  test("a bead id in an ask opens the bead, and a missing one says so", async ({
    page,
    request,
  }) => {
    const posted = await request.post(`${base}/api/asks`, {
      data: {
        session: "s1",
        project: shop,
        source: "story-1",
        kind: "story",
        briefing: "the cart story",
        asks: [
          {
            question: "Does sh-12 need the flag?",
            options: ["Yes", "No"],
            recommendation: "Yes",
            why: "see sh-12",
          },
          {
            question: "Is sh-99 still open?",
            options: ["Yes", "No"],
            recommendation: "Yes",
            why: "It is quick.",
          },
        ],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);

    await page.goto(`${base}/`);
    const link = (card: string, id: string) =>
      page
        .locator(`#card-${card} [data-part="question"]`)
        .locator('a[data-part="bead-link"]', {
          hasText: new RegExp(`^${id}$`),
        });
    const panel = page.locator('[data-piece="bead-panel"]');

    await expect(link("c1", "sh-12")).toBeVisible();
    await link("c1", "sh-12").click();
    await expect(panel).toHaveAttribute("data-state", "shown");
    await expect(panel.locator('[data-part="id"]')).toHaveText("sh-12");
    await expect(panel.locator('[data-part="title"]')).toHaveText(
      "Ship the cart",
    );
    await expect(panel.locator('[data-part="status"]')).toHaveText("open");
    await expect(panel.locator('[data-part="description"]')).toHaveText(
      "Carts are kept a day.",
    );
    for (const part of ["design", "acceptance-criteria", "notes"]) {
      await expect(panel.locator(`[data-part="${part}"]`)).toHaveCount(0);
    }

    await page.keyboard.press("Escape");
    await expect(panel).toHaveCount(0);

    await expect(link("c2", "sh-99")).toBeVisible();
    await link("c2", "sh-99").click();
    await expect(panel).toHaveAttribute("data-state", "error");
    await expect(panel).toContainText(`sh-99 was not found in ${shop}`);

    await test.step("a bead link still opens after typing in another card", async () => {
      await page.keyboard.press("Escape");
      await expect(panel).toHaveCount(0);
      const field = page.locator("#card-c2 textarea");
      await field.click();
      await page.keyboard.type("abc");

      await expect(field, "c2's field should hold the typing").toHaveValue("abc");
      const whyLink = page.locator('#card-c1 [data-part="suggestion"] a[data-part="bead-link"]', { hasText: /^sh-12$/ });
      await expect(whyLink, "sh-12 in c1's why should still be a bead link").toBeVisible();
      await whyLink.click();
      await expect(panel).toHaveAttribute("data-state", "shown");
      await expect(panel.locator('[data-part="id"]')).toHaveText("sh-12");
      await expect(panel.locator('[data-part="title"]')).toHaveText("Ship the cart");
    });

    await test.step("the end of a long bead is clear of the sync line", async () => {
      await page.keyboard.press("Escape");
      await expect(panel).toHaveCount(0);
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
            notes: Array.from({ length: 100 }, (_, i) => `Note ${i + 1}.`).join("\n\n"),
          },
        ]),
      );
      await page.route(
        (url) => url.pathname === "/api/board" || url.pathname.endsWith("/answer"),
        (route) => route.abort(),
      );
      await page.locator("#card-c2").getByRole("button", { name: "Yes (suggested)" }).click();
      const sync = page.locator('[data-piece="sync"]');
      await expect(sync).toContainText("the board may be out of date", { timeout: 10_000 });

      for (const viewport of [
        { width: 390, height: 844 },
        { width: 1280, height: 720 },
      ]) {
        await page.setViewportSize(viewport);
        await link("c1", "sh-12").click();
        await expect(panel).toHaveAttribute("data-state", "shown");
        await expect(panel.locator('[data-part="notes"]')).toContainText("Note 100.");
        await panel.evaluate((el) => (el.scrollTop = el.scrollHeight));

        const last = (await panel.locator('[data-part="notes"]').boundingBox())!;
        const line = (await sync.boundingBox())!;
        expect
          .soft(last.y + last.height, `the bead's last line should end above the sync line, ${viewport.width} px wide`)
          .toBeLessThanOrEqual(line.y);

        // The line's top left holds its sentences, not Reload.
        await sync.click({ position: { x: 20, y: 10 } });
        await expect(panel).toHaveCount(0);
      }
    });
  });
});

test.describe("bead titles on hover", () => {
  let server: Server;
  let tmp: string;
  let shop: string;
  let base: string;

  test.beforeAll(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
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

    server = await startServer([], undefined, {
      PATH: `${bin}:${process.env.PATH}`,
    });
    base = server.url;

    const posted = await fetch(`${base}/api/asks`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        session: "s1",
        project: shop,
        source: "story-1",
        kind: "story",
        briefing: "the cart story",
        asks: [
          {
            question: "Build sh-12 or sh-99 first?",
            options: ["sh-12", "sh-99"],
            recommendation: "sh-12",
            why: "It is quick.",
          },
        ],
      }),
    });
    expect(posted.status, "POST /api/asks should succeed").toBe(200);
  });

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  const link = (page: import("@playwright/test").Page, id: string) =>
    page
      .locator('[data-part="question"]')
      .locator('a[data-part="bead-link"]', { hasText: new RegExp(`^${id}$`) });

  test("pointing at a bead link shows its title below the link, and moving off hides it", async ({
    page,
  }) => {
    await page.goto(`${base}/`);
    const sh12 = link(page, "sh-12");
    const box = page.locator('[data-piece="bead-title"]');
    await expect(sh12).toBeVisible();

    await sh12.hover();

    await expect(box).toHaveAttribute("data-state", "title");
    await expect(box).toHaveText("Ship the cart");
    const linkBox = (await sh12.boundingBox())!;
    const boxBox = (await box.boundingBox())!;
    expect(Math.abs(boxBox.y - (linkBox.y + linkBox.height))).toBeLessThanOrEqual(1);
    expect(Math.abs(boxBox.x - linkBox.x)).toBeLessThanOrEqual(1);
    expect(boxBox.width).toBeLessThanOrEqual(320);
    await expect(page.locator('[data-piece="bead-panel"]')).toHaveCount(0);

    await page.mouse.move(0, 0);

    await expect(box).toHaveCount(0);

    await test.step("a bead bd cannot find says why, inside the window's right edge", async () => {
      await page.setViewportSize({ width: 700, height: 600 });
      await page.goto(`${base}/`);
      await page.addStyleTag({
        content: 'a[data-part="bead-link"] { margin-left: calc(100vw - 260px); }',
      });
      const sh99 = link(page, "sh-99");
      await expect(sh99).toBeVisible();
      const linkBox = (await sh99.boundingBox())!;
      expect(
        linkBox.x + 320,
        "the link should be near enough to the right edge that a 320px box would not fit",
      ).toBeGreaterThan(700);

      await sh99.hover();

      await expect(box).toHaveAttribute("data-state", "error");
      await expect(box).toHaveText(`sh-99 was not found in ${shop}`);
      const boxBox = (await box.boundingBox())!;
      const linkNow = (await sh99.boundingBox())!;
      expect(Math.abs(boxBox.y - (linkNow.y + linkNow.height))).toBeLessThanOrEqual(1);
      expect(Math.abs(boxBox.x + boxBox.width - 700)).toBeLessThanOrEqual(1);
      expect(boxBox.x).toBeLessThan(linkNow.x);
      expect(
        Math.abs(boxBox.width - 320),
        "a text longer than a line is as wide as the box may be",
      ).toBeLessThanOrEqual(1);
      const lines = await box.evaluate((el) => {
        const range = document.createRange();
        range.selectNodeContents(el);
        return new Set(
          Array.from(range.getClientRects()).map((r) => Math.round(r.top)),
        ).size;
      });
      expect(lines, "the text wraps onto more than one line").toBeGreaterThan(1);
      const onTop = await box.evaluate((el) => {
        el.style.pointerEvents = "auto"; // elementFromPoint skips pointer-events: none
        const r = el.getBoundingClientRect();
        const hit = document.elementFromPoint(
          r.x + r.width / 2,
          r.y + r.height / 2,
        );
        return hit !== null && el.contains(hit);
      });
      expect(onTop, "the box is drawn over the text around it").toBe(true);
      await expect(page.locator('[data-piece="bead-panel"]')).toHaveCount(0);
    });
  });
});

test.describe("closing an opened bead", () => {
  let server: Server;
  let tmp: string;

  test.beforeAll(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
    const bin = join(tmp, "bin");
    mkdirSync(bin);
    writeFileSync(join(bin, "bd"), standIn);
    chmodSync(join(bin, "bd"), 0o755);

    const shop = join(tmp, "shop");
    mkdirSync(join(shop, ".fixture"), { recursive: true });
    writeFileSync(join(shop, ".fixture", "prefix"), "sh\n");
    for (const [id, title] of [
      ["sh-12", "Ship the cart"],
      ["sh-13", "Price the cart"],
    ]) {
      writeFileSync(
        join(shop, ".fixture", `${id}.json`),
        JSON.stringify([
          {
            id,
            title,
            status: "open",
            description: "Carts are kept a day.",
            design: "",
            acceptance_criteria: "",
            notes: "",
          },
        ]),
      );
    }

    server = await startServer([], undefined, {
      PATH: `${bin}:${process.env.PATH}`,
    });

    const posted = await fetch(`${server.url}/api/asks`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        session: "s1",
        project: shop,
        source: "story-1",
        kind: "story",
        briefing: "the cart story",
        asks: [
          {
            question: "Does sh-12 or sh-13 need the flag?",
            options: ["Yes", "No"],
            recommendation: "Yes",
            why: "It is quick.",
          },
          {
            question: "Which port?",
            options: ["80", "8080"],
            recommendation: "80",
            why: "It is quick.",
          },
        ],
      }),
    });
    expect(posted.status, "POST /api/asks should succeed").toBe(200);
  });

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  const link = (page: Page, id: string) =>
    page
      .locator('#card-c1 [data-part="question"]')
      .locator('a[data-part="bead-link"]', { hasText: new RegExp(`^${id}$`) });
  const panel = (page: Page) => page.locator('[data-piece="bead-panel"]');
  const title = (page: Page) => panel(page).locator('[data-part="title"]');

  const openBead = async (page: Page) => {
    await link(page, "sh-12").click();
    await expect(title(page)).toHaveText("Ship the cart");
  };

  // Elm draws on the next animation frame, so a check that something is still
  // open has to wait for one, or it passes before a close is drawn.
  const drawn = (page: Page) =>
    page.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
    );

  // A point where the page shows nothing.
  const emptyGround = async (page: Page) => {
    const point = { x: 20, y: page.viewportSize()!.height - 30 };
    const onSomething = await page.evaluate(
      ({ x, y }) =>
        document
          .elementFromPoint(x, y)!
          .closest("a, button, textarea, [data-piece]:not([data-piece='lanes'], [data-piece='board'])") !== null,
      point,
    );
    expect(onSomething, "the point should be on empty ground").toBe(false);
    return point;
  };

  test("a click outside an opened bead closes it and leaves the report as it was", async ({
    page,
    browser,
  }) => {
    await page.goto(`${server.url}/`);

    await test.step("a click on empty ground closes the bead", async () => {
      await openBead(page);
      const ground = await emptyGround(page);

      await page.mouse.move(ground.x, ground.y);
      await page.mouse.down();
      await drawn(page);
      await expect(panel(page), "a press alone should leave the bead open").toBeVisible();
      await page.mouse.up();

      await expect(panel(page)).toHaveCount(0);
    });

    await test.step("a tap on empty ground closes the bead on a touch screen 390 px wide", async () => {
      const context = await browser.newContext({
        hasTouch: true,
        // Taller than the cards, or they fill the screen without the rule.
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
        "the body should fill the screen, so a tap below the cards lands on it",
      ).toHaveCSS("height", "1200px");
      const ground = await emptyGround(phone);

      await phone.touchscreen.tap(ground.x, ground.y);

      await expect(panel(phone)).toHaveCount(0);
      await context.close();
    });

    await test.step("a click on another bead's link opens that bead in its place", async () => {
      await openBead(page);

      await link(page, "sh-13").click();

      await drawn(page);
      await expect(title(page)).toHaveText("Price the cart");
    });

    await test.step("a selection dragged out of the bead leaves it open", async () => {
      await openBead(page);
      await panel(page).locator('[data-part="description"]').click();
      await drawn(page);
      await expect(panel(page), "a click inside the bead should leave it open").toBeVisible();
      const text = (await panel(page).locator('[data-part="description"]').boundingBox())!;
      const ground = await emptyGround(page);

      await page.mouse.move(text.x + 40, text.y + text.height / 2);
      await page.mouse.down();
      await page.mouse.move(ground.x, ground.y, { steps: 5 });
      await page.mouse.up();

      await drawn(page);
      await expect(panel(page)).toBeVisible();
    });

    await test.step("the report's text and cursor are kept after ESC closes the bead", async () => {
      const report = page.locator('[data-piece="report-box"]');
      const text = report.locator('[data-part="text"]');
      await page.locator('[data-piece="report-button"]').click();
      await expect(report).toBeVisible();
      await drawn(page);
      await expect(panel(page), "the Report button should leave the bead open").toBeVisible();
      await text.fill("The total is off by one");
      await text.click();
      await drawn(page);
      await expect(panel(page), "a click in the report should leave the bead open").toBeVisible();

      const ground = await emptyGround(page);
      await page.mouse.click(ground.x, ground.y);
      await expect(panel(page), "a click outside both should close the bead").toHaveCount(0);
      await expect(text).toHaveValue("The total is off by one");

      await openBead(page);
      await text.click();
      await page.keyboard.press("Escape");

      await expect(panel(page)).toHaveCount(0);
      await expect(text).toHaveValue("The total is off by one");
      await expect(text).toBeFocused();
    });

    // Last: it answers c1, which the steps above need open.
    await test.step("a click on an option closes the bead and picks the option", async () => {
      await openBead(page);

      await page.locator("#card-c1").getByRole("button", { name: "Yes (suggested)" }).click();

      await expect(panel(page)).toHaveCount(0);
      await expect(page.locator("#card-c1")).toHaveAttribute("data-state", "answered, picked");
      await expect(page.locator("#card-c1").getByRole("button", { name: "Yes (suggested) ✓" })).toBeVisible();
    });
  });
});

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

test("the bead panel fits a phone", async ({ browser }) => {
  const dir = mkdtempSync(join(tmpdir(), "docket-bd-"));
  let server: Server | undefined;
  try {
    const shop = join(dir, "shop");
    writeProject(shop, "sh", [
      {
        id: "sh-12",
        title: "Ship the cart",
        status: "open",
        description: "Carts are kept a day.",
        design: "",
        acceptance_criteria: "",
        notes: "",
      },
    ]);
    server = await startServer([], undefined, bdStandIn(dir));
    const question = "Which port should the proxy listen on while the old one is still bound?";
    await session(server.url, "s1", shop).asks([
      { question, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
    ]);
    const { page, context } = await openOnPhone(browser, server.url);
    const card = page.locator("#card-c1");
    await expect(card).toContainText(question);

    await card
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

    await panel.getByRole("button", { name: "Close" }).tap();
    await expect(panel).toHaveCount(0);

    await context.close();
  } finally {
    server?.stop();
    rmSync(dir, { recursive: true, force: true });
  }
});

const tabs = (page: Page) => page.locator('[data-piece="tabs"]');
const threadsTab = (page: Page) =>
  tabs(page).getByRole("link", { name: /^Threads( \(\d+\))?$/ });
const backlogTab = (page: Page) =>
  tabs(page).getByRole("link", { name: /^Backlog( \(\d+ ready\))?$/ });
const thread = (page: Page) => page.locator("#card-c1");
const beads = (page: Page) =>
  page.locator('section[data-piece="backlog-project"]');

// What the page shows of where the owner is.
const where = async (page: Page) => ({
  path: new URL(page.url()).pathname + new URL(page.url()).search,
  current: (
    await tabs(page).locator('a[aria-current="page"]').allTextContents()
  ).map((name) => name.replace(/ \(\d+( blocked| ready)?\)$/, "")),
  threads: await thread(page).isVisible(),
  work: await page.locator("#work").isVisible(),
  backlog: await beads(page).isVisible(),
  feed: await page.locator('[data-piece="feed"]').isVisible(),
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

test("a click outside a bead opened on Work or Backlog closes it and still does what it did", async ({
  page,
  request,
}) => {
  const dir = mkdtempSync(join(tmpdir(), "docket-bd-"));
  let server: Server | undefined;
  try {
    const alpha = join(dir, "alpha");
    writeProject(
      alpha,
      "al",
      [1, 2, 3].map((n) => ({
        id: `al-${n}`,
        title: `Bead ${n}`,
        status: "open",
        priority: 2,
        issue_type: "task",
      })),
    );
    server = await startServer([], undefined, bdStandIn(dir));
    // The units Work lists, under one running session.
    writeFileSync(
      join(server.sessions, `${process.pid}.json`),
      JSON.stringify({ pid: process.pid, sessionId: "s-work", name: "Docket dispatch", cwd: alpha }),
    );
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
    // Its card is what shows that Threads is on the page.
    await session(server.url, "s1", alpha).asks([
      { question: "Which port?", options: ["8080", "9090"], why: "It is the simplest." },
    ]);
    await projectKnown(request, server.url, "alpha");
    await page.setViewportSize({ width: 1280, height: 600 });

    const panel = page.locator('[data-piece="bead-panel"]');
    const unitBead = (id: string) =>
      page.locator('#work [data-part="id"]').getByText(id, { exact: true });
    await page.goto(`${server.url}/work`);
    await unitBead("al-2").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-2");

    await unitBead("al-3").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-3");

    await backlogTab(page).click();
    await shows(page, onBacklog);
    await expect(panel).toHaveCount(0);

    await page.goto(`${server.url}/backlog`);
    const bead = (id: string) => beads(page).getByText(id, { exact: true });
    await bead("al-1").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-1");

    await bead("al-2").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-2");

    await threadsTab(page).click();
    await shows(page, onThreads);
    await expect(panel).toHaveCount(0);
  } finally {
    server?.stop();
    rmSync(dir, { recursive: true, force: true });
  }
});
