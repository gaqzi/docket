// Browser tests of the Work section, a tree of project, session and unit lines.
// Black-box: the tree scenario, the click scenarios (show, hide), the one-line
// unit and the paths that read a unit's details by clicking its line. The tree's
// grouping, labels, icons and ask counts, the record's parsing, the other
// standings and the poll's handling of open units are Go and Elm unit tests.

import { test, expect, Page } from "@playwright/test";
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

const unitOf = (page: Page, id: string) =>
  page.locator('#work [data-piece="unit"]', {
    has: page.locator('[data-part="id"]', { hasText: new RegExp(`^${id}$`) }),
  });

// The background of the tree scenarios: a session file for "s-1a2b3c4d5e"
// named "Docket dispatch", units dk-1 (working) and dk-2 (done) under it, and
// dk-3 under a session that no longer runs.
async function startWithTree(): Promise<Server> {
  const own = await startServer();
  const cwd = join(own.dir, "p", "docket");
  writeFileSync(
    join(own.sessions, `${process.pid}.json`),
    JSON.stringify({
      pid: process.pid,
      sessionId: "s-1a2b3c4d5e",
      name: "Docket dispatch",
      cwd,
    }),
  );
  const dead = spawnSync(process.execPath, ["-e", ""]);
  const records = join(cwd, ".dispatch/tree/work-status");
  mkdirSync(records, { recursive: true });
  const record = (session: string, pid: number, lines: string[]) =>
    [
      "version: 1",
      "project: /p/docket",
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
  return own;
}

test("the Work section reads project, then session, then units", async ({
  page,
}) => {
  const own = await startWithTree();
  try {
    await page.goto(`${own.url}/`);

    const projects = page.locator('#work [data-piece="work-project"]');
    await expect(projects).toHaveCount(1);
    await expect(projects.locator('[data-part="name"]').first()).toHaveText("docket");
    const sessions = projects.locator('[data-piece="work-session"]');
    await expect(sessions.locator('[data-part="label"]')).toHaveText([
      "Docket dispatch",
      "s-9f8e7d",
    ]);
    await expect(
      sessions.nth(0).locator('[data-piece="unit"] [data-part="id"]'),
    ).toHaveText(["dk-2", "dk-1"]);
    await expect(
      sessions.nth(1).locator('[data-piece="unit"] [data-part="id"]'),
    ).toHaveText(["dk-3"]);
  } finally {
    own.stop();
  }
});

test("clicking a unit's line shows its details and leaves the others hidden", async ({
  page,
}) => {
  const own = await startWithTree();
  try {
    await page.goto(`${own.url}/`);

    await unitOf(page, "dk-2").getByRole("button").click();

    const details = unitOf(page, "dk-2").locator('[data-part="details"]');
    await expect(details).toContainText("ready to land");
    await expect(details).toContainText("worktree-dk-2");
    await expect(details).toContainText("Land dk-2 on main?");
    await expect(unitOf(page, "dk-1").locator('[data-part="details"]')).toHaveCount(0);
  } finally {
    own.stop();
  }
});

test("clicking an open line hides its details", async ({ page }) => {
  const own = await startWithTree();
  try {
    await page.goto(`${own.url}/`);
    const line = unitOf(page, "dk-2").getByRole("button");
    await line.click();
    await expect(unitOf(page, "dk-2").locator('[data-part="details"]')).toBeVisible();

    await line.click();

    await expect(unitOf(page, "dk-2").locator('[data-part="details"]')).toHaveCount(0);
  } finally {
    own.stop();
  }
});

test("a unit's line is one line high whatever its title's length", async ({
  page,
}) => {
  const own = await startServer();
  try {
    const cwd = join(own.dir, "p", "docket");
    writeFileSync(
      join(own.sessions, `${process.pid}.json`),
      JSON.stringify({ pid: process.pid, sessionId: "s", cwd }),
    );
    const records = join(cwd, ".dispatch/hgt/work-status");
    mkdirSync(records, { recursive: true });
    const record = (title: string) =>
      [
        "version: 1",
        `title: ${title}`,
        "project: /p/docket",
        "standing: working",
        "step: building",
        "session: s",
        `session pid: ${process.pid}`,
        "",
      ].join("\n");
    writeFileSync(join(records, "dk-1"), record("Short"));
    writeFileSync(
      join(records, "dk-2"),
      record("A very long title ".repeat(30).trim()),
    );
    await page.setViewportSize({ width: 1280, height: 800 });

    await page.goto(`${own.url}/`);

    const short = await unitOf(page, "dk-1").getByRole("button").boundingBox();
    const long = await unitOf(page, "dk-2").getByRole("button").boundingBox();
    expect(long?.height, "a long title should not make the line taller").toBe(
      short?.height,
    );
    const titleOf = (id: string) =>
      unitOf(page, id).locator("[data-part=title]");
    const longTitle = await titleOf("dk-2").evaluate((el) => ({
      overflow: getComputedStyle(el).textOverflow,
      scroll: el.scrollWidth,
      client: el.clientWidth,
    }));
    const shortTitle = await titleOf("dk-1").evaluate((el) => ({
      scroll: el.scrollWidth,
      client: el.clientWidth,
    }));
    expect(longTitle.overflow, "a long title should end in an ellipsis").toBe(
      "ellipsis",
    );
    expect(
      longTitle.scroll,
      "a long title should be cut, wider than it is shown",
    ).toBeGreaterThan(longTitle.client);
    expect(
      shortTitle.scroll,
      "a short title should not overflow",
    ).toBeLessThanOrEqual(shortTitle.client);
  } finally {
    own.stop();
  }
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
  await expect(work).toContainText("Style guide");
  await unitOf(page, "dk-9").getByRole("button").click();
  await expect(work).toContainText("working");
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
  await unitOf(page, "dk-9").getByRole("button").click();
  await unitOf(page, "dk-7").getByRole("button").click();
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

    const unit = unitOf(page, "dk-9");
    await unit.getByRole("button").click();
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

    const units = page.locator('#work [data-piece="unit"]');
    await expect(units).toHaveCount(3);
    await expect(units.nth(0)).toContainText("dk-3");
    await expect(units.nth(1)).toContainText("dk-2");
    await expect(units.nth(2)).toContainText("dk-1");
    await units.nth(0).getByRole("button").click();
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
    await unitOf(page, "dk-4").getByRole("button").click();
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

    await expect(page.locator('#work [data-piece="unit"]')).toHaveCount(1);
    await expect(page.locator('#work [data-piece="unit"]')).toContainText("dk-1");
  } finally {
    own.stop();
  }
});

