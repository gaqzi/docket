// Browser test of the Work section: one path, the dispatcher's working record
// shows on the page, and a blocked record shows what it waits on. The record's parsing, the other standings and the poll's
// handling of changed units are Go and Elm unit tests, so this stays one path.

import { test, expect } from "@playwright/test";
import { spawnSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "./server";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
});

test("a dispatcher's working record shows in the Work section", async ({
  page,
}) => {
  const cwd = join(server.dir, "p", "docket");
  writeFileSync(
    join(server.sessions, `${process.pid}.json`),
    JSON.stringify({ pid: process.pid, sessionId: "s", cwd }),
  );
  const records = join(
    cwd,
    ".claude/worktrees/dk-9-x/.dispatch/dk-9-x/work-status",
  );
  mkdirSync(records, { recursive: true });
  writeFileSync(
    join(records, "dk-9"),
    [
      "version: 1",
      "unit: dk-9",
      "title: Style guide",
      "project: /p/docket",
      "standing: working",
      "step: review round 2",
      "session: s",
      `session pid: ${process.pid}`,
      "",
    ].join("\n"),
  );

  await page.goto(`${server.url}/`);

  const work = page.locator("#work");
  await expect(work.getByRole("heading", { level: 2, name: "Work" })).toBeVisible();
  await expect(work).toContainText("dk-9");
  await expect(work).toContainText("docket");
  await expect(work).toContainText("working");
  await expect(work).toContainText("Style guide");
  await expect(work).toContainText("review round 2");
});

test("a blocked record shows what it waits on and why", async ({ page }) => {
  const cwd = join(server.dir, "p", "docket");
  writeFileSync(
    join(server.sessions, `${process.pid}.json`),
    JSON.stringify({ pid: process.pid, sessionId: "s", cwd }),
  );
  const records = join(cwd, ".dispatch/blk/work-status");
  mkdirSync(records, { recursive: true });
  const blocked = (waitingOn: string, why: string) =>
    [
      "version: 1",
      "title: Blocked work",
      "project: /p/docket",
      "standing: blocked",
      "step: waiting",
      "session: s",
      `session pid: ${process.pid}`,
      `waiting on: ${waitingOn}`,
      `why: ${why}`,
      "",
    ].join("\n");
  writeFileSync(join(records, "dk-9"), blocked("human", "2 questions"));
  writeFileSync(
    join(records, "dk-7"),
    blocked("2026-12-18T14:30:00+01:00", "usage pause"),
  );

  await page.goto(`${server.url}/`);

  const work = page.locator("#work");
  await expect(work).toContainText("blocked on you");
  await expect(work).toContainText("2 questions");
  await expect(work).toContainText("blocked until 14:30");
  await expect(work).toContainText("usage pause");
});

test("a record whose session process is gone shows as stopped", async ({
  page,
}) => {
  const own = await startServer();
  try {
    const cwd = join(own.dir, "p", "docket");
    writeFileSync(
      join(own.sessions, `${process.pid}.json`),
      JSON.stringify({ pid: process.pid, sessionId: "s-live", cwd }),
    );
    const dead = spawnSync(process.execPath, ["-e", ""]);
    const records = join(cwd, ".dispatch/stp/work-status");
    mkdirSync(records, { recursive: true });
    writeFileSync(
      join(records, "dk-9"),
      [
        "version: 1",
        "unit: dk-9",
        "title: Gone work",
        "project: /p/docket",
        "standing: working",
        "step: building",
        "session: s-dead",
        `session pid: ${dead.pid}`,
        "",
      ].join("\n"),
    );

    await page.goto(`${own.url}/`);

    const unit = page.locator("#work .unit", { hasText: "dk-9" });
    await expect(unit).toContainText("working");
    await expect(unit).toContainText("stopped");
  } finally {
    own.stop();
  }
});

