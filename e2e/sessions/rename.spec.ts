// That you rename a session on its stack: the stack and its Work line show the
// new name and the session takes it, and one refused or not sent yet stays in
// your sight. The button and box are whole on a phone, on both.
// The cases: the Elm and Go tests of sessions.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import { join } from "node:path";
import { outOfReach } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { box as edges, fontSize, pressSection, sidewaysBy } from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { sessionName, stack } from "../threads/you";
import { boxCancel, projectsInWork, sessionNames, sessionsIn } from "../work/you";
import { notSent, renameBox, renameButtonIn, renameField, renameSave } from "./you";

let server: Server;
let shop: string;

// The session file of s1, running and idle in /w/shop, as Claude calls it.
const claudeCallsIt = (name: string) =>
  writeSessionFile(server.sessions, { pid: process.pid, sessionId: "s1", name, cwd: shop, status: "idle" });

// Running session s1 "dk-f7192d9d", which docket has heard from, with one open
// thread.
test.beforeEach(async () => {
  server = await startServer();
  shop = join(server.dir, "w", "shop");
  claudeCallsIt("dk-f7192d9d");
  const s1 = session(server.url, "s1", shop);
  await s1.goesIdle();
  await s1.asks([{ question: "Which port?", options: ["yes", "no"], why: "It is the simplest." }]);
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

const renamedInLog = () => linesInLog(server, "session.renamed").map((line) => line.data.name);

// s1's is the only line on Work.
const lineOf = (page: Page) => sessionsIn(projectsInWork(page));

const renameButton = (page: Page, name: string) =>
  page.getByRole("button", { name: `Rename ${name}`, exact: true });

const nameBox = (page: Page, name: string) =>
  page.getByRole("textbox", { name: `New name for ${name}`, exact: true });

// That part is drawn from left to right inside place.
async function expectWithin(part: Locator, place: Locator, what: string) {
  await expect(part, `${what} should show`).toBeVisible();
  const outer = await edges(place);
  const inner = await edges(part);
  expect(inner.left, `${what} should start inside its place`).toBeGreaterThanOrEqual(outer.left - 0.5);
  expect(inner.right, `${what} should end inside its place`).toBeLessThanOrEqual(outer.right + 0.5);
}

async function expectNoSidewaysScroll(page: Page) {
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);
}

// That the Rename button and the box it opens are whole inside place, on a phone.
async function expectRenameFits(page: Page, place: Locator, where: string) {
  const button = renameButtonIn(place);
  const box = renameBox(place);
  const field = renameField(box);

  await button.scrollIntoViewIfNeeded();
  await expect(button, `the button ${where}`).toBeInViewport({ ratio: 1 });
  await expectWithin(button, place, `the button ${where}`);
  expect((await button.boundingBox())!.height, `the button's height ${where}`).toBeGreaterThanOrEqual(32);
  await expectNoSidewaysScroll(page);

  await button.tap();

  await expectWithin(box, place, `the box ${where}`);
  await expectWithin(field, box, `the box's field ${where}`);
  await expectWithin(renameSave(box), box, `Save ${where}`);
  await expectWithin(boxCancel(box), box, `Cancel ${where}`);
  expect(await fontSize(field), `the field's font size ${where}`).toBeGreaterThanOrEqual(16);
  await expectNoSidewaysScroll(page);

  await boxCancel(box).tap();
  await expect(box).toHaveCount(0);
}

test("you rename a session, and it takes the name", async ({
  page,
  request,
  browser,
}) => {
  await page.goto(`${server.url}/`);
  const s1 = stack(page, "s1");
  const stackName = sessionName(s1);
  const lineName = sessionNames(projectsInWork(page));
  const box = renameBox(page);
  const unsent = notSent(page);

  // The change id of the rename the page sends next.
  const sentChange = async () =>
    (await page.waitForRequest("**/api/sessions/s1/name")).headers()["docket-change"];

  await test.step("you press Rename, type over the name and press Enter, see it on Threads and Work, and the session takes it", async () => {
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
    await pressSection(page, "/work");
    await expect(lineName).toHaveText("Beads order");

    expect(renamedInLog(), "one session.renamed line").toEqual(["Beads order"]);
    expect(await claim(request), "the first claim").toEqual(given(change, "Beads order"));
    claudeCallsIt("Beads order");
    expect(await claim(request, change), "the claim that says it ran it").toEqual(nothing);
    expect(await claim(request), "the claim after it").toEqual(nothing);
  });

  await test.step("you rename it and docket refuses, and you see the old name, why, and what you typed", async () => {
    await pressSection(page, "/");
    // Sent for a session docket does not know, so that the real server refuses it.
    await page.context().route("**/api/sessions/s1/name", (route) =>
      route.continue({ url: `${server.url}/api/sessions/nope/name` }),
    );

    await renameButton(page, "Beads order").click();
    await nameBox(page, "Beads order").fill("Triage");
    await page.keyboard.press("Enter");

    await expect(s1).toContainText("Not renamed: unknown session nope");
    await expect(s1).toContainText("Triage");
    await expect(stackName).toHaveText("Beads order");
    await page.context().unroute("**/api/sessions/s1/name");
  });

  await test.step("you reload before it is sent, and it is still there, marked as not sent", async () => {
    await outOfReach(page, "**/api/sessions/s1/name");
    await renameButton(page, "Beads order").click();
    await nameBox(page, "Beads order").fill("Release work");
    await page.keyboard.press("Enter");
    await expect(unsent).toHaveText("Not sent yet");

    await page.reload();

    await expect(stackName).toHaveText("Release work");
    await expect(unsent).toHaveText("Not sent yet");
  });

  await test.step("on a phone you see the button and box whole at 390 and 360 pixels", async () => {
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
      await expect(sessionName(stack(phone, "s1"))).toHaveText(long);
      await expectRenameFits(phone, stack(phone, "s1"), `on the stack at ${width}`);

      await phone.goto(`${server.url}/work`);
      await expect(sessionNames(projectsInWork(phone))).toHaveText(long);
      await expectRenameFits(phone, lineOf(phone), `on the Work line at ${width}`);
    }
    await context.close();
  });
});
