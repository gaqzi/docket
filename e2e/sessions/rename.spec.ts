// The browser test of "Rename" on a session's stack and on its line on the Work
// tab. It alone proves a rename end to end: that the press puts a box in the
// name's place with the name selected and the cursor in it, that Enter shows the
// new name on both tabs, that a claim gives it until the session says it ran it,
// that a rename whose reply is lost reaches the real server again and is logged
// once, that a refused one shows why, that an unsent one is still there after a
// reload, and the button and box at phone widths, on the stack and the Work line.
//
// The box's keys, limits and Save, a press from a Work line, the marks' states,
// where the name shows and the kept rename are elm-test (web/tests); the
// refusals, the log, which name wins, a hand-off and a restart are go test
// (internal/server, internal/board); how a session runs a rename is mod-test
// (mod/hooks/rename.test.tsx).

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";

let server: Server;
let shop: string;

// The session file of s1, running and idle in /w/shop, as Claude calls it.
const claudeCallsIt = (name: string) =>
  writeFileSync(
    join(server.sessions, `${process.pid}.json`),
    JSON.stringify({ pid: process.pid, sessionId: "s1", name, cwd: shop, status: "idle" }),
  );

// Running session s1 "dk-f7192d9d", which docket has heard from, with one open
// thread.
test.beforeEach(async ({ request }) => {
  server = await startServer();
  shop = join(server.dir, "w", "shop");
  claudeCallsIt("dk-f7192d9d");
  const heard = await request.post(`${server.url}/api/sessions/s1/state`, {
    data: { status: "idle", project: shop },
  });
  expect(heard.status(), "POST /api/sessions/s1/state should succeed").toBe(200);
  const asked = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: shop,
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(asked.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
});

// What a session that renames gets for a claim; ran is the change id of the
// rename it says it has run.
async function claim(request: APIRequestContext, ran?: string) {
  const reply = await request.post(`${server.url}/api/sessions/s1/claim`, {
    data: { on: true, renames: true, renamed: ran },
  });
  return {
    status: reply.status(),
    body: reply.status() === 204 ? null : await reply.json(),
  };
}

const given = (change: string, name: string) => ({
  status: 200,
  body: { kind: "rename", change, name },
});

const nothing = { status: 204, body: null };

const renamedInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "session.renamed")
    .map((line) => line.data.name);

const stackOf = (page: Page) => page.locator("#stack-s1");

// s1's is the only line.
const lineOf = (page: Page) => page.locator('#work [data-piece="work-session"]');

const tab = (page: Page, name: RegExp) =>
  page.locator('[data-piece="tabs"]').getByRole("link", { name });

const renameButton = (page: Page, name: string) =>
  page.getByRole("button", { name: `Rename ${name}`, exact: true });

const nameBox = (page: Page, name: string) =>
  page.getByRole("textbox", { name: `New name for ${name}`, exact: true });

// That part is drawn from left to right inside place.
async function expectWithin(part: Locator, place: Locator, what: string) {
  await expect(part, `${what} should show`).toBeVisible();
  const outer = (await place.boundingBox())!;
  const inner = (await part.boundingBox())!;
  expect(inner.x, `${what} should start inside its place`).toBeGreaterThanOrEqual(outer.x - 0.5);
  expect(inner.x + inner.width, `${what} should end inside its place`).toBeLessThanOrEqual(
    outer.x + outer.width + 0.5,
  );
}

async function expectNoSidewaysScroll(page: Page) {
  const w = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(w.scroll, "the page should not scroll sideways").toBe(w.client);
}

// That the Rename button and the box it opens are whole inside place, on a phone.
async function expectRenameFits(page: Page, place: Locator, where: string) {
  const button = place.locator('[data-part="rename-button"]');
  const box = place.locator('[data-part="rename-box"]');
  const field = box.locator("input");

  await button.scrollIntoViewIfNeeded();
  await expect(button, `the button ${where}`).toBeInViewport({ ratio: 1 });
  await expectWithin(button, place, `the button ${where}`);
  expect((await button.boundingBox())!.height, `the button's height ${where}`).toBeGreaterThanOrEqual(32);
  await expectNoSidewaysScroll(page);

  await button.tap();

  await expectWithin(box, place, `the box ${where}`);
  await expectWithin(field, box, `the box's field ${where}`);
  await expectWithin(box.locator('[data-part="save"]'), box, `Save ${where}`);
  await expectWithin(box.locator('[data-part="cancel"]'), box, `Cancel ${where}`);
  expect(
    await field.evaluate((el) => parseFloat(getComputedStyle(el).fontSize)),
    `the field's font size ${where}`,
  ).toBeGreaterThanOrEqual(16);
  await expectNoSidewaysScroll(page);

  await box.locator('[data-part="cancel"]').tap();
  await expect(box).toHaveCount(0);
}