test("a done record lists first, ready to land with its branch and land question", async ({
  page,
}) => {
  const own = await startServer();
  try {
    const cwd = join(own.dir, "p", "docket");
    writeFileSync(
      join(own.sessions, `${process.pid}.json`),
      JSON.stringify({ pid: process.pid, sessionId: "s", cwd }),
    );
    const records = join(cwd, ".dispatch/don/work-status");
    mkdirSync(records, { recursive: true });
    const record = (lines: string[]) =>
      [
        "version: 1",
        "project: /p/docket",
        "session: s",
        `session pid: ${process.pid}`,
        ...lines,
        "",
      ].join("\n");
    writeFileSync(
      join(records, "dk-1"),
      record(["title: One", "standing: working", "step: building"]),
    );
    writeFileSync(
      join(records, "dk-2"),
      record([
        "title: Two",
        "standing: blocked",
        "step: waiting",
        "waiting on: human",
        "why: 2 questions",
      ]),
    );
    writeFileSync(
      join(records, "dk-3"),
      record([
        "title: Three",
        "standing: done",
        "step: reviewed",
        "branch: dk-3-thing",
        "land: Land dk-3 on main?",
      ]),
    );

    await page.goto(`${own.url}/`);

    const units = page.locator("#work .unit");
    await expect(units).toHaveCount(3);
    await expect(units.nth(0)).toContainText("dk-3");
    await expect(units.nth(1)).toContainText("dk-2");
    await expect(units.nth(2)).toContainText("dk-1");
    await expect(units.nth(0)).toContainText("ready to land");
    await expect(units.nth(0)).toContainText("dk-3-thing");
    await expect(units.nth(0)).toContainText("Land dk-3 on main?");
  } finally {
    own.stop();
  }
});

test("a landed record stays while a leftover is not on main and drops when all are", async ({
  page,
}) => {
  const own = await startServer();
  try {
    const cwd = join(own.dir, "p", "docket");
    writeFileSync(
      join(own.sessions, `${process.pid}.json`),
      JSON.stringify({ pid: process.pid, sessionId: "s", cwd }),
    );
    const records = join(cwd, ".dispatch/lnd/work-status");
    mkdirSync(records, { recursive: true });
    const landed = (leftovers: string[]) =>
      [
        "version: 1",
        "title: Landed work",
        "project: /p/docket",
        "standing: landed",
        "step: landed",
        "session: s",
        `session pid: ${process.pid}`,
        ...leftovers.map((l) => `leftover: ${l}`),
        "",
      ].join("\n");
    writeFileSync(
      join(records, "dk-4"),
      landed([
        "/p/docket/.claude/worktrees/dk-4-x on main",
        "dk-4-x not on main",
      ]),
    );
    writeFileSync(join(records, "dk-5"), landed(["dk-5-x on main"]));
    writeFileSync(join(records, "dk-6"), landed([]));

    await page.goto(`${own.url}/`);

    const work = page.locator("#work");
    await expect(work).toContainText("dk-4");
    await expect(work).toContainText("landed");
    await expect(work).toContainText("dk-4-x not on main");
    await expect(work).not.toContainText("dk-5");
    await expect(work).not.toContainText("dk-6");
  } finally {
    own.stop();
  }
});

// One record reached by a session in the main checkout and a session in the
// worktree that holds it: the board and the page list the unit once.
async function startWithTwoSessionsOnOneRecord(): Promise<Server> {
  const own = await startServer();
  const docket = join(own.dir, "p", "docket");
  const worktree = join(docket, ".claude/worktrees/w");
  writeFileSync(
    join(own.sessions, `${process.pid}.json`),
    JSON.stringify({ pid: process.pid, sessionId: "s1", cwd: docket }),
  );
  writeFileSync(
    join(own.sessions, `${process.pid + 1}.json`),
    JSON.stringify({ pid: process.pid + 1, sessionId: "s2", cwd: worktree }),
  );
  const records = join(worktree, ".dispatch/run1/work-status");
  mkdirSync(records, { recursive: true });
  writeFileSync(
    join(records, "dk-1"),
    [
      "version: 1",
      "unit: dk-1",
      "title: Style guide",
      "project: /p/docket",
      "standing: working",
      "step: building",
      "session: s1",
      `session pid: ${process.pid}`,
      "",
    ].join("\n"),
  );
  return own;
}

test("the board lists a unit once when a main checkout session and a worktree session both reach its record", async ({
  request,
}) => {
  const own = await startWithTwoSessionsOnOneRecord();
  try {
    await expect
      .poll(async () => {
        const board = await (await request.get(`${own.url}/api/board`)).json();
        return board.units.map((u: { unit: string; project: string }) => [
          u.unit,
          u.project,
        ]);
      })
      .toEqual([["dk-1", "docket"]]);
  } finally {
    own.stop();
  }
});

test("the Work section draws a unit once when two sessions reach its record", async ({
  page,
}) => {
  const own = await startWithTwoSessionsOnOneRecord();
  try {
    await page.goto(`${own.url}/`);

    await expect(page.locator("#work .unit")).toHaveCount(1);
    await expect(page.locator("#work .unit")).toContainText("dk-1");
  } finally {
    own.stop();
  }
});
