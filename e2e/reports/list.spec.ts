// The browser test of the reports list, opened from the bar. It alone proves the
// wiring from reports filed through POST /api/reports, reviewed as
// `script/reports done` records it, and a stand-in bd's beads, through
// GET /api/board and GET /api/backlog, to the button's count and the list's
// lines, the press on a bead's id and the ways to close the list, and what only
// a browser shows: the bar's buttons whole at 390 and 360 pixels, on a phone and
// in a mouse-driven window, the list's place on a phone at those widths, the
// bead panel drawn over it, its height and own scrolling, and that a refresh
// keeps its scroll position and the cursor in a text box.
//
// Its cases are tested in:
// - go test (internal/board, internal/server): which reports are kept and
//   listed, their text and bead, what closes one, the older reports.
// - elm-test (web/tests): the groups, their order and headings, the button's
//   words, a line's time, text, id and state, a bead's link, Escape's order.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { projectKnown } from "../helpers/project";
import { bar, barBottom } from "../helpers/screen";

// The stand-in knows prefix al and the open bead al-1, which it lists and
// shows.
const standIn = `#!/bin/sh
if [ "$*" = "config get issue_prefix" ]; then
  echo al
  exit 0
fi
if [ "$*" = "list --json --limit 0" ]; then
  cat .fixture/list.json
  exit 0
fi
if [ "$*" = "ready --json --limit 0" ]; then
  echo '[]'
  exit 0
fi
if [ "$*" = "show --json -- al-1" ]; then
  cat .fixture/list.json
  exit 0
fi
echo "unexpected bd call: $*" >&2
exit 2
`;

const bead = {
  id: "al-1",
  title: "Rename a session from the page",
  status: "open",
  priority: 1,
  issue_type: "task",
  description: "A session is named once.",
  design: "",
  acceptance_criteria: "",
  notes: "",
};

let server: Server;
let tmp: string;

test.beforeAll(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-reports-"));
  const bin = join(tmp, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "bd"), standIn);
  chmodSync(join(bin, "bd"), 0o755);
  mkdirSync(join(tmp, "alpha", ".fixture"), { recursive: true });
  writeFileSync(join(tmp, "alpha", ".fixture", "list.json"), JSON.stringify([bead]));

  server = await startServer([], undefined, {
    PATH: `${bin}:${process.env.PATH}`,
  });
});

