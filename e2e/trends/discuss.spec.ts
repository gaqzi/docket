// That you start a session from Trends which is told what Trends shows.
// The cases: the Elm tests of trends and of sessions, and the Go tests of trend.

import { test, expect } from "@playwright/test";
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

test("you discuss what got worse in a new session", async ({ page }) => {
  tmp = mkdtempSync(join(tmpdir(), "docket-trends-"));
  const workspace = join(tmp, "workspace");
  const shop = join(workspace, "shop");
  mkdirSync(shop, { recursive: true });
  const log = join(tmp, "log.jsonl");
  writeFileSync(log, worseStoryLines(shop));
  // What the stand-in rex records is all the test sees of the session: no test
  // runs rex or claude.
  const rexDir = join(tmp, "rex");
  server = await startServer(["-rex", rexStandIn(rexDir), "-workspace", workspace], log);
  await page.goto(server.url);
  await pressSection(page, "/trends");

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
