// That you go from day to day on Trends, with the day kept in the address
// across Back and a reload, and that an address of a day there is not says so.
// The cases: the Elm tests of trends, and the Go tests of trend.

import { test, expect, Page } from "@playwright/test";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { pressSection } from "../helpers/screen";
import { dayButton, shownDay, storyDot, trendsSection } from "./you";

let server: Server;
let tmp: string;

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// A log line as a cost look leaves it, of a story closed that long ago.
const storyLine = (seq: number, bead: string, hoursAgo: number) => {
  const closedAt = new Date(Date.now() - hoursAgo * 60 * 60 * 1000).toISOString().replace(/\.\d+Z$/, "Z");
  const cost = {
    project: "/work/alpha", bead, title: `Story ${bead}`, type: "task", closedAt, rule: 2,
    deliveryMinutes: 60, workingMinutes: 43, models: {}, roles: [],
  };
  return `${JSON.stringify({ seq, at: closedAt, session: "", action: "bead.cost", data: cost })}\n`;
};

async function startWithStories() {
  tmp = mkdtempSync(join(tmpdir(), "docket-trends-"));
  const log = join(tmp, "log.jsonl");
  writeFileSync(log, storyLine(1, "al-1", 96) + storyLine(2, "al-2", 48));
  server = await startServer([], log);
}

// The day shown starts so, and the address ends so.
async function expectDay(page: Page, named: RegExp, address: RegExp) {
  await expect(shownDay(page)).toHaveText(named);
  await expect(page).toHaveURL(address);
}

test("you go from day to day on Trends", async ({ page }) => {
  await startWithStories();
  await page.goto(server.url);
  await pressSection(page, "/trends");
  await expectDay(page, /^Yesterday, /, /\/trends$/);

  await test.step("the day before is read and put in the address", async () => {
    await dayButton(page, "The day before").click();

    await expectDay(page, /^\d+ \w+$/, /\/trends\?project=alpha&day=\d{4}-\d\d-\d\d$/);
    await expect(storyDot(page, "al-1")).toBeVisible();
  });

  await test.step("Now shows today so far", async () => {
    await dayButton(page, "Now").click();

    await expectDay(page, /^Today so far, /, /\/trends\?project=alpha&day=now$/);
    await expect(storyDot(page, "al-2")).toBeVisible();
  });

  await test.step("Back shows the day before, also after a reload", async () => {
    await page.goBack();
    await expectDay(page, /^\d+ \w+$/, /&day=\d{4}-\d\d-\d\d$/);

    await page.reload();

    await expectDay(page, /^\d+ \w+$/, /&day=\d{4}-\d\d-\d\d$/);
  });
});

test("Trends says of an address with a day there is not, that there is none", async ({ page }) => {
  await startWithStories();

  await page.goto(`${server.url}/trends?day=soon`);

  await expect(trendsSection(page)).toContainText("There is no such day to show");

  await test.step("and leads to yesterday", async () => {
    await dayButton(page, "Yesterday").click();

    await expectDay(page, /^Yesterday, /, /\/trends$/);
  });
});
