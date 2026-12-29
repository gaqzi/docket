// That docket restarted with other page files offers you the newer version, clear
// of Send and of your typing, and that Reload loads it and keeps your unsent pick.
// The cases: the Elm and Go tests of page.

import { test, expect, type Page } from "@playwright/test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { outOfReach } from "../helpers/connection";
import { buildRestyled, restartServer, Server, startServer } from "../helpers/docket";
import { bar, barBottom, frames, newerLine, syncLine } from "../helpers/screen";
import { session } from "../helpers/session";
import { keptChanges } from "../state/you";
import { allThreads, fields, notSentLine, pick, sendButtons, thread, whileOn, whilePickAnswered } from "../threads/you";

const offer = "A newer version is ready. Reload (text you have typed but not sent is lost)";

let dir: string;
let server: Server | undefined;

test.beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "docket-newer-"));
});

test.afterEach(() => {
  server?.stop();
  rmSync(dir, { recursive: true, force: true });
});

// The offer lies over the window's whole width at its bottom edge, wherever the
// page is scrolled to.
async function expectOfferOnBottomEdge(page: Page, width: number, height: number) {
  const box = (await newerLine(page).boundingBox())!;
  expect(
    { left: Math.round(box.x), right: Math.round(box.x + box.width), bottom: Math.round(box.y + box.height) },
    `the offer of a newer version should span a ${width}px window at its bottom edge`,
  ).toEqual({ left: 0, right: width, bottom: height });
}

// At the top of the page and at its end, at this window size: Reload is off every
// Send button, the line at the window's bottom sits above the offer and the
// page's end above that line, and the offer and the line stay below the bar
// fixed at the top.
async function expectOfferClearOfThePage(page: Page, width: number, height: number) {
  await page.setViewportSize({ width, height });
  await page.evaluate(() => window.scrollTo(0, 0));
  // Long enough for the page to draw.
  await frames(page, 10);
  await expectOfferOnBottomEdge(page, width, height);
  const offered = newerLine(page);
  const sends = sendButtons(page);
  await expect(sends).toHaveCount(2);
  const reload = (await offered.getByRole("button", { name: "Reload", exact: true }).boundingBox())!;
  const sendBoxes = await Promise.all((await sends.all()).map(async (send) => (await send.boundingBox())!));
  expect(
    sendBoxes.filter((send) => send.x < reload.x + reload.width && reload.x < send.x + send.width),
    `Reload, at x ${reload.x} to ${reload.x + reload.width}, should share no horizontal span with a Send button`,
  ).toEqual([]);
  const line = (await syncLine(page).boundingBox())!;
  await expect(syncLine(page).getByRole("button", { name: "Reload", exact: true })).toBeVisible();
  const under = await barBottom(page);
  expect(line.y, "the line at the window's bottom should be below the top bar").toBeGreaterThanOrEqual(under);
  expect((await offered.boundingBox())!.y, "the offer of a newer version should be below the top bar")
    .toBeGreaterThanOrEqual(under);
  expect(line.y + line.height, "the line at the window's bottom should sit above the offer").toBeLessThanOrEqual(
    (await offered.boundingBox())!.y,
  );

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  // Long enough for the page to draw at its end.
  await frames(page, 10);
  expect(await page.evaluate(() => window.scrollY), "the page should have scrolled").toBeGreaterThan(0);
  await expectOfferOnBottomEdge(page, width, height);
  const lowest = await allThreads(page)
    .or(sends)
    .evaluateAll((all) => Math.max(...all.map((el) => el.getBoundingClientRect().bottom)));
  expect(lowest, "at the page's end every thread and Send button should be above the line at the window's bottom")
    .toBeLessThanOrEqual((await syncLine(page).boundingBox())!.y);
}

