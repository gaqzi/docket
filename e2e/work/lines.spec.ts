// Browser tests of the Work section, a tree of project, session and unit lines.
// They alone prove the wiring from session files and records on disk through the
// server's scan and /api/board to the tree in the page, a running session with
// no unit and its waiting threads included, and that real clicks on a unit's
// title, icon and line button and on a project's header reach their toggles.
// How the section looks is e2e/work/look.spec.ts.
// Tested elsewhere: the records' parsing, scan, standings, order, landed filter
// and listing once are go test (internal/work/scan_test.go,
// internal/server/work_test.go and status_test.go), as are running sessions and
// their claims. The tree's grouping and
// labels are web/tests/Work/WorkLinesTest.elm; the icons, summary, chevrons,
// mark and details parts are web/tests/Work/WorkSectionViewTest.elm; what a
// standing shows, folding, ask counts and polls are
// web/tests/Work/WorkSectionTest.elm; what an idle session's line shows and
// does is web/tests/Work/IdleLineTest.elm and
// web/tests/Work/IdleRemoveTest.elm; and the tab's words are
// web/tests/Page/TabsTest.elm.

import { test, expect, Page } from "@playwright/test";
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";

const unitOf = (page: Page, id: string) =>
  page.locator('#work [data-piece="unit"]', {
    has: page.locator('[data-part="id"]', { hasText: new RegExp(`^${id}$`) }),
  });

// The background of the tree scenarios: a session file for "s-1a2b3c4d5e"
// named "Docket dispatch" and busy, units dk-1 (working) and dk-2 (done) under it, and
// dk-3 under a session that no longer runs. A stand-in bd on PATH answers the
// prefix "dk", so each unit's id is a bead link.
async function startWithTree(): Promise<Server> {
  const bin = mkdtempSync(join(tmpdir(), "docket-bd-"));
  writeFileSync(
    join(bin, "bd"),
    `#!/bin/sh
[ "$*" = "config get issue_prefix" ] && echo dk && exit 0
exit 1
`,
  );
  chmodSync(join(bin, "bd"), 0o755);
  const own = await startServer([], undefined, {
    PATH: `${bin}:${process.env.PATH}`,
  });
  const cwd = join(own.dir, "p", "docket");
  writeFileSync(
    join(own.sessions, `${process.pid}.json`),
    JSON.stringify({
      pid: process.pid,
      sessionId: "s-1a2b3c4d5e",
      name: "Docket dispatch",
      cwd,
      status: "busy",
    }),
  );
  const dead = spawnSync(process.execPath, ["-e", ""]);
  const records = join(cwd, ".dispatch/tree/work-status");
  mkdirSync(records, { recursive: true });
  const record = (session: string, pid: number, lines: string[]) =>
    [
      "version: 1",
      `project: ${cwd}`,
      ...lines,
      `session: ${session}`,
      `session pid: ${pid}`,
      "",
    ].join("\n");
  writeFileSync(
    join(records, "dk-1"),
    record("s-1a2b3c4d5e", process.pid, [
      "title: Style guide",
      "standing: working",
      "step: writing the view",
    ]),
  );
  writeFileSync(
    join(records, "dk-2"),
    record("s-1a2b3c4d5e", process.pid, [
      "title: Report drop area",
      "standing: done",
      "step: reviewed",
      "branch: worktree-dk-2",
      "land: Land dk-2 on main?",
    ]),
  );
  writeFileSync(
    join(records, "dk-3"),
    record("s-9f8e7d6c5b", dead.pid ?? 0, [
      "title: Old run",
      "standing: working",
      "step: building",
    ]),
  );
  return {
    ...own,
    stop: () => {
      own.stop();
      rmSync(bin, { recursive: true, force: true });
    },
  };
}

