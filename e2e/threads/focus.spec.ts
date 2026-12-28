// Browser tests of where the owner is on the board: the card with focus is
// marked focused and its stack active, a click on the board's ground leaves it
// so, a click on an option moves it on to the next card, and the focused card is
// drawn in the focused line and ground over its answered or parked state. A
// click on a folded parked card opens it, and a press below a parked card that
// would fold still answers, as does one during which a park lands and takes its
// line with it; a press that gets no release ends at the next mouse move. A
// press below an answered card whose controls would go still answers, and a
// detail of an answered card without controls opens at the first click. A card
// parked again while its answer is on the way folds at once. Once a park, by
// the button or the key, or the undo of a changed pick has landed, a report
// records no press for a click on the ground. They alone prove
// these through a real browser's focus, mouse, drag, layout, requests and
// computed colours, in the dark scheme.
//
// Which message each focus event sends, the place each model gives a card, the
// stack's activity and that no stack is active before a card is focused are
// tested in web/tests/Threads/FocusTest.elm. What a folded card shows and which
// cards fold are tested in web/tests/Threads/ParkedFoldTest.elm, and which
// cards a press holds open, when the page listens and which mouse events count
// in web/tests/Threads/ParkedHeldTest.elm. When an answered card shows its
// controls, what its clicks send and how a press holds it are tested in
// web/tests/Threads/AnsweredControlsTest.elm. The light scheme's values and the
// focused rules' variables are tested in internal/server/styleguide_test.go.
// Typing in a card's field is a step in e2e/threads/keyboard.spec.ts. Drawing a
// report's saved focus is tested in web/tests/Reports/ReporterTest.elm, and
// restoring a filed report's focus end to end in e2e/reports/filing.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";

let server: Server;
const servers: Server[] = [];
// The reports filed on this test's server.
let filed = 0;

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  filed = 0;
  const post = async (
    session: string,
    project: string,
    source: string,
    asks: { question: string; options: string[] }[],
  ) => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project,
        source,
        kind: "story",
        briefing: "the next step",
        asks: asks.map(({ question, options }) => ({
          question,
          options,
          recommendation: options[0],
          why: "It is the simplest.",
        })),
      },
    });
    expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
  };
  await post("s1", "/work/shop", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?", options: ["yes", "no"] },
  ]);
  await post("s3", "/work/blog", "post-7", [
    { question: "Keep the flag?", options: ["yes", "no"] },
  ]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

function stackOf(page: Page, session: string) {
  return page.locator('[data-piece="stack"]', {
    has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
  });
}

const park = (page: Page, card: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name: "park", exact: true });

const firstOption = (page: Page, card: string) =>
  page.locator(`#card-${card} .options button`).first();

// Files a report on the test server and counts the presses its history holds.
async function pressesReported(page: Page) {
  const id = `r${++filed}`;
  await page.keyboard.press("~");
  await page.locator("#report-text").fill("presses");
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText(`Filed ${id}`);
  await page.keyboard.press("Escape");
  await expect(page.locator("#report-box")).toHaveCount(0);
  const report = readFileSync(join(server.dir, "reports", id, "page.json"), "utf8");
  return report.split('"PressStarted"').length - 1;
}

// A poll can show an action done before the action's own board reply lands, so
// this tries again until that has.
async function expectGroundClickUnrecorded(page: Page) {
  await expect(async () => {
    const before = await pressesReported(page);
    await page.mouse.click(1, 1);
    expect((await pressesReported(page)) - before, "presses recorded for a click on the ground").toBe(0);
  }).toPass({ timeout: 5000 });
}

test("the card the owner tabs into is focused and its stack active", async ({ page }) => {
  await page.goto(`${server.url}/`);

  await park(page, "c2").focus();

  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveText("active");
  await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveCount(0);

  await test.step("focus moves to another stack's card", async () => {
    await firstOption(page, "c3").focus();

    await expect(page.locator("#card-c3")).toHaveAttribute("data-place", "focused");
    await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "none");
    await expect(stackOf(page, "s3").locator('[data-part="active-label"]')).toHaveText("active");
    await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveCount(0);
  });
});

