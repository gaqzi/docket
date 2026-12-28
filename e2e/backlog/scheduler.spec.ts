// The browser test of the scheduler's switch on the Backlog tab. It alone proves
// the wiring from a press on "Start the scheduler", through the page's queue and
// POST /api/scheduler, to the log: that the page shows the scheduler on and
// marks the switch before docket has the press, and that a press whose reply is
// lost is sent again with the same Docket-Change id, logged once, and then
// unmarked.
//
// Stopping the scheduler, a refused press, the switch after a reload, the
// board's say over the page's own and another page's switch are elm-test
// (web/tests); what the server does with a press, keeps over a restart and
// starts in a pass are go tests (internal/server).
//
// The server has a stand-in rex (-rex) and an empty workspace, and knows no
// project, so the pass a switch-on asks for runs no bd, rex or claude.

import { test, expect } from "@playwright/test";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { Server, startServer } from "../helpers/docket";

let tmp: string;
let server: Server;

test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-scheduler-"));
  const workspace = join(tmp, "workspace");
  mkdirSync(workspace);
  const rex = join(tmp, "rex");
  symlinkSync(resolve("internal/server/testdata/rex"), rex);
  server = await startServer(["-rex", rex, "-workspace", workspace]);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// The data of each scheduler.switched line in the server's log.
const switchedInLog = () =>
  readFileSync(server.log, "utf8")
    .split("\n")
    .filter((line) => line !== "")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "scheduler.switched")
    .map((line) => line.data);

test("switching the scheduler on shows at once and lands once over a dropped connection", async ({
  page,
}) => {
  // The Docket-Change id of each attempt to send the press.
  const sent: (string | undefined)[] = [];
  let drop = () => {};
  const dropped = new Promise<void>((done) => (drop = done));
  let deliver = () => {};
  const delivered = new Promise<void>((done) => (deliver = done));
  await page.context().route("**/api/scheduler", async (route) => {
    sent.push(route.request().headers()["docket-change"]);
    if (sent.length === 1) {
      // Held so that the server has not taken it while the switch is read.
      await dropped;
      await route.fetch();
      await route.abort();
      return;
    }
    // Held so that the mark can be read before the resend lands.
    await delivered;
    await route.continue();
  });
  const scheduler = page.locator('[data-piece="scheduler"]');
  const state = scheduler.locator('[data-part="state"]');
  const unsent = scheduler.locator('[data-part="unsent"]');
  const start = scheduler.getByRole("button", { name: "Start the scheduler", exact: true });
  const stop = scheduler.getByRole("button", { name: "Stop the scheduler", exact: true });
  await page.goto(`${server.url}/backlog`);
  await expect(state).toHaveText("Scheduler off");

  await start.click();

  await expect(state).toHaveText("Scheduler on");
  await expect(stop).toBeVisible();
  await expect(unsent).toHaveText("Not sent yet");

  await test.step("a press the server took but whose reply is lost is sent again and applied once", async () => {
    drop();

    await expect.poll(() => sent.length, { message: "the press should be sent again" }).toBe(2);
    await expect(unsent).toHaveText("Not sent yet");

    deliver();

    await expect(unsent).toHaveCount(0);
    await expect(state).toHaveText("Scheduler on");
    await expect(stop).toBeVisible();
    expect(sent, "both attempts should carry one Docket-Change id").toEqual([
      expect.any(String),
      sent[0],
    ]);
    expect(switchedInLog(), "one scheduler.switched line, on").toEqual([
      { change: sent[0], format: expect.any(String), on: true },
    ]);
  });
});
