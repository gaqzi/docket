// That your press on the scheduler's switch reaches docket, on and off, and
// the number of slots you set, that the page shows each before docket has it,
// and why docket did not apply a number.
// The cases: the Elm and Go tests of backlog.

import { test, expect } from "@playwright/test";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { holdRequest } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { rexStandIn } from "../helpers/rex";
import { schedulerState, schedulerUnsent, slotsField, slotsRefused, slotsUnsent, startButton, stopButton } from "./you";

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

test("you set the number of slots", async ({ page }) => {
  await page.goto(`${server.url}/backlog`);
  // The number each scheduler.slots line in docket's log set.
  const set = () => linesInLog(server, "scheduler.slots").map((line) => line.data.slots);

  await test.step("you set it, and see it before docket has it", async () => {
    const letThrough = await holdRequest(page, "**/api/scheduler/slots");

    // 0 is in range on any machine, and is never what holds before a number is set.
    await slotsField(page).fill("0");
    await slotsField(page).press("Enter");

    await expect(slotsUnsent(page)).toHaveText("Not sent yet");
    await expect(slotsField(page)).toHaveValue("0");
    expect(set(), "docket should not have the number yet").toEqual([]);

    await letThrough();

    await expect(slotsUnsent(page)).toHaveCount(0);
    expect(set()).toEqual([0]);
  });

  await test.step("it is there after a reload", async () => {
    await page.reload();

    await expect(slotsField(page)).toHaveValue("0");
  });

  await test.step("docket refuses a number, and you see why and what holds", async () => {
    // Docket here sees this machine's own cores, so the test answers as a docket
    // restarted on fewer would: on the context, as the page's service worker sends
    // its requests.
    await page.context().route("**/api/scheduler/slots", (route) =>
      route.fulfill({ status: 400, json: { error: "a whole number from 0 to 8" } }),
    );

    await slotsField(page).fill("1");
    await slotsField(page).press("Enter");

    await expect(slotsRefused(page)).toHaveText("Not applied: a whole number from 0 to 8. 0 holds.");
    await expect(slotsField(page)).toHaveValue("1");
  });
});