test("focus stays on the card when the owner clicks the board's ground", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await park(page, "c2").focus();
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");

  await page.mouse.click(1, 1);

  await expect(park(page, "c2")).not.toBeFocused();
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await expect(stackOf(page, "s1").locator('[data-part="active-label"]')).toHaveText("active");

  await test.step("once a changed pick's undo has landed, a click on the ground is not recorded", async () => {
    const c1 = page.locator("#card-c1");
    const other = c1.locator(".options button").nth(1);
    await firstOption(page, "c1").click();
    await expect(c1).toHaveAttribute("data-state", "answered, picked");
    await other.click();
    await expect(other).toHaveText(/9090 ✓$/);
    await page.keyboard.press("u");
    // u moves the focus back here.
    await expect(c1).toHaveAttribute("data-place", "focused");
    await expect(firstOption(page, "c1")).toHaveText(/8080 \(suggested\) ✓$/);
    await firstOption(page, "c3").focus();

    await expectGroundClickUnrecorded(page);
  });

  await test.step("once parks have landed, a click on the ground is not recorded", async () => {
    await park(page, "c2").click();
    await expect(page.locator("#card-c2")).toHaveAttribute("data-state", "parked");
    await firstOption(page, "c1").focus();
    await page.keyboard.press("p");
    await expect(page.locator("#card-c1")).toHaveAttribute("data-state", "parked");
    await firstOption(page, "c3").focus();

    await expectGroundClickUnrecorded(page);
  });
});