test.afterAll(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// An ask from the project alpha, which makes the project known to docket and
// puts a card with a text box on the board.
async function postAsk(request: APIRequestContext) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: join(tmp, "alpha"),
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: [
        {
          question: "Which first?",
          options: ["Login", "Font"],
          recommendation: "Login",
          why: "It is quick.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

// Files a report; a fresh server numbers them r1, r2, in the order filed.
async function fileReport(request: APIRequestContext, text: string) {
  const filed = await request.post(`${server.url}/api/reports`, {
    headers: { "Docket-Page": "e2e" },
    multipart: { text, page: '{"model":{},"messages":[],"scroll":{}}' },
  });
  expect(filed.status(), "POST /api/reports should succeed").toBe(200);
}

// Writes the report's outcome where `script/reports done` writes it.
function markDone(id: string, outcome: string) {
  writeFileSync(join(dirname(server.log), "reports", id, "reviewed"), `${outcome}\n`);
}

// Resolves once docket has logged the report's review, which it does at a scan,
// and a read of the board brings one on.
async function reviewLogged(request: APIRequestContext, id: string) {
  await expect
    .poll(
      async () => {
        await request.get(`${server.url}/api/board`);
        return readFileSync(server.log, "utf8")
          .split("\n")
          .filter((line) => line !== "")
          .map((line) => JSON.parse(line))
          .some((line) => line.action === "report.reviewed" && line.data.id === id);
      },
      { message: `docket should log the review of ${id}` },
    )
    .toBe(true);
}

const button = (page: Page) => page.locator('[data-piece="reports-button"]');
const list = (page: Page) => page.locator('[data-piece="reports-list"]');
const group = (page: Page, state: "unhandled" | "in-bead") =>
  list(page).locator(`[data-part="group"][data-state="${state}"]`);
const lines = (page: Page, state: "unhandled" | "in-bead") =>
  group(page, state).locator('[data-part="report"]');
const panel = (page: Page) => page.locator('[data-piece="bead-panel"]');
const beadLink = (page: Page) =>
  list(page).locator('a[data-part="bead-link"]', { hasText: /^al-1$/ });

// Whether what is drawn at the middle of the element is the element's own.
const onTop = (element: Locator) =>
  element.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return el.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
  });

// The bar's three buttons are inside the window and the bar, and clear of one
// another.
async function expectBarButtonsWhole(page: Page) {
  const buttons = [
    page.locator('[data-piece="start-button"]'),
    page.locator('[data-piece="report-button"]'),
    button(page),
  ];
  for (const b of buttons) await expect(b).toBeInViewport({ ratio: 1 });
  const boxes = await Promise.all(buttons.map(async (b) => (await b.boundingBox())!));
  const around = (await bar(page).boundingBox())!;
  for (const [i, a] of boxes.entries()) {
    const inBar =
      a.x >= around.x - 0.5 &&
      a.x + a.width <= around.x + around.width + 0.5 &&
      a.y >= around.y - 0.5 &&
      a.y + a.height <= around.y + around.height + 0.5;
    expect(inBar, "each of the bar's buttons should lie inside the bar").toBe(true);
    for (const b of boxes.slice(i + 1)) {
      const overlap =
        a.x < b.x + b.width - 0.5 &&
        b.x < a.x + a.width - 0.5 &&
        a.y < b.y + b.height - 0.5 &&
        b.y < a.y + a.height - 0.5;
      expect(overlap, "no two of the bar's buttons should overlap").toBe(false);
    }
  }
}

async function expectNoSidewaysScroll(page: Page) {
  const w = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(w.scroll, "the page should not scroll sideways").toBe(w.client);
}

test.use({ viewport: { width: 1280, height: 600 } });

test("the reports list shows the reports not closed, each with its bead @long", async ({
  page,
  browser,
  request,
}) => {
  await postAsk(request);
  await projectKnown(request, server.url, "alpha");
  await fileReport(request, "Rename the sessions");
  await fileReport(request, "I missed a permission prompt");
  await fileReport(request, "We need a log of events");
  markDone("r1", "al-1");
  await reviewLogged(request, "r1");
  await page.goto(`${server.url}/`);

  await test.step("the button after Report says how many are unhandled", async () => {
    await expect(page.locator('#report-button + [data-piece="reports-button"]')).toHaveText(
      "Reports (2)",
    );
    await expect(list(page)).toHaveCount(0);
  });

  await test.step("a press on it lists both groups with their lines", async () => {
    await button(page).click();

    await expect(group(page, "unhandled").locator('[data-part="heading"]')).toHaveText(
      "Not handled yet (2)",
    );
    await expect(lines(page, "unhandled").locator('[data-part="id"]')).toHaveText(["r3", "r2"]);
    await expect(lines(page, "unhandled").locator('[data-part="text"]')).toHaveText([
      "We need a log of events",
      "I missed a permission prompt",
    ]);
    await expect(lines(page, "unhandled").locator('[data-part="at"]')).toHaveText([
      /\d\d:\d\d$/,
      /\d\d:\d\d$/,
    ]);
    await expect(group(page, "in-bead").locator('[data-part="heading"]')).toHaveText(
      "In a bead (1)",
    );
    const built = lines(page, "in-bead");
    await expect(built.locator('[data-part="id"]')).toHaveText(["r1"]);
    await expect(built.locator('[data-part="text"]')).toHaveText("Rename the sessions");
    await expect(built.locator('[data-part="bead"]')).toHaveText("al-1");
    await expect(built.locator('[data-part="title"]')).toHaveText(bead.title);
    await expect(built.locator('[data-part="status"]')).toHaveText("open");
  });

  await test.step("a press on a bead's id opens the bead over the list", async () => {
    await beadLink(page).click();

    await expect(panel(page)).toHaveAttribute("data-state", "shown");
    await expect(panel(page)).toContainText(bead.description);
    expect(await onTop(panel(page)), "the bead panel should be drawn on top").toBe(true);
    await expect(list(page)).toBeVisible();

    await panel(page).getByRole("button", { name: "Close" }).click();
    await expect(panel(page)).toHaveCount(0);
    await expect(list(page)).toBeVisible();
  });

  await test.step("Close, the button again and Escape each close the list", async () => {
    await list(page).locator('[data-part="close"]').click();
    await expect(list(page)).toHaveCount(0);

    await button(page).click();
    await expect(list(page)).toBeVisible();
    await button(page).click();
    await expect(list(page)).toHaveCount(0);

    await button(page).click();
    await expect(list(page)).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(list(page)).toHaveCount(0);
  });

  await test.step("a long list is no higher than the window and scrolls in itself", async () => {
    await button(page).click();
    for (let i = 4; i <= 30; i++) await fileReport(request, `Report number ${i}`);

    await expect(button(page)).toHaveText("Reports (29)");
    await expect(lines(page, "unhandled")).toHaveCount(29);
    const box = (await list(page).boundingBox())!;
    expect(box.y, "the list should start below the bar").toBeGreaterThanOrEqual(
      await barBottom(page),
    );
    expect(box.y + box.height, "the list should end inside the window").toBeLessThanOrEqual(600);
    expect(
      await list(page).evaluate((el) => el.scrollHeight > el.clientHeight),
      "the list should have more than it shows",
    ).toBe(true);
  });

  await test.step("a refresh keeps the list's scroll position and the text box's cursor", async () => {
    const field = page.locator("#card-c1 textarea");
    await field.fill("half an answer");
    await list(page).evaluate((el) => (el.scrollTop = 100));

    // r2 is the last unhandled line, below what the list shows.
    markDone("r2", "dropped: no longer needed");

    await expect(button(page)).toHaveText("Reports (28)");
    await expect(lines(page, "unhandled")).toHaveCount(28);
    expect(await list(page).evaluate((el) => el.scrollTop), "the list's scroll position").toBe(100);
    await expect(field).toBeFocused();
    await expect(field).toHaveValue("half an answer");
  });

  for (const width of [390, 360]) {
    await test.step(`on a phone ${width} pixels wide the bar and the list fit`, async () => {
      const context = await browser.newContext({
        viewport: { width, height: 844 },
        hasTouch: true,
        isMobile: true,
      });
      const phone = await context.newPage();
      await phone.goto(`${server.url}/`);
      await expect(button(phone)).toHaveText("Reports (28)");

      await expectBarButtonsWhole(phone);
      await expectNoSidewaysScroll(phone);

      await button(phone).tap();

      await expect(list(phone)).toBeVisible();
      const box = (await list(phone).boundingBox())!;
      expect(box.x, "the list should be 8 pixels inside the left edge").toBeCloseTo(8, 1);
      expect(box.x + box.width, "the list should be 8 pixels inside the right edge").toBeCloseTo(
        width - 8,
        1,
      );
      await expectNoSidewaysScroll(phone);

      await beadLink(phone).tap();

      await expect(panel(phone)).toHaveAttribute("data-state", "shown");
      expect(await onTop(panel(phone)), "the bead panel should be drawn over the list").toBe(true);

      await context.close();
    });

    await test.step(`with a mouse ${width} pixels wide the bar fits`, async () => {
      const context = await browser.newContext({ viewport: { width, height: 844 } });
      const narrow = await context.newPage();
      await narrow.goto(`${server.url}/`);
      await expect(button(narrow)).toHaveText("Reports (28)");

      await expectBarButtonsWhole(narrow);
      await expectNoSidewaysScroll(narrow);

      await context.close();
    });
  }
});