test("a session renamed on the page is shown and claimed under its new name", { tag: "@long" }, async ({
  page,
  request,
  browser,
}) => {
  await page.goto(`${server.url}/`);
  const stackName = stackOf(page).locator('[data-part="session"]');
  const lineName = lineOf(page).locator('[data-part="label"]');
  const box = page.locator('[data-part="rename-box"]');
  const unsent = page.locator('[data-part="unsent"]');

  // The change id of the rename the page sends next.
  const sentChange = async () =>
    (await page.waitForRequest("**/api/sessions/s1/name")).headers()["docket-change"];

  await test.step("Rename on the stack opens a box with the name selected, and Enter renames on both tabs", async () => {
    const button = renameButton(page, "dk-f7192d9d");
    await expect(button, "the stack should have the Rename button").toHaveText("Rename");

    await button.click();

    const field = nameBox(page, "dk-f7192d9d");
    await expect(field).toHaveValue("dk-f7192d9d");
    await expect(field).toBeFocused();
    await page.keyboard.type("Beads order");
    await expect(field, "typing should replace the selected name").toHaveValue("Beads order");

    const sent = sentChange();
    await page.keyboard.press("Enter");

    await expect(box).toHaveCount(0);
    await expect(stackName).toHaveText("Beads order");
    const change = await sent;
    await expect(unsent).toHaveCount(0);
    await tab(page, /^Work/).click();
    await expect(lineName).toHaveText("Beads order");

    expect(await claim(request), "the first claim").toEqual(given(change, "Beads order"));
    claudeCallsIt("Beads order");
    expect(await claim(request, change), "the claim that says it ran it").toEqual(nothing);
    expect(await claim(request), "the claim after it").toEqual(nothing);
  });

  await test.step("a rename whose reply is lost is sent again, logged once and not shown as not sent", async () => {
    await tab(page, /^Threads/).click();
    const changes: string[] = [];
    let release = () => {};
    const released = new Promise<void>((resolve) => (release = resolve));
    await page.context().route("**/api/sessions/s1/name", async (route) => {
      changes.push(route.request().headers()["docket-change"]);
      if (changes.length === 1) {
        await route.fetch();
        await route.abort();
        return;
      }
      await released;
      await route.continue();
    });

    await renameButton(page, "Beads order").click();
    await nameBox(page, "Beads order").fill("Nightly run");
    await page.keyboard.press("Enter");

    // The page waits up to 10 s between two attempts.
    await expect
      .poll(() => changes.length, { message: "the rename should be sent again", timeout: 30_000 })
      .toBe(2);
    const resent = page.waitForResponse("**/api/sessions/s1/name");
    release();
    await resent;

    await expect(stackName).toHaveText("Nightly run");
    await expect(unsent).toHaveCount(0);
    expect(new Set(changes).size, "both attempts should carry the same change id").toBe(1);
    expect(renamedInLog(), "one session.renamed line for each rename").toEqual([
      "Beads order",
      "Nightly run",
    ]);
    await page.context().unroute("**/api/sessions/s1/name");
  });

  await test.step("a refused rename shows the old name, why, and what was typed", async () => {
    // Sent for a session docket does not know, so that the real server refuses it.
    await page.context().route("**/api/sessions/s1/name", (route) =>
      route.continue({ url: `${server.url}/api/sessions/nope/name` }),
    );

    await renameButton(page, "Nightly run").click();
    await nameBox(page, "Nightly run").fill("Triage");
    await page.keyboard.press("Enter");

    await expect(stackOf(page)).toContainText("Not renamed: unknown session nope");
    await expect(stackOf(page)).toContainText("Triage");
    await expect(stackName).toHaveText("Nightly run");
    await page.context().unroute("**/api/sessions/s1/name");
  });

  await test.step("a reload before the rename is sent keeps it, marked as not sent", async () => {
    await page.context().route("**/api/sessions/s1/name", (route) => route.abort());
    await renameButton(page, "Nightly run").click();
    await nameBox(page, "Nightly run").fill("Release work");
    await page.keyboard.press("Enter");
    await expect(unsent).toHaveText("Not sent yet");

    await page.reload();

    await expect(stackName).toHaveText("Release work");
    await expect(unsent).toHaveText("Not sent yet");
  });

  await test.step("on a phone the button and box are whole at 390 and 360 pixels", async () => {
    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
      hasTouch: true,
      isMobile: true,
    });
    const phone = await context.newPage();

    // The longest name there is, in one word.
    const long = "x".repeat(100);
    const posted = await request.post(`${server.url}/api/sessions/s1/name`, {
      headers: { "Docket-Page": "setup", "Docket-Change": "setup:1" },
      data: { name: long },
    });
    expect(posted.status(), "POST /api/sessions/s1/name should succeed").toBe(200);

    for (const width of [390, 360]) {
      await phone.setViewportSize({ width, height: 844 });

      await phone.goto(`${server.url}/`);
      await expect(stackOf(phone).locator('[data-part="session"]')).toHaveText(long);
      await expectRenameFits(phone, stackOf(phone), `on the stack at ${width}`);

      await phone.goto(`${server.url}/work`);
      await expect(lineOf(phone).locator('[data-part="label"]')).toHaveText(long);
      await expectRenameFits(phone, lineOf(phone), `on the Work line at ${width}`);
    }
    await context.close();
  });
});
