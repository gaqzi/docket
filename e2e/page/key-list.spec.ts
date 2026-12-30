// That you open the key list with ?, close it with ? or Escape and stay on your
// thread, and that it opens below the bar with its last key within your reach.
// The cases: the Elm and Go tests of page.

import { test, expect, Page } from "@playwright/test";
import { outOfReach } from "../helpers/connection";
import { Server, startServer } from "../helpers/docket";
import { barBottom, keyList, syncLine } from "../helpers/screen";
import { session } from "../helpers/session";
import { pick, thread, whileOn } from "../threads/you";
import { keyRows, keysHint } from "./you";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async () => {
  server = await startServer();
  servers.push(server);
  await session(server.url, "s1", "/work/shop").asks([
    { question: "Which port?", options: ["8080", "9090"], why: "It is the simplest." },
  ]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const portThread = (page: Page) => thread(page, "Which port?");

async function openOnThread(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(portThread(page)).toBeVisible();
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(portThread(page))).toHaveCount(1);
}

test("you open the key list, and close it", async ({ page }) => {
  await openOnThread(page);
  const list = keyList(page);
  await expect(keysHint(page)).toBeVisible();
  await expect(list).toHaveCount(0);

  await page.keyboard.press("?");

  await expect(list).toBeVisible();
  const bottom = await barBottom(page);
  expect((await list.boundingBox())!.y, "the list should open below the bar").toBeGreaterThanOrEqual(bottom);

  await page.keyboard.press("?");

  await expect(list).toHaveCount(0);

  await test.step("you press Escape, and it closes with you still on the thread", async () => {
    await page.keyboard.press("?");
    await expect(list).toBeVisible();

    await page.keyboard.press("Escape");

    await expect(list).toHaveCount(0);
    await expect(whileOn(portThread(page))).toHaveCount(1);
  });

  await test.step("you see that its Close button does not look like Close tab", async () => {
    await page.keyboard.press("?");
    await expect(list).toBeVisible();

    // A started session's "Close tab" marks its button the same way, and its
    // style must stay off this one.
    const look = await list.getByRole("button", { name: "Close" }).evaluate((el) => {
      const { display, marginTop, minHeight } = getComputedStyle(el);
      return { display, marginTop, minHeight };
    });

    expect(look).toEqual({ display: "inline-block", marginTop: "0px", minHeight: "0px" });
    await page.keyboard.press("?");
    await expect(list).toHaveCount(0);
  });

  await test.step("in a window 560 px high you scroll to its last key, clear of the line at the bottom", async () => {
    await page.setViewportSize({ width: 1280, height: 560 });
    await outOfReach(page, "**/api/threads/c1/answer");
    await pick(portThread(page), "8080 (suggested)");
    const sync = syncLine(page);
    await expect(sync).toBeVisible();
    await page.keyboard.press("?");
    await expect(list).toBeVisible();

    await list.evaluate((el) => (el.scrollTop = el.scrollHeight));

    const last = (await keyRows(page).last().boundingBox())!;
    const line = (await sync.boundingBox())!;
    expect(last.y + last.height, "the last row should end above the sync line").toBeLessThanOrEqual(line.y);
  });
});
