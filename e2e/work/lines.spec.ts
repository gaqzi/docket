// That Work lists each project's sessions and their units, and that you open a
// unit's details or its bead, and fold a project.
// The cases: the Elm and Go tests of work.

import { test, expect } from "@playwright/test";
import { spawnSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { bdStandIn, writeProject } from "../helpers/project";
import { beadTitle, openedBead, whileShown } from "../helpers/screen";
import { session } from "../helpers/session";
import {
  beadLink, projectHeader, projectName, projectsInWork, sessionNames, sessionStatus, sessionsIn,
  unitButton, unitDetails, unitIcon, unitIds, unitInWork, unitTitle, unitsIn, waitingCount, whileFolded,
  whileUnfolded,
} from "./you";

// The background of the tree scenarios: a session file for "s-1a2b3c4d5e"
// named "Docket dispatch" and busy, units dk-1 (working) and dk-2 (done) under it, and
// dk-3 under a session that no longer runs. The project docket has the prefix
// "dk", so each unit's id is a bead link, and the bead dk-1.
async function startWithTree(): Promise<Server> {
  const bin = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const own = await startServer([], undefined, bdStandIn(bin));
  const cwd = join(own.dir, "p", "docket");
  writeProject(cwd, "dk", [
    {
      id: "dk-1",
      title: "Show every key",
      status: "open",
      description: "Every key the page takes.",
      design: "",
      acceptance_criteria: "",
      notes: "",
    },
  ]);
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

// What only this shows: the session files and records on disk reach the list on
// the page, a running session with no unit and its waiting threads included.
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
    await session(own.url, "s-4d5e6f7a8b", cwd).asks(
      ["Which first?", "Which next?"].map((question) => ({ question, why: "less to read" })),
      { briefing: "the backlog" },
    );

    await page.goto(`${own.url}/work`);

    const projects = projectsInWork(page);
    await expect(projects).toHaveCount(1);
    await expect(projectName(projects).first()).toHaveText("docket");
    const sessions = sessionsIn(projects);
    await expect(sessionNames(projects)).toHaveText([
      "Docket dispatch",
      "s-9f8e7d",
      "Plan the backlog",
    ]);
    await expect(sessionStatus(sessions.nth(0))).toHaveText("busy");
    await expect(unitIds(sessions.nth(0))).toHaveText(["dk-2", "dk-1"]);
    await expect(unitIds(sessions.nth(1))).toHaveText(["dk-3"]);
    await expect(sessionStatus(sessions.nth(2))).toHaveText("idle");
    await expect(waitingCount(sessions.nth(2))).toHaveText("2 threads waiting");
    await expect(unitsIn(sessions.nth(2))).toHaveCount(0);
  } finally {
    own.stop();
  }
});

test("you open a unit's details, and fold a project", async ({
  page,
}) => {
  const own = await startWithTree();
  try {
    await page.goto(`${own.url}/work`);
    const unit = (id: string) => unitInWork(page, id);
    const details = (id: string) => unitDetails(unit(id));
    const project = projectsInWork(page);
    const header = projectHeader(project);

    await test.step("you click a unit's title, and its details show while its bead stays closed", async () => {
      await expect(beadLink(unit("dk-2"))).toBeVisible();

      await unitTitle(unit("dk-2")).click();

      await expect(details("dk-2")).toContainText("ready to land");
      await expect(details("dk-2")).toContainText("worktree-dk-2");
      await expect(details("dk-2")).toContainText("Land dk-2 on main?");
      await expect(details("dk-1")).toHaveCount(0);
      await expect(openedBead(page)).toHaveCount(0);
    });

    await test.step("you click a unit's icon, and its details show", async () => {
      await unitIcon(unit("dk-1")).click();

      await expect(details("dk-1")).toBeVisible();
    });

    await test.step("you click its line again, and they are hidden", async () => {
      await unitButton(unit("dk-1")).click();

      await expect(details("dk-1")).toHaveCount(0);
    });

    await test.step("you click a project's line, and it folds", async () => {
      await header.click();

      await expect(whileFolded(project)).toHaveCount(1);
      await expect(header).toHaveAttribute("aria-expanded", "false");
      await expect(sessionsIn(project)).toHaveCount(0);
    });

    await test.step("you click it again, and it unfolds", async () => {
      await header.click();

      await expect(whileUnfolded(project)).toHaveCount(1);
      await expect(header).toHaveAttribute("aria-expanded", "true");
      await expect(sessionsIn(project)).toHaveCount(2);
    });
  } finally {
    own.stop();
  }
});

// The id goes through `bd show` to the bead, and the click stops before the
// line's toggle.
test("you open a unit's bead", async ({ page }) => {
  const own = await startWithTree();
  try {
    await page.goto(`${own.url}/work`);
    const unit = unitInWork(page, "dk-1");
    const bead = openedBead(page);
    await expect(beadLink(unit)).toHaveText("dk-1");

    await beadLink(unit).click();

    await expect(whileShown(bead)).toHaveCount(1);
    await expect(beadTitle(bead)).toHaveText("Show every key");
    await expect(unitDetails(unit)).toHaveCount(0);
  } finally {
    own.stop();
  }
});
