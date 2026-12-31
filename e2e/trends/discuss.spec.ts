// That you start a session from Trends which is told what Trends shows.
// The cases: the Elm tests of trends and of sessions, and the Go tests of trend.

import { test, expect, Page } from "@playwright/test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { rexCalls, rexStandIn } from "../helpers/rex";
import { pressSection, startForm } from "../helpers/screen";
import { trendsSection, worseStoryLines } from "./you";

let server: Server;
let tmp: string;

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// Opens Trends on a docket whose workspace holds the project shop, with the
// log lines of it. Returns the folder of the stand-in rex, whose record is all
// a test sees of a session: no test runs rex or claude.
async function openTrends(page: Page, lines: (shop: string) => string): Promise<string> {
  tmp = mkdtempSync(join(tmpdir(), "docket-trends-"));
  const workspace = join(tmp, "workspace");
  const shop = join(workspace, "shop");
  mkdirSync(shop, { recursive: true });
  const log = join(tmp, "log.jsonl");
  writeFileSync(log, lines(shop));
  const rexDir = join(tmp, "rex");
  server = await startServer(["-rex", rexStandIn(rexDir), "-workspace", workspace], log);
  await page.goto(server.url);
  await pressSection(page, "/trends");
  return rexDir;
}

test("you discuss what got worse in a new session", async ({ page }) => {
  const rexDir = await openTrends(page, worseStoryLines);

  await trendsSection(page).getByRole("button", { name: "Discuss", exact: true }).click();

  const form = startForm(page);
  await expect(form.getByRole("radio", { name: "shop", exact: true })).toBeChecked();
  await expect(form.getByRole("textbox", { name: "First prompt" })).toHaveValue(/^Docket's Trends says of shop, as of .*: Got worse\./);

  await test.step("the started session is given the prompt", async () => {
    await form.getByRole("radio", { name: "auto", exact: true }).check();
    await form.getByRole("button", { name: "Start", exact: true }).click();

    await expect(form).toHaveCount(0);
    await expect
      .poll(() => rexCalls(rexDir).flat().join("\n"), { message: "rex should have been given the prompt" })
      .toContain("The 10 of the 30 whose agents took most tokens:");
  });
});

test("you discuss one story that stands out", async ({ page }) => {
  await openTrends(page, (shop) => worseStoryLines(shop, 100));

  await trendsSection(page).getByRole("button", { name: "Discuss sh-119", exact: true }).click();

  const form = startForm(page);
  await expect(form.getByRole("radio", { name: "shop", exact: true })).toBeChecked();
  await expect(form.getByRole("textbox", { name: "First prompt" })).toHaveValue(
    /^Docket's Trends says that sh-119 \(Story 119\) in shop stands out, as of /,
  );
});
