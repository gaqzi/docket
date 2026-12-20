// Browser test of the Work section: one path, the dispatcher's working record
// shows on the page. The record's parsing, the other standings and the poll's
// handling of changed units are Go and Elm unit tests, so this stays one path.

import { test, expect } from "@playwright/test";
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