// Folding a project to its header line. Black-box: the fold and unfold
// scenarios, the outline's "waiting on human" row and its unmarked neighbour,
// the 800 and 600 pixel widths, the one-line header and the mark's colour and
// bar in both schemes. The summary's counts and names, the other outline rows,
// the waiting asks, polls and snapshots are Elm unit tests.

type FoldRecord = { project: string; title: string; lines: string[] };

// The background of the fold scenarios: session "s-1a2b3c4d5e" named "Docket
// dispatch" with units dk-1 (working), dk-2 (done), dk-3 (blocked on human)
// and dk-4 (working) in /p/docket, sh-1 (working) in /p/shop, and extra
// records for a test's own project or unit.
async function startWithProjects(
  extra: Record<string, FoldRecord> = {},
): Promise<Server> {
  const own = await startServer();
  const cwd = join(own.dir, "p", "docket");
  writeFileSync(
    join(own.sessions, `${process.pid}.json`),
    JSON.stringify({
      pid: process.pid,
      sessionId: "s-1a2b3c4d5e",
      name: "Docket dispatch",
      cwd,
    }),
  );
  const records = join(cwd, ".dispatch/fold/work-status");
  mkdirSync(records, { recursive: true });
  const all: Record<string, FoldRecord> = {
    "dk-1": { project: "/p/docket", title: "Style guide", lines: ["standing: working"] },
    "dk-2": {
      project: "/p/docket",
      title: "Report drop area",
      lines: ["standing: done", "branch: worktree-dk-2"],
    },
    "dk-3": {
      project: "/p/docket",
      title: "Fold control",
      lines: ["standing: blocked", "waiting on: human"],
    },
    "dk-4": { project: "/p/docket", title: "Lanes", lines: ["standing: working"] },
    "sh-1": { project: "/p/shop", title: "Checkout", lines: ["standing: working"] },
    ...extra,
  };
  for (const [id, r] of Object.entries(all)) {
    writeFileSync(
      join(records, id),
      [
        "version: 1",
        `project: ${r.project}`,
        `title: ${r.title}`,
        ...r.lines,
        "session: s-1a2b3c4d5e",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );
  }
  return own;
}

const projectOf = (page: Page, name: string) =>
  page.locator('#work [data-piece="work-project"]', {
    has: page.locator('[data-part="header"] [data-part="name"]', {
      hasText: new RegExp(`^${name}$`),
    }),
  });

test("a project's header line sums up its units and folds on a click", async ({
  page,
}) => {
  const own = await startWithProjects();
  try {
    await page.goto(`${own.url}/`);
    const docket = projectOf(page, "docket");
    const header = docket.locator('[data-part="header"]');
    await expect(header).toContainText("▾");
    await expect(header.locator('[data-part="summary"]')).toHaveText("✓1 !1 ▶2");
    await expect(header.locator('[data-part="summary"]')).toHaveAttribute(
      "aria-label",
      "1 ready to land, 1 blocked on you, 2 working",
    );

    await header.click();

    await expect(docket).toHaveAttribute("data-state", "folded");
    await expect(header).toHaveAttribute("aria-expanded", "false");
    await expect(header).toContainText("▸");
    await expect(header).toContainText("docket");
    await expect(header.locator('[data-part="summary"]')).toHaveText("✓1 !1 ▶2");
    await expect(docket.locator('[data-piece="work-session"]')).toHaveCount(0);
    await expect(docket.locator('[data-piece="unit"]')).toHaveCount(0);
    await expect(
      projectOf(page, "shop").locator(
        '[data-piece="work-session"] [data-part="label"]',
      ),
    ).toHaveText("Docket dispatch");
  } finally {
    own.stop();
  }
});

test("clicking a folded project's header line unfolds it to its units", async ({
  page,
}) => {
  const own = await startWithProjects();
  try {
    await page.goto(`${own.url}/`);
    const docket = projectOf(page, "docket");
    const header = docket.locator('[data-part="header"]');
    await header.click();
    await expect(docket).toHaveAttribute("data-state", "folded");

    await header.click();

    await expect(docket).toHaveAttribute("data-state", "unfolded");
    await expect(header).toHaveAttribute("aria-expanded", "true");
    await expect(header).toContainText("▾");
    await expect(
      docket.locator(
        '[data-piece="work-session"] [data-part="label"]',
      ),
    ).toHaveText("Docket dispatch");
    await expect(
      docket.locator('[data-piece="unit"] [data-part="id"]'),
    ).toHaveText(["dk-2", "dk-3", "dk-1", "dk-4"]);
  } finally {
    own.stop();
  }
});

test("only a unit blocked on the owner marks a project's header line", async ({
  page,
}) => {
  const own = await startWithProjects({
    "sh-2": {
      project: "/p/shop",
      title: "Refunds",
      lines: ["standing: blocked", "waiting on: human"],
    },
    "ot-1": {
      project: "/p/other",
      title: "Quiet",
      lines: ["standing: working"],
    },
  });
  try {
    await page.goto(`${own.url}/`);

    const marked = projectOf(page, "shop").locator('[data-part="header"]');
    const unmarked = projectOf(page, "other").locator('[data-part="header"]');
    await expect(marked).toHaveAttribute("data-blocked", "true");
    await expect(unmarked).toHaveAttribute("data-blocked", "false");
  } finally {
    own.stop();
  }
});

test("a project is at most 800 pixels wide, folded or not, and a phone's width at 600", async ({
  page,
}) => {
  const own = await startWithProjects();
  try {
    await page.setViewportSize({ width: 1920, height: 900 });
    await page.goto(`${own.url}/`);
    const docket = projectOf(page, "docket");
    const wide = await docket.boundingBox();
    expect(wide?.width, "an unfolded project should be at most 800px").toBeLessThanOrEqual(800);
    expect(wide?.width, "an unfolded project should fill up to 800px").toBeGreaterThan(700);
    await docket.locator('[data-part="header"]').click();
    const folded = await docket.boundingBox();
    expect(folded?.width, "a folded project should be at most 800px").toBeLessThanOrEqual(800);

    await page.setViewportSize({ width: 600, height: 900 });

    const work = await page.locator("#work").boundingBox();
    const phone = await docket.boundingBox();
    expect(phone?.width, "a project should be the page's width at 600px").toBe(
      work?.width,
    );
  } finally {
    own.stop();
  }
});

test("a project's header line is one line high whatever its name's or summary's length", async ({
  page,
}) => {
  const long = "a-very-long-project-name-".repeat(12).replace(/-$/, "");
  // The seven records give the summary every glyph, the longest it gets.
  const own = await startWithProjects({
    "lg-1": { project: `/p/${long}`, title: "Long", lines: ["standing: working"] },
    "lg-2": { project: `/p/${long}`, title: "Long", lines: ["standing: done"] },
    "lg-3": { project: `/p/${long}`, title: "Long", lines: ["standing: blocked", "waiting on: human"] },
    "lg-4": {
      project: `/p/${long}`,
      title: "Long",
      lines: ["standing: blocked", "waiting on: 2026-12-21T14:30:00+01:00"],
    },
    "lg-5": { project: `/p/${long}`, title: "Long", lines: ["standing: blocked"] },
    "lg-6": { project: `/p/${long}`, title: "Long", lines: ["standing: landed"] },
    "lg-7": { project: `/p/${long}`, title: "Long", lines: ["standing: paused"] },
  });
  try {
    await page.setViewportSize({ width: 800, height: 800 });
    await page.goto(`${own.url}/`);

    const short = await projectOf(page, "shop")
      .locator('[data-part="header"]')
      .boundingBox();
    const header = projectOf(page, long).locator('[data-part="header"]');
    const tall = await header.boundingBox();
    expect(tall?.height, "a long name should not make the header taller").toBe(
      short?.height,
    );
    const name = await header
      .locator('[data-part="name"]')
      .evaluate((el) => ({
        overflow: getComputedStyle(el).textOverflow,
        scroll: el.scrollWidth,
        client: el.clientWidth,
      }));
    expect(name.overflow, "a long name should end in an ellipsis").toBe("ellipsis");
    expect(name.scroll, "a long name should be cut").toBeGreaterThan(name.client);
  } finally {
    own.stop();
  }
});

for (const [scheme, ink, inkText] of [
  ["light", "rgb(192, 40, 28)", "rgb(17, 17, 17)"],
  ["dark", "rgb(204, 147, 147)", "rgb(220, 220, 204)"],
] as const) {
  test(`a marked header line has its name and a 3 pixel bar in --error-ink in the ${scheme} scheme`, async ({
    page,
  }) => {
    const own = await startWithProjects();
    try {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`${own.url}/`);

      const marked = await projectOf(page, "docket").evaluate((piece) => {
        const header = piece.querySelector('[data-part="header"]') as HTMLElement;
        const name = header.querySelector('[data-part="name"]') as HTMLElement;
        const s = getComputedStyle(header);
        return {
          name: getComputedStyle(name).color,
          bar: { width: s.borderLeftWidth, style: s.borderLeftStyle, color: s.borderLeftColor },
        };
      });
      const plain = await projectOf(page, "shop").evaluate((piece) => {
        const header = piece.querySelector('[data-part="header"]') as HTMLElement;
        const name = header.querySelector('[data-part="name"]') as HTMLElement;
        const s = getComputedStyle(header);
        return {
          name: getComputedStyle(name).color,
          bar: { width: s.borderLeftWidth, style: s.borderLeftStyle },
        };
      });
      expect(marked.name, "a marked name should be --error-ink").toBe(ink);
      expect(plain.name, "an unmarked name should be --ink").toBe(inkText);
      expect(plain.name).not.toBe(ink);
      expect(
        plain.bar.width === "0px" || plain.bar.style === "none",
        `an unmarked header line should have no bar, got ${plain.bar.width} ${plain.bar.style}`,
      ).toBe(true);
      expect(marked.bar.width, "a marked header line should have a 3px bar at its left").toBe("3px");
      expect(marked.bar.style).toBe("solid");
      expect(marked.bar.color, "the bar should be --error-ink").toBe(ink);
    } finally {
      own.stop();
    }
  });
}