test("the Work section reads project, then session, then units", async ({
  page,
}) => {
  const own = await startWithTree();
  try {
    // A second running session, with 2 open threads and no unit.
    const cwd = join(own.dir, "p", "docket");
    writeFileSync(
      join(own.sessions, `${process.ppid}.json`),
      JSON.stringify({
        pid: process.ppid,
        sessionId: "s-4d5e6f7a8b",
        name: "Plan the backlog",
        cwd,
        status: "idle",
      }),
    );
    const posted = await page.request.post(`${own.url}/api/asks`, {
      data: {
        session: "s-4d5e6f7a8b",
        project: cwd,
        source: "story-1",
        kind: "story",
        briefing: "the backlog",
        asks: ["Which first?", "Which next?"].map((question) => ({
          question,
          options: ["Yes", "No"],
          recommendation: "Yes",
          why: "less to read",
        })),
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);

    await page.goto(`${own.url}/work`);

    const projects = page.locator('#work [data-piece="work-project"]');
    await expect(projects).toHaveCount(1);
    await expect(projects.locator('[data-part="name"]').first()).toHaveText("docket");
    const sessions = projects.locator('[data-piece="work-session"]');
    await expect(sessions.locator('[data-part="label"]')).toHaveText([
      "Docket dispatch",
      "s-9f8e7d",
      "Plan the backlog",
    ]);
    await expect(sessions.nth(0).locator('[data-part="status"]')).toHaveText("busy");
    await expect(
      sessions.nth(0).locator('[data-piece="unit"] [data-part="id"]'),
    ).toHaveText(["dk-2", "dk-1"]);
    await expect(
      sessions.nth(1).locator('[data-piece="unit"] [data-part="id"]'),
    ).toHaveText(["dk-3"]);
    await expect(sessions.nth(2).locator('[data-part="status"]')).toHaveText("idle");
    await expect(sessions.nth(2).locator('[data-part="waiting"]')).toHaveText(
      "2 threads waiting",
    );
    await expect(sessions.nth(2).locator('[data-piece="unit"]')).toHaveCount(0);
  } finally {
    own.stop();
  }
});

test("clicking a unit's line shows its details and leaves the others hidden", async ({
  page,
}) => {
  const own = await startWithTree();
  try {
    await page.goto(`${own.url}/work`);
    const details = (id: string) => unitOf(page, id).locator('[data-part="details"]');
    const project = page.locator('#work [data-piece="work-project"]');
    const header = project.locator('[data-part="header"]');

    await test.step("a click on its title shows its details and leaves the bead panel closed", async () => {
      await expect(
        unitOf(page, "dk-2").locator('[data-part="id"] a[data-part="bead-link"]'),
      ).toBeVisible();

      await unitOf(page, "dk-2").locator('[data-part="title"]').click();

      await expect(details("dk-2")).toContainText("ready to land");
      await expect(details("dk-2")).toContainText("worktree-dk-2");
      await expect(details("dk-2")).toContainText("Land dk-2 on main?");
      await expect(details("dk-1")).toHaveCount(0);
      await expect(page.locator('[data-piece="bead-panel"]')).toHaveCount(0);
    });

    await test.step("a click on its icon shows its details", async () => {
      await unitOf(page, "dk-1").locator('[data-part="icon"]').click();

      await expect(details("dk-1")).toBeVisible();
    });

    await test.step("a second click hides them", async () => {
      await unitOf(page, "dk-1").getByRole("button").click();

      await expect(details("dk-1")).toHaveCount(0);
    });

    await test.step("a click on a project's header folds it", async () => {
      await header.click();

      await expect(project).toHaveAttribute("data-state", "folded");
      await expect(header).toHaveAttribute("aria-expanded", "false");
      await expect(project.locator('[data-piece="work-session"]')).toHaveCount(0);
    });

    await test.step("a second click unfolds it", async () => {
      await header.click();

      await expect(project).toHaveAttribute("data-state", "unfolded");
      await expect(header).toHaveAttribute("aria-expanded", "true");
      await expect(project.locator('[data-piece="work-session"]')).toHaveCount(2);
    });
  } finally {
    own.stop();
  }
});