test("you reload into a newer version, and keep what was not sent", async ({ page, request }) => {
  // Stands for the newer version: a docket with one more style rule has other
  // page files, so the open page is of an older build, and the rule shows
  // whether the newer files were loaded.
  const restyled = await buildRestyled(dir);
  const log = join(dir, "log.jsonl");
  server = await startServer([], log);
  const { url } = server;
  const ask = (question: string) => ({ question, options: ["8080", "9090"], why: "It is the simplest." });
  // The last three threads make the page long enough for a move to scroll it.
  const [portId] = await session(url, "s1", "/work/shop").asks(
    ["Which port?", "Which host?", "Which path?", "Which mode?"].map(ask),
  );
  // A second project, which stands beside the first on a wide window.
  await session(url, "s2", "/work/other").asks([ask("Which user?")], { source: "story-2" });
  // The pick cannot be sent, so only the page holds it.
  await outOfReach(page, `**/api/threads/${portId}/answer`);
  await page.goto(`${url}/`);
  const port = thread(page, "Which port?");
  const unsent = notSentLine(port);
  const heading = bar(page).getByRole("heading", { level: 1 });
  const offered = newerLine(page);
  const reload = offered.getByRole("button", { name: "Reload", exact: true });
  await pick(port, "8080 (suggested)");
  await expect(unsent).toHaveText("Not sent yet");
  // The mark is drawn before the pick is stored.
  await expect
    .poll(async () => JSON.stringify(await keptChanges(page)), {
      message: "the pick should be stored before the restart",
    })
    .toContain(`"${portId}"`);
  await expect(heading).not.toHaveCSS("letter-spacing", "7px");
  // Gone after any load of the page.
  await page.evaluate(() => Object.assign(window, { sameLoad: true }));
  const sameLoad = () => page.evaluate(() => "sameLoad" in window);
  // You are typing in another thread, the cursor before the last character.
  const field = fields(thread(page, "Which host?"));
  await field.click();
  await page.keyboard.type("8081");
  await page.keyboard.press("ArrowLeft");
  // Holds the element itself, to tell it from a redrawn one, and counts blurs,
  // which a later refocus would hide.
  const typedIn = await field.evaluateHandle((el: HTMLTextAreaElement) => {
    const held = { el, blurs: 0 };
    el.addEventListener("blur", () => held.blurs++);
    return held;
  });

  await test.step("you are offered a newer version, not given it, and your typing is left alone", async () => {
    // The real docket stops and the newer one takes its address and its log, so
    // the open page learns of the newer build as it would from any restart.
    server.stop();
    await expect
      .poll(
        () =>
          fetch(`${url}/app.js`).then(
            () => "up",
            () => "down",
          ),
        { message: "the first server should free its port" },
      )
      .toBe("down");
    server = await restartServer(url, [], log, restyled);
    expect(await (await request.get(`${url}/style.css`)).text(), "the overlay should reach go:embed").toContain(
      "letter-spacing: 7px",
    );

    await expect(offered).toHaveText(offer, { useInnerText: true });
    await expect(offered.getByRole("button")).toHaveText(["Reload"]);
    expect(await sameLoad(), "nothing reloads by itself").toBe(true);
    await expect(heading).not.toHaveCSS("letter-spacing", "7px");

    // Long enough for the page to draw.
    await frames(page, 10);
    expect(
      await field.evaluate(
        (now, { el, blurs }) => ({
          sameElement: now === el,
          focused: document.activeElement === el,
          blurs,
          value: el.value,
          cursor: [el.selectionStart, el.selectionEnd],
        }),
        typedIn,
      ),
      "the offer should leave the field you type in as it was",
    ).toEqual({ sameElement: true, focused: true, blurs: 0, value: "8081", cursor: [3, 3] });
  });

  await test.step("on a wide window with two projects the offer holds the bottom edge, clear of Send", async () => {
    await expectOfferClearOfThePage(page, 1280, 600);
  });

  await test.step("on a phone the offer holds the bottom edge, clear of Send", async () => {
    await expectOfferClearOfThePage(page, 390, 600);
  });

  await test.step("you move by key to a thread, and it ends above the line at the window's bottom", async () => {
    // Still a phone, with the thread the key moves to below the fold.
    await page.evaluate(() => window.scrollTo(0, 0));
    const next = thread(page, "Which path?");
    const bottomOfNext = async () => {
      const box = (await next.boundingBox())!;
      return box.y + box.height;
    };
    const lineTop = async () => (await syncLine(page).boundingBox())!.y;
    expect(await bottomOfNext(), "the move should have to scroll").toBeGreaterThan(600);

    // Out of the field, which would take the key as text.
    await page.keyboard.press("Escape");
    await expect(field).not.toBeFocused();

    await page.keyboard.press("j");

    await expect(whileOn(next)).toHaveCount(1);
    // Long enough for the page to make the scroll the move asks for.
    await frames(page, 10);
    expect(await bottomOfNext(), "the thread moved to by key should end above the line at the window's bottom")
      .toBeLessThanOrEqual(await lineTop());
    expect((await next.boundingBox())!.y, "it should start below the top bar").toBeGreaterThanOrEqual(
      await barBottom(page),
    );
  });

  await test.step("you press Reload, get the newer version, and your pick is still not sent", async () => {
    await reload.click();

    await expect(heading).toHaveCSS("letter-spacing", "7px");
    expect(await sameLoad(), "the page should have loaded anew").toBe(false);
    await expect(whilePickAnswered(port)).toHaveCount(1);
    await expect(unsent).toHaveText("Not sent yet");
    await expect(offered).toHaveCount(0);
  });
});