test("an answered or parked card keeps its state and takes the focused outline", { tag: "@long" }, async ({
  page,
  request,
}) => {
  const line = "rgb(240, 223, 175)";
  const ground = "rgb(79, 79, 79)";
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(`${server.url}/`);

  await test.step("a plain focused card's line and ground", async () => {
    await park(page, "c2").focus();

    const c2 = page.locator("#card-c2");
    await expect(c2).toHaveAttribute("data-place", "focused");
    await expect(c2).toHaveCSS("outline-color", line);
    await expect(c2).toHaveCSS("outline-style", "solid");
    await expect(c2).toHaveCSS("outline-width", "2px");
    await expect(c2).toHaveCSS("background-color", ground);
  });

  await page.locator("#card-c1").getByRole("button", { name: "8080 (suggested)" }).click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
  await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
  await park(page, "c2").click();
  await expect(page.locator("#card-c2")).toContainText("parked");

  await firstOption(page, "c1").focus();

  const c1 = page.locator("#card-c1");
  await expect(c1).toHaveAttribute("data-state", "answered, picked");
  await expect(c1).toHaveAttribute("data-place", "focused");
  await expect(c1).toHaveCSS("outline-color", line);
  await expect(c1).toHaveCSS("outline-style", "solid");
  await expect(c1).toHaveCSS("outline-width", "2px");

  await test.step("clicking a folded card opens it", async () => {
    const c2 = page.locator("#card-c2");
    await expect(c2.locator("button")).toHaveCount(0);

    await c2.locator('[data-part="question"]').click();

    await expect(c2.locator(".options button")).toHaveCount(2);
    await expect(c2).toHaveAttribute("data-state", "parked");
    await expect(c2).toHaveAttribute("data-place", "focused");
    await expect(c2).toHaveCSS("outline-color", line);
    await expect(c2).toHaveCSS("outline-style", "solid");
    await expect(c2).toHaveCSS("outline-width", "2px");
  });

  await test.step("a card parked again while its answer is on the way folds at once", async () => {
    const c2 = page.locator("#card-c2");
    let deliver = () => {};
    const delayed = new Promise<void>((done) => (deliver = done));
    // The reply is made up, so the server's card stays parked throughout.
    await page.route("**/api/cards/c2/answer", async (route) => {
      await delayed;
      await route.fulfill({ status: 204 });
    });
    const sent = page.waitForRequest("**/api/cards/c2/answer");
    await firstOption(page, "c2").click();
    await sent;
    await park(page, "c2").click();
    await firstOption(page, "c3").focus();
    await expect(c2).toHaveAttribute("data-place", "none");
    await expect(c2.locator("button")).toHaveCount(0);

    deliver();

    await expect(c2.locator('[data-part="unsent"]')).toHaveCount(0);
    await expect(c2.locator("button")).toHaveCount(0);
  });

  await test.step("a click below a card that folds still answers", async () => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s4",
        project: "/work/docs",
        source: "guide-2",
        kind: "story",
        briefing: "the next step",
        asks: ["Which theme?", "Which font?"].map((question) => ({
          question,
          options: ["serif", "sans"],
          recommendation: "serif",
          why: "It is the simplest.\n\nIt needs no new file.\n\nIt reads well on paper.",
        })),
      },
    });
    expect(posted.status(), "POST /api/asks for s4 should succeed").toBe(200);
    // Tall enough that nothing scrolls: on a scrolled page Chromium's scroll
    // anchoring would keep p2 still while p1 folds.
    await page.setViewportSize({ width: 1280, height: 2000 });
    const p1 = page.locator("#card-c4");
    const p2 = page.locator("#card-c5");
    await park(page, "c4").click();
    await expect(p1.locator("button")).toHaveCount(0);
    await p1.locator('[data-part="question"]').click();
    await expect(p1.locator(".options button")).toHaveCount(2);
    await expect(p1).toHaveAttribute("data-place", "focused");
    const option = firstOption(page, "c5");
    const full = (await p1.boundingBox())!;
    const box = (await option.boundingBox())!;
    expect(box.y, "p2's option should be below p1").toBeGreaterThan(full.y + full.height);

    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    // Long enough for the page to draw what the press's focus changed.
    await page.waitForTimeout(100);
    await page.mouse.up();

    await expect(p2).toHaveAttribute("data-state", "answered, picked");
    await expect(option).toHaveText(/serif \(suggested\) ✓$/);
    await expect(p1.locator("button")).toHaveCount(0);
    const moved = (await option.boundingBox())!;
    expect(box.y - moved.y, "p1's fold should have moved p2's option off the pressed point").toBeGreaterThan(box.height);
  });

  const p3 = page.locator("#card-c6");
  const p4 = page.locator("#card-c7");

  await test.step("a park that lands during a press does not swallow it", async () => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s5",
        project: "/work/later",
        source: "guide-3",
        kind: "story",
        briefing: "the next step",
        asks: ["Which size?", "Which note? See /work/later/notes.md"].map((question) => ({
          question,
          options: ["small", "large"],
          recommendation: "small",
          why: "It is the simplest.\n\nIt needs no new file.\n\nIt reads well on paper.",
        })),
      },
    });
    expect(posted.status(), "POST /api/asks for s5 should succeed").toBe(200);
    await expect(p4.locator(".options button")).toHaveCount(2);
    let deliver = () => {};
    const delayed = new Promise<void>((done) => (deliver = done));
    await page.route("**/api/cards/c6/later", async (route) => {
      await delayed;
      await route.continue();
    });
    const sent = page.waitForRequest("**/api/cards/c6/later");
    await park(page, "c6").click();
    await sent;
    await expect(p4).toHaveAttribute("data-place", "focused");
    await expect(p3).toHaveAttribute("data-state", "parked");
    await expect(p3.locator("button")).toHaveCount(0);
    const line = p3.locator('[data-part="unsent"]');
    await expect(line).toBeVisible();
    const option = firstOption(page, "c7");
    const box = (await option.boundingBox())!;

    // Near the option's foot, so that any move up takes it off the pointer.
    await page.mouse.move(box.x + box.width / 2, box.y + box.height - 2);
    await page.mouse.down();
    deliver();
    await expect(page.locator('[data-piece="sync"]')).toHaveCount(0);
    await expect(line).toBeVisible();
    await page.mouse.up();

    await expect(p4).toHaveAttribute("data-state", "answered, picked");
    await expect(line).toHaveCount(0);
    const moved = (await option.boundingBox())!;
    expect(box.y - moved.y, "p3's line going should have moved p4's option off the pressed point").toBeGreaterThan(2);
  });

  await test.step("a press that ends in a drag folds the card at the next mouse move", async () => {
    await p3.locator('[data-part="question"]').click();
    await expect(p3.locator(".options button")).toHaveCount(2);
    const link = (await p4.locator('[data-part="file-link"]').boundingBox())!;

    await page.mouse.move(link.x + link.width / 2, link.y + link.height / 2);
    await page.mouse.down();
    await page.mouse.move(600, 1900, { steps: 5 });
    await page.mouse.up();
    await expect(p4).toHaveAttribute("data-place", "focused");
    await expect(p3.locator(".options button"), "the drag should have left p3 held").toHaveCount(2);
    await page.mouse.move(620, 1900);

    await expect(p3.locator("button")).toHaveCount(0);
  });

  const c8 = page.locator("#card-c8");
  const c9 = page.locator("#card-c9");

  await test.step("a click below an answered card still answers", async () => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s6",
        project: "/work/notes",
        source: "guide-4",
        kind: "story",
        briefing: "the next step",
        asks: ["Which paper?", "Which ink?"].map((question) => ({
          question,
          options: ["plain", "lined"],
          recommendation: "plain",
          why: "It is the simplest.",
        })),
      },
    });
    expect(posted.status(), "POST /api/asks for s6 should succeed").toBe(200);
    // Tall enough for every card above, so that nothing scrolls.
    await page.setViewportSize({ width: 1280, height: 4000 });
    await firstOption(page, "c8").click();
    await expect(c8).toHaveAttribute("data-state", "answered, picked");
    await expect(c9).toHaveAttribute("data-place", "focused");
    // The page blurs the clicked button a frame later; focus it again after that.
    await expect(firstOption(page, "c8")).not.toBeFocused();
    await firstOption(page, "c8").focus();
    await expect(c8).toHaveAttribute("data-place", "focused");
    await expect(park(page, "c8")).toBeVisible();
    const option = firstOption(page, "c9");
    const full = (await c8.boundingBox())!;
    const box = (await option.boundingBox())!;
    expect(box.y, "c9's option should be below c8").toBeGreaterThan(full.y + full.height);

    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    // Long enough for the page to draw what the press's focus changed.
    await page.waitForTimeout(100);
    await page.mouse.up();

    await expect(c9).toHaveAttribute("data-state", "answered, picked");
    await expect(option).toHaveText(/plain \(suggested\) ✓$/);
    await expect(park(page, "c8")).toHaveCount(0);
    await expect(c8.locator("textarea")).toHaveCount(0);
    await expect(c8.locator(".options button")).toHaveCount(2);
    const moved = (await option.boundingBox())!;
    expect(box.y - moved.y, "c8's controls going should have moved c9's option off the pressed point").toBeGreaterThan(
      box.height / 2,
    );
  });

  await test.step("a detail of an answered card without controls opens at the first click", async () => {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s7",
        project: "/work/themes",
        source: "guide-5",
        kind: "story",
        briefing: "the next step",
        asks: ["Which theme?", "Which font?"].map((question) => ({
          question,
          options: ["serif", "sans"],
          recommendation: "serif",
          why: "It is the simplest.",
          details: [{ title: "Today", body: "We use serif." }],
        })),
      },
    });
    expect(posted.status(), "POST /api/asks for s7 should succeed").toBe(200);
    const c10 = page.locator("#card-c10");
    await firstOption(page, "c10").click();
    await expect(c10).toHaveAttribute("data-state", "answered, picked");
    await expect(page.locator("#card-c11")).toHaveAttribute("data-place", "focused");
    await expect(park(page, "c10")).toHaveCount(0);
    const summary = c10.locator("summary");
    const box = (await summary.boundingBox())!;

    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.waitForTimeout(100);
    await page.mouse.up();

    await expect(c10.locator("details")).toHaveAttribute("open", "");
    await expect(summary).toBeFocused();
    await expect(c10).toHaveAttribute("data-place", "focused");
    await expect(park(page, "c10")).toBeVisible();
  });
});
