// That you see the reports not closed, each with its bead, from reports and
// reviews through docket and bd to the page, in a wide window and on a phone.
// The cases: the Elm and Go tests of reports.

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
import { bar, barBottom, barButtons, box, openedBead, reportsButton, whileShown } from "../helpers/screen";
import { fields, thread } from "../threads/you";
import {
  beadLink, groupHeading, lineBead, lineBeadStatus, lineBeadTitle, lineId, lineText, lineTime,
  reportGroup, reportLines, reportsButtonAfterReport, reportsList,
} from "./you";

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
// puts a thread with a text field on the page.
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
// and a read of /api/snapshot brings one on.
async function reviewLogged(request: APIRequestContext, id: string) {
  await expect
    .poll(
      async () => {
        await request.get(`${server.url}/api/snapshot`);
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

// Whether what is drawn at the middle of the element is the element's own.
const onTop = (element: Locator) =>
  element.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return el.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
  });

// The bar's three buttons are inside the window and the bar, and clear of one
// another.
async function expectBarButtonsWhole(page: Page) {
  const buttons = barButtons(page);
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

test("you see the reports not closed, each with its bead", { tag: "@long" }, async ({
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

  await test.step("the button after Report says how many are not handled yet", async () => {
    await expect(reportsButtonAfterReport(page)).toHaveText("Reports (2)");
    await expect(reportsList(page)).toHaveCount(0);
  });

  await test.step("you press it, and both groups are listed with their lines", async () => {
    await reportsButton(page).click();

    const unhandled = reportGroup(page, "unhandled");
    await expect(groupHeading(unhandled)).toHaveText("Not handled yet (2)");
    await expect(lineId(reportLines(unhandled))).toHaveText(["r3", "r2"]);
    await expect(lineText(reportLines(unhandled))).toHaveText([
      "We need a log of events",
      "I missed a permission prompt",
    ]);
    await expect(lineTime(reportLines(unhandled))).toHaveText([
      /\d\d:\d\d$/,
      /\d\d:\d\d$/,
    ]);
    const inBead = reportGroup(page, "in-bead");
    await expect(groupHeading(inBead)).toHaveText("In a bead (1)");
    const built = reportLines(inBead);
    await expect(lineId(built)).toHaveText(["r1"]);
    await expect(lineText(built)).toHaveText("Rename the sessions");
    await expect(lineBead(built)).toHaveText("al-1");
    await expect(lineBeadTitle(built)).toHaveText(bead.title);
    await expect(lineBeadStatus(built)).toHaveText("open");
  });

  await test.step("you press a bead's id, and the bead opens over the list", async () => {
    await beadLink(page, "al-1").click();

    await expect(whileShown(openedBead(page))).toHaveCount(1);
    await expect(openedBead(page)).toContainText(bead.description);
    expect(await onTop(openedBead(page)), "the opened bead should be drawn on top").toBe(true);
    await expect(reportsList(page)).toBeVisible();

    await openedBead(page).getByRole("button", { name: "Close" }).click();
    await expect(openedBead(page)).toHaveCount(0);
    await expect(reportsList(page)).toBeVisible();
  });

  await test.step("you press the button again, and the list closes", async () => {
    await reportsButton(page).click();
    await expect(reportsList(page)).toHaveCount(0);
  });

  await test.step("the list grows long, stays inside the window and scrolls in itself", async () => {
    await reportsButton(page).click();
    for (let i = 4; i <= 30; i++) await fileReport(request, `Report number ${i}`);

    await expect(reportsButton(page)).toHaveText("Reports (29)");
    await expect(reportLines(reportGroup(page, "unhandled"))).toHaveCount(29);
    const edges = await box(reportsList(page));
    expect(edges.top, "the list should start below the bar").toBeGreaterThanOrEqual(
      await barBottom(page),
    );
    expect(edges.bottom, "the list should end inside the window").toBeLessThanOrEqual(600);
    expect(
      await reportsList(page).evaluate((el) => el.scrollHeight > el.clientHeight),
      "the list should have more than it shows",
    ).toBe(true);
  });

  await test.step("the page refreshes, and your place in the list and your cursor stay", async () => {
    const field = fields(thread(page, "Which first?"));
    await field.fill("half an answer");
    await reportsList(page).evaluate((el) => (el.scrollTop = 100));

    // r2 is the last unhandled line, below what the list shows.
    markDone("r2", "dropped: no longer needed");

    await expect(reportsButton(page)).toHaveText("Reports (28)");
    await expect(reportLines(reportGroup(page, "unhandled"))).toHaveCount(28);
    expect(await reportsList(page).evaluate((el) => el.scrollTop), "the list's scroll position").toBe(100);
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
      await expect(reportsButton(phone)).toHaveText("Reports (28)");

      await expectBarButtonsWhole(phone);
      await expectNoSidewaysScroll(phone);

      await reportsButton(phone).tap();

      await expect(reportsList(phone)).toBeVisible();
      const edges = await box(reportsList(phone));
      expect(edges.left, "the list should be 8 pixels inside the left edge").toBeCloseTo(8, 1);
      expect(edges.right, "the list should be 8 pixels inside the right edge").toBeCloseTo(
        width - 8,
        1,
      );
      await expectNoSidewaysScroll(phone);

      await beadLink(phone, "al-1").tap();

      await expect(whileShown(openedBead(phone))).toHaveCount(1);
      expect(await onTop(openedBead(phone)), "the opened bead should be drawn over the list").toBe(true);

      await context.close();
    });

    await test.step(`with a mouse ${width} pixels wide the bar fits`, async () => {
      const context = await browser.newContext({ viewport: { width, height: 844 } });
      const narrow = await context.newPage();
      await narrow.goto(`${server.url}/`);
      await expect(reportsButton(narrow)).toHaveText("Reports (28)");

      await expectBarButtonsWhole(narrow);
      await expectNoSidewaysScroll(narrow);

      await context.close();
    });
  }
});
