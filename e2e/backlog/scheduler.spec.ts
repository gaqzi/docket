// That your press on the scheduler's switch reaches docket, on and off, and
// that the page shows it before docket has it.
// The cases: the Elm and Go tests of backlog.

import { test, expect } from "@playwright/test";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { holdRequest } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { rexStandIn } from "../helpers/rex";
import { schedulerState, schedulerUnsent, startButton, stopButton } from "./you";

let tmp: string;
let server: Server;

// The workspace is empty and docket knows no project, so the pass that starting
// the scheduler asks for runs no bd, rex or claude.
test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-scheduler-"));
  const workspace = join(tmp, "workspace");
  mkdirSync(workspace);
  server = await startServer(["-rex", rexStandIn(join(tmp, "rex")), "-workspace", workspace]);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// Whether each switch in docket's log turned the scheduler on.
const switched = () => linesInLog(server, "scheduler.switched").map((line) => line.data.on);

test("you start the scheduler, and stop it", async ({ page }) => {
  await page.goto(`${server.url}/backlog`);
  await expect(schedulerState(page)).toHaveText("Scheduler off");

  await test.step("you start it, and see it on before docket has your press", async () => {
    const letThrough = await holdRequest(page, "**/api/scheduler");

    await startButton(page).click();

    await expect(schedulerState(page)).toHaveText("Scheduler on");
    await expect(stopButton(page)).toBeVisible();
    await expect(schedulerUnsent(page)).toHaveText("Not sent yet");
    expect(switched(), "docket should not have the press yet").toEqual([]);

    await letThrough();

    await expect(schedulerUnsent(page)).toHaveCount(0);
    await expect(schedulerState(page)).toHaveText("Scheduler on");
  });

  await test.step("you stop it, and it is off", async () => {
    await stopButton(page).click();

    await expect(schedulerState(page)).toHaveText("Scheduler off");
    // Gone once docket has the press.
    await expect(schedulerUnsent(page)).toHaveCount(0);
    expect(switched(), "one scheduler.switched line, on, and then one off").toEqual([true, false]);
  });
});
