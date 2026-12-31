// That the thread you are on is marked, with its stack, that it stays yours and
// keeps its look, and that a press lands where threads move under your mouse.
// The cases: the Elm and Go tests of threads.

import { test, expect, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { reportField, reportForm, syncLine } from "../helpers/screen";
import { Ask, session } from "../helpers/session";
import {
  activeLabel, buttons, detail, detailToggle, fields, fileLink, firstOption, notSentLine, options, park, parkButton,
  questionLine, stack, thread, threadIn, whileElsewhere, whileOn, whileParked, whilePickAnswered,
} from "./you";

let server: Server;
const servers: Server[] = [];
// The reports filed on this test's server.
let filed = 0;

// Asks of a session, each with the first of its options suggested.
const ask = (id: string, project: string, source: string, asks: (Ask & { options: string[] })[]) =>
  session(server.url, id, project).asks(
    asks.map((ask) => ({ why: "It is the simplest.", ...ask })),
    { source },
  );

test.beforeEach(async () => {
  server = await startServer();
  servers.push(server);
  filed = 0;
  await ask("s1", "/work/shop", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?", options: ["yes", "no"] },
  ]);
  await ask("s3", "/work/blog", "post-7", [{ question: "Keep the flag?", options: ["yes", "no"] }]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Files a report on the test server and counts the presses its history holds.
async function pressesReported(page: Page) {
  const id = `r${++filed}`;
  await page.keyboard.press("~");
  await reportField(page).fill("presses");
  await reportField(page).press("Enter");
  await expect(page.getByText(`Filed ${id}`, { exact: true })).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(reportForm(page)).toHaveCount(0);
  const report = readFileSync(join(server.dir, "reports", id, "page.json"), "utf8");
  return report.split('"PressStarted"').length - 1;
}

// A poll can show an action done before the action's own reply lands, so this
// tries again until that has.
async function expectGroundClickUnrecorded(page: Page) {
  await expect(async () => {
    const before = await pressesReported(page);
    await page.mouse.click(1, 1);
    expect((await pressesReported(page)) - before, "presses recorded for a click beside the threads").toBe(0);
  }).toPass({ timeout: 5000 });
}

test("the thread you Tab into is the one you are on", async ({ page }) => {
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");
  await page.goto(`${server.url}/`);

  await parkButton(title).focus();

  await expect(whileOn(title)).toHaveCount(1);
  await expect(activeLabel(stack(page, "s1"))).toHaveText("active");
  await expect(activeLabel(stack(page, "s3"))).toHaveCount(0);

  await test.step("you move into a thread of another stack, and you are on it", async () => {
    await firstOption(flag).focus();

    await expect(whileOn(flag)).toHaveCount(1);
    await expect(whileElsewhere(title)).toHaveCount(1);
    await expect(activeLabel(stack(page, "s3"))).toHaveText("active");
    await expect(activeLabel(stack(page, "s1"))).toHaveCount(0);
  });
});

test("a click beside the threads leaves you where you are", async ({ page }) => {
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");
  await page.goto(`${server.url}/`);
  await parkButton(title).focus();
  await expect(whileOn(title)).toHaveCount(1);

  await page.mouse.click(1, 1);

  await expect(parkButton(title)).not.toBeFocused();
  await expect(whileOn(title)).toHaveCount(1);
  await expect(activeLabel(stack(page, "s1"))).toHaveText("active");

  await test.step("once your undo of a changed pick has landed, a click beside the threads is not recorded", async () => {
    const other = options(port).nth(1);
    await firstOption(port).click();
    await expect(whilePickAnswered(port)).toHaveCount(1);
    await other.click();
    await expect(other).toHaveText(/9090 ✓$/);
    await page.keyboard.press("u");
    // u moves the focus back here.
    await expect(whileOn(port)).toHaveCount(1);
    await expect(firstOption(port)).toHaveText(/8080 \(suggested\) ✓$/);
    await firstOption(flag).focus();

    await expectGroundClickUnrecorded(page);
  });

  await test.step("once your parks have landed, a click beside the threads is not recorded", async () => {
    await park(title);
    await expect(whileParked(title)).toHaveCount(1);
    await firstOption(port).focus();
    await page.keyboard.press("p");
    await expect(whileParked(port)).toHaveCount(1);
    await firstOption(flag).focus();

    await expectGroundClickUnrecorded(page);
  });
});

test("an answered or parked thread keeps its look, and a press in it counts", { tag: "@long" }, async ({ page }) => {
  const line = "rgb(240, 223, 175)";
  const ground = "rgb(79, 79, 79)";
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");
  // The dark scheme's values; the light ones are tested in
  // internal/server/styleguide_test.go.
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(`${server.url}/`);

  await test.step("the line and ground of an open thread you are on", async () => {
    await parkButton(title).focus();

    await expect(whileOn(title)).toHaveCount(1);
    await expect(title).toHaveCSS("outline-color", line);
    await expect(title).toHaveCSS("outline-style", "solid");
    await expect(title).toHaveCSS("outline-width", "2px");
    await expect(title).toHaveCSS("background-color", ground);
  });

  await port.getByRole("button", { name: "8080 (suggested)" }).click();
  await expect(port).toContainText("Answered");
  await expect(whileOn(title)).toHaveCount(1);
  await park(title);
  await expect(title).toContainText("parked");

  await firstOption(port).focus();

  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(whileOn(port)).toHaveCount(1);
  await expect(port).toHaveCSS("outline-color", line);
  await expect(port).toHaveCSS("outline-style", "solid");
  await expect(port).toHaveCSS("outline-width", "2px");

  await test.step("you click a folded thread, and it opens", async () => {
    await expect(buttons(title)).toHaveCount(0);

    await questionLine(title).click();

    await expect(options(title)).toHaveCount(2);
    await expect(whileParked(title)).toHaveCount(1);
    await expect(whileOn(title)).toHaveCount(1);
    await expect(title).toHaveCSS("outline-color", line);
    await expect(title).toHaveCSS("outline-style", "solid");
    await expect(title).toHaveCSS("outline-width", "2px");
  });

  await test.step("you park a thread again while your answer is on the way, and it folds at once", async () => {
    let deliver = () => {};
    const delayed = new Promise<void>((done) => (deliver = done));
    // The reply is made up, so the server's thread stays parked throughout.
    await page.route("**/api/threads/c2/answer", async (route) => {
      await delayed;
      await route.fulfill({ status: 204 });
    });
    const sent = page.waitForRequest("**/api/threads/c2/answer");
    await firstOption(title).click();
    await sent;
    await park(title);
    await firstOption(flag).focus();
    await expect(whileElsewhere(title)).toHaveCount(1);
    await expect(buttons(title)).toHaveCount(0);

    deliver();

    await expect(notSentLine(title)).toHaveCount(0);
    await expect(buttons(title)).toHaveCount(0);
  });

  // s4 asks these two here, and s7 asks the same two further down.
  const theme = threadIn(stack(page, "s4"), "Which theme?");
  const font = threadIn(stack(page, "s4"), "Which font?");

  await test.step("you click below a thread that folds, and your click still answers", async () => {
    await ask(
      "s4",
      "/work/docs",
      "guide-2",
      ["Which theme?", "Which font?"].map((question) => ({
        question,
        options: ["serif", "sans"],
        why: "It is the simplest.\n\nIt needs no new file.\n\nIt reads well on paper.",
      })),
    );
    // Tall enough that nothing scrolls: on a scrolled page Chromium's scroll
    // anchoring would keep the font still while the theme folds.
    await page.setViewportSize({ width: 1280, height: 2000 });
    await park(theme);
    await expect(buttons(theme)).toHaveCount(0);
    // Its "not sent" line going would move the font under the pointer.
    await expect(notSentLine(theme)).toHaveCount(0);
    await questionLine(theme).click();
    await expect(options(theme)).toHaveCount(2);
    await expect(whileOn(theme)).toHaveCount(1);
    const option = firstOption(font);
    const full = (await theme.boundingBox())!;
    const box = (await option.boundingBox())!;
    expect(box.y, "the font's option should be below the theme").toBeGreaterThan(full.y + full.height);

    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    // Long enough for the page to draw what the press's focus changed.
    await page.waitForTimeout(100);
    await page.mouse.up();

    await expect(whilePickAnswered(font)).toHaveCount(1);
    await expect(option).toHaveText(/serif \(suggested\) ✓$/);
    await expect(buttons(theme)).toHaveCount(0);
    const moved = (await option.boundingBox())!;
    expect(box.y - moved.y, "the theme's fold should have moved the font's option off the pressed point").toBeGreaterThan(
      box.height,
    );
  });

  const size = thread(page, "Which size?");
  const note = thread(page, "Which note?");

  await test.step("a park lands while you press, and your press still answers", async () => {
    await ask(
      "s5",
      "/work/later",
      "guide-3",
      ["Which size?", "Which note? See /work/later/notes.md"].map((question) => ({
        question,
        options: ["small", "large"],
        why: "It is the simplest.\n\nIt needs no new file.\n\nIt reads well on paper.",
      })),
    );
    await expect(options(note)).toHaveCount(2);
    let deliver = () => {};
    const delayed = new Promise<void>((done) => (deliver = done));
    await page.route("**/api/threads/c6/park", async (route) => {
      await delayed;
      await route.continue();
    });
    const sent = page.waitForRequest("**/api/threads/c6/park");
    await park(size);
    await sent;
    await expect(whileOn(note)).toHaveCount(1);
    await expect(whileParked(size)).toHaveCount(1);
    await expect(buttons(size)).toHaveCount(0);
    const line = notSentLine(size);
    await expect(line).toBeVisible();
    const option = firstOption(note);
    const box = (await option.boundingBox())!;

    // Near the option's foot, so that any move up takes it off the pointer.
    await page.mouse.move(box.x + box.width / 2, box.y + box.height - 2);
    await page.mouse.down();
    deliver();
    await expect(syncLine(page)).toHaveCount(0);
    await expect(line).toBeVisible();
    await page.mouse.up();

    await expect(whilePickAnswered(note)).toHaveCount(1);
    await expect(line).toHaveCount(0);
    const moved = (await option.boundingBox())!;
    expect(box.y - moved.y, "the size's line going should have moved the note's option off the pressed point").toBeGreaterThan(2);
  });

  await test.step("your press ends in a drag, and the thread folds at your next mouse move", async () => {
    await questionLine(size).click();
    await expect(options(size)).toHaveCount(2);
    const link = (await fileLink(note).boundingBox())!;

    await page.mouse.move(link.x + link.width / 2, link.y + link.height / 2);
    await page.mouse.down();
    await page.mouse.move(600, 1900, { steps: 5 });
    await page.mouse.up();
    await expect(whileOn(note)).toHaveCount(1);
    await expect(options(size), "the drag should have left the size held").toHaveCount(2);
    await page.mouse.move(620, 1900);

    await expect(buttons(size)).toHaveCount(0);
  });

  const paper = thread(page, "Which paper?");
  const ink = thread(page, "Which ink?");

  await test.step("you click below an answered thread, and your click still answers", async () => {
    await ask(
      "s6",
      "/work/notes",
      "guide-4",
      ["Which paper?", "Which ink?"].map((question) => ({ question, options: ["plain", "lined"] })),
    );
    // Tall enough for every thread above, so that nothing scrolls.
    await page.setViewportSize({ width: 1280, height: 4000 });
    await firstOption(paper).click();
    await expect(whilePickAnswered(paper)).toHaveCount(1);
    await expect(whileOn(ink)).toHaveCount(1);
    // The page blurs the clicked button a frame later; focus it again after that.
    await expect(firstOption(paper)).not.toBeFocused();
    await firstOption(paper).focus();
    await expect(whileOn(paper)).toHaveCount(1);
    await expect(parkButton(paper)).toBeVisible();
    // Its "not sent" line going would move the ink under the pointer.
    await expect(notSentLine(paper)).toHaveCount(0);
    const option = firstOption(ink);
    const full = (await paper.boundingBox())!;
    const box = (await option.boundingBox())!;
    expect(box.y, "the ink's option should be below the paper").toBeGreaterThan(full.y + full.height);

    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    // Long enough for the page to draw what the press's focus changed.
    await page.waitForTimeout(100);
    await page.mouse.up();

    await expect(whilePickAnswered(ink)).toHaveCount(1);
    await expect(option).toHaveText(/plain \(suggested\) ✓$/);
    await expect(parkButton(paper)).toHaveCount(0);
    await expect(fields(paper)).toHaveCount(0);
    await expect(options(paper)).toHaveCount(2);
    const moved = (await option.boundingBox())!;
    expect(box.y - moved.y, "the paper's controls going should have moved the ink's option off the pressed point")
      .toBeGreaterThan(box.height / 2);
  });

  await test.step("you click a detail of an answered thread without controls, and it opens at once", async () => {
    await ask(
      "s7",
      "/work/themes",
      "guide-5",
      ["Which theme?", "Which font?"].map((question) => ({
        question,
        options: ["serif", "sans"],
        details: [{ title: "Today", body: "We use serif." }],
      })),
    );
    const answered = threadIn(stack(page, "s7"), "Which theme?");
    await firstOption(answered).click();
    await expect(whilePickAnswered(answered)).toHaveCount(1);
    await expect(whileOn(threadIn(stack(page, "s7"), "Which font?"))).toHaveCount(1);
    await expect(parkButton(answered)).toHaveCount(0);
    const summary = detailToggle(answered);
    const box = (await summary.boundingBox())!;

    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.waitForTimeout(100);
    await page.mouse.up();

    await expect(detail(answered)).toHaveAttribute("open", "");
    await expect(summary).toBeFocused();
    await expect(whileOn(answered)).toHaveCount(1);
    await expect(parkButton(answered)).toBeVisible();
  });
});
