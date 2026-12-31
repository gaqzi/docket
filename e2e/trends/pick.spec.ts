// That you pick the project Trends shows, and that the address keeps the pick
// across Back, Forward and a reload. The cases: the Elm tests of trends, and the
// Go tests of trend.

import { test, expect, Page } from "@playwright/test";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { pressSection } from "../helpers/screen";
import { projectPicker, storyDot } from "./you";

let server: Server;
let tmp: string;

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// A log line as a cost look leaves it, of a story closed that long ago, which is
// on a day before today wherever the test runs.
const storyLine = (seq: number, project: string, bead: string, hoursAgo: number) => {
  const closedAt = new Date(Date.now() - hoursAgo * 60 * 60 * 1000).toISOString().replace(/\.\d+Z$/, "Z");
  const cost = {
    project, bead, title: `Story ${bead}`, type: "task", closedAt, rule: 2,
    deliveryMinutes: 60, workingMinutes: 43, models: {}, roles: [],
  };
  return `${JSON.stringify({ seq, at: closedAt, session: "", action: "bead.cost", data: cost })}\n`;
};

// Trends shows the project's story at the address, and the picker says which.
async function expectShown(page: Page, project: string, story: string, address: string) {
  await expect(storyDot(page, story)).toBeVisible();
  await expect(projectPicker(page)).toHaveValue(project);
  await expect(page).toHaveURL(`${server.url}${address}`);
}

test("you pick the project Trends shows", async ({ page }) => {
  tmp = mkdtempSync(join(tmpdir(), "docket-trends-"));
  const log = join(tmp, "log.jsonl");
  writeFileSync(log, storyLine(1, "/work/alpha", "al-1", 72) + storyLine(2, "/work/beta", "be-1", 48));
  server = await startServer([], log);
  await page.goto(server.url);
  await pressSection(page, "/trends");
  await expectShown(page, "beta", "be-1", "/trends");

  await test.step("picking a project shows it and puts it in the address", async () => {
    await projectPicker(page).selectOption("alpha");

    await expectShown(page, "alpha", "al-1", "/trends?project=alpha");
  });

  await test.step("Back shows the one before, and Forward the pick", async () => {
    await page.goBack();
    await expectShown(page, "beta", "be-1", "/trends");

    await page.goForward();
    await expectShown(page, "alpha", "al-1", "/trends?project=alpha");
  });

  await test.step("a reload shows the project of the address", async () => {
    await page.reload();

    await expectShown(page, "alpha", "al-1", "/trends?project=alpha");
  });

  await test.step("the bar's link opens the plain address", async () => {
    await pressSection(page, "/trends");

    await expectShown(page, "beta", "be-1", "/trends");
  });
});
