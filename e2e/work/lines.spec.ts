// Browser tests of the Work section, a tree of project, session and unit lines.
// They alone prove the wiring from session files and records on disk through the
// server's scan and /api/board to the tree in the page, a running session with
// no unit and its waiting threads included, that real clicks on a unit's title, icon
// and line button and on a project's header reach their toggles, and the CSS:
// one-line headers and unit lines, waiting counts that add no height or box
// style to their lines, the 800 and 600 pixel widths and the mark's colour and
// bar in both schemes, and a session line and a unit's progress that wrap on a
// phone, keeping everything in view. Its idle steps alone prove that an idle
// state posted to the server reaches the session's line, with its mark's colour
// and weight, that a press there opens the owner's message, and that the line's
// messages, Remove, Yes and No are whole and high enough on a phone.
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

import { test, expect, Locator, Page } from "@playwright/test";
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

type FoldRecord = { project: string; title: string; lines: string[] };

// The background of the layout and mark tests: session "s-1a2b3c4d5e" named "Docket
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

// The parts of a session line: all of them, those not wholly inside the line,
// and those cut short.
const partsInView = (line: Locator) =>
  line.evaluate((el) => {
    const box = el.getBoundingClientRect();
    const parts = Array.from(el.querySelectorAll<HTMLElement>("[data-part]"));
    const names = (of: HTMLElement[]) => of.map((part) => part.dataset.part ?? "");
    return {
      parts: names(parts),
      outside: names(
        parts.filter((part) => {
          const r = part.getBoundingClientRect();
          return !(
            r.left >= box.left - 0.5 &&
            r.right <= box.right + 0.5 &&
            r.top >= box.top - 0.5 &&
            r.bottom <= box.bottom + 0.5
          );
        }),
      ),
      cut: names(parts.filter((part) => part.scrollWidth > part.clientWidth)),
    };
  });

test("a Work line is one line high and a project at most 800 wide", { tag: "@long" }, async ({
  page,
}) => {
  const title = "A very long title ".repeat(30).trim();
  const long = "a-very-long-project-name-".repeat(12).replace(/-$/, "");
  // The seven lg records give the summary every glyph, the longest it gets.
  const own = await startWithProjects({
    "dk-5": { project: "/p/docket", title, lines: ["standing: working"] },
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
    // Blocked on other work, so the page adds no time to what the record says.
    "dk-9": {
      project: "/p/shop",
      title: "Dispatch",
      lines: [
        "standing: blocked",
        "stories: 4",
        "stories done: 1",
        "last step: dk-9.2",
        "started: 2026-12-25T07:00:00Z",
        "timed to: 2026-12-26T10:00:00Z",
        "worked: 93900",
        "waited: 7500",
        "waiting on: work",
      ],
    },
  });
  try {
    // Two waiting sessions in a project of their own, there before the page is
    // opened so that no rescan is waited for.
    const cwd = join(own.dir, "p", "phone");
    const waits = (pid: number, id: string, name: string, waitingFor: string) =>
      writeFileSync(
        join(own.sessions, `${pid}.json`),
        JSON.stringify({
          pid,
          sessionId: id,
          name,
          cwd,
          status: "waiting",
          waitingFor,
        }),
      );
    waits(process.ppid, "s-backlog", "Plan the backlog", "permission prompt");
    waits(1, "s-fonts", "Fix fonts", "permission prompt");
    // A name short enough for a count and the Rename and Message buttons beside it at 360px.
    writeFileSync(
      join(own.sessions, `${process.pid}.json`),
      JSON.stringify({
        pid: process.pid,
        sessionId: "s-1a2b3c4d5e",
        name: "Q",
        cwd: join(own.dir, "p", "docket"),
      }),
    );

    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`${own.url}/work`);
    const docket = projectOf(page, "docket");

    await test.step("a long unit title", async () => {
      const short = await unitOf(page, "dk-1").getByRole("button").boundingBox();
      const tall = await unitOf(page, "dk-5").getByRole("button").boundingBox();
      expect(tall?.height, "a long title should not make the line taller").toBe(
        short?.height,
      );
      const titleOf = (id: string) =>
        unitOf(page, id).locator("[data-part=title]");
      const longTitle = await titleOf("dk-5").evaluate((el) => ({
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
    });

    await test.step("a long project name", async () => {
      await page.setViewportSize({ width: 800, height: 800 });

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
    });

    await test.step("800", async () => {
      await page.setViewportSize({ width: 1920, height: 900 });

      const wide = await docket.boundingBox();
      expect(wide?.width, "an unfolded project should be at most 800px").toBeLessThanOrEqual(800);
      expect(wide?.width, "an unfolded project should fill up to 800px").toBeGreaterThan(700);
      await docket.locator('[data-part="header"]').click();
      await expect(docket).toHaveAttribute("data-state", "folded");
      const folded = await docket.boundingBox();
      expect(folded?.width, "a folded project should be at most 800px").toBeLessThanOrEqual(800);
    });

    await test.step("600", async () => {
      await page.setViewportSize({ width: 600, height: 900 });

      const work = await page.locator("#work").boundingBox();
      const phone = await docket.boundingBox();
      expect(phone?.width, "a project should be the page's width at 600px").toBe(
        work?.width,
      );
    });

    await test.step("a waiting count and the Message button", async () => {
      // Wider than a phone, where the button is taller than a line of text.
      await page.setViewportSize({ width: 640, height: 900 });

      // docket is still folded, so its header takes a count; shop's session
      // line is in sight.
      const header = docket.locator('[data-part="header"]');
      const line = projectOf(page, "shop").locator(".session-line");
      const heights = async () => ({
        header: (await header.boundingBox())?.height,
        sessionLine: (await line.boundingBox())?.height,
      });
      const without = await heights();

      const posted = await page.request.post(`${own.url}/api/asks`, {
        data: {
          session: "s-1a2b3c4d5e",
          project: "/p/docket",
          source: "story-1",
          kind: "story",
          briefing: "the fold story",
          asks: [
            {
              question: "Fold by default?",
              options: ["Yes", "No"],
              recommendation: "Yes",
              why: "less to read",
            },
          ],
        },
      });
      expect(posted.status(), "POST /api/asks should succeed").toBe(200);
      const counts = [header, line].map((of) => of.locator('[data-part="waiting"]'));
      for (const count of counts) await expect(count).toHaveText("1 thread waiting");
      await expect(line.locator('[data-part="message-button"]')).toBeVisible();

      expect(await heights(), "a count or the button should not make its line taller").toEqual(
        without,
      );
      for (const count of counts) {
        const { style, lineFontSize } = await count.evaluate((el) => {
          const s = getComputedStyle(el);
          return {
            style: {
              border: s.borderWidth,
              margin: s.margin,
              padding: s.padding,
              background: s.backgroundColor,
              fontWeight: s.fontWeight,
              fontSize: s.fontSize,
            },
            lineFontSize: getComputedStyle(el.parentElement as HTMLElement).fontSize,
          };
        });
        expect(style, "a count should be bold text in its line and no box").toEqual({
          border: "0px",
          margin: "0px",
          padding: "0px",
          background: "rgba(0, 0, 0, 0)",
          fontWeight: "700",
          fontSize: lineFontSize,
        });
      }
    });

    const lineOf = (label: string) =>
      projectOf(page, "phone")
        .locator(".session-line")
        .filter({ hasText: label });
    const backlog = lineOf("Plan the backlog");
    const fonts = lineOf("Fix fonts");
    const oneLine = (
      await projectOf(page, "shop").locator(".session-line").boundingBox()
    )?.height;

    await test.step("a session line on a phone wraps to keep every part in view", async () => {
      const off = await page.request.post(
        `${own.url}/api/sessions/s-fonts/claim`,
        { data: { on: false } },
      );
      expect(off.status(), "a claim for a session with no thread").toBe(404);
      const posted = await page.request.post(`${own.url}/api/asks`, {
        data: {
          session: "s-backlog",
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
      await expect(backlog.locator('[data-part="waiting"]')).toHaveText(
        "2 threads waiting",
      );
      await expect(fonts.locator('[data-part="no-docket"]')).toHaveText(
        "without docket",
      );

      expect(
        (await fonts.boundingBox())?.height,
        "a line whose parts fit should be one line high",
      ).toBe(oneLine);
      await page.setViewportSize({ width: 760, height: 900 });
      expect(
        (await backlog.boundingBox())?.height,
        "a line whose parts fit should be one line high",
      ).toBe(oneLine);
      for (const width of [390, 375, 360]) {
        await page.setViewportSize({ width, height: 800 });

        expect(await partsInView(backlog), `Plan the backlog at ${width}`).toEqual({
          parts: ["label", "status", "waiting", "rename-button", "message-button"],
          outside: [],
          cut: [],
        });
        expect(await partsInView(fonts), `Fix fonts at ${width}`).toEqual({
          parts: ["label", "status", "no-docket"],
          outside: [],
          cut: [],
        });
        const short = projectOf(page, "shop").locator(".session-line");
        const button = await short.locator('[data-part="message-button"]').boundingBox();
        expect(button?.height, `the button should be at least 32px high at ${width}`).toBeGreaterThanOrEqual(32);
        expect(
          (await short.boundingBox())?.height,
          `a short line should stay one line, as high as its button, at ${width}`,
        ).toBe(button?.height);
      }
    });

    await test.step("a part longer than a whole line pushes no other part out of view", async () => {
      const reason = "x".repeat(200);
      const name = `Fix fonts ${"and every other one ".repeat(10).trim()}`;
      waits(process.ppid, "s-backlog", "Plan the backlog", reason);
      waits(1, "s-fonts", name, "permission prompt");
      await expect(backlog.locator('[data-part="status"]')).toHaveText(
        `waiting: ${reason}`,
      );
      await expect(fonts.locator('[data-part="label"]')).toHaveText(name);

      for (const width of [390, 375, 360]) {
        await page.setViewportSize({ width, height: 800 });

        expect(await partsInView(backlog), `a long status at ${width}`).toEqual({
          parts: ["label", "status", "waiting", "rename-button", "message-button"],
          outside: [],
          cut: [],
        });
        expect(await partsInView(fonts), `a long name at ${width}`).toEqual({
          parts: ["label", "status", "no-docket"],
          outside: [],
          cut: ["label"],
        });
        expect(
          await fonts
            .locator('[data-part="label"]')
            .evaluate((el) => getComputedStyle(el).textOverflow),
          `a long name should end in an ellipsis at ${width}`,
        ).toBe("ellipsis");
      }
    });

    await test.step("a unit's progress on a phone wraps with nothing cut off", async () => {
      const progress = unitOf(page, "dk-9").locator('[data-part="progress"]');
      const titleRow = (id: string) => unitOf(page, id).locator(".unit-line");
      await page.setViewportSize({ width: 1280, height: 800 });
      await expect(progress).toHaveText(
        "dk-9.2 · 1 of 4 stories done · 26 h 5 min worked · 2 h 5 min waiting on you · no estimate until the next story is done",
      );
      const oneProgressLine = (await progress.boundingBox())?.height;

      await page.setViewportSize({ width: 390, height: 800 });

      expect(
        (await progress.boundingBox())?.height,
        "the progress should wrap at 390",
      ).toBeGreaterThan(oneProgressLine as number);
      const cut = await progress.evaluate((el: HTMLElement) => {
        const unit = el.closest('[data-piece="unit"]') as HTMLElement;
        const box = unit.getBoundingClientRect();
        const r = el.getBoundingClientRect();
        return {
          pastItsUnit: !(
            r.left >= box.left - 0.5 &&
            r.right <= box.right + 0.5 &&
            r.top >= box.top - 0.5 &&
            r.bottom <= box.bottom + 0.5
          ),
          pastTheWindow: box.right > document.documentElement.clientWidth + 0.5,
          sideways: el.scrollWidth > el.clientWidth,
          below: el.scrollHeight > el.clientHeight,
        };
      });
      expect(cut, "nothing of the progress should be cut off at 390").toEqual({
        pastItsUnit: false,
        pastTheWindow: false,
        sideways: false,
        below: false,
      });
      expect(
        (await titleRow("dk-9").boundingBox())?.height,
        "the title's row should stay one line high at 390",
      ).toBe((await titleRow("sh-1").boundingBox())?.height);
    });
  } finally {
    own.stop();
  }
});

test("a marked header and idle line; a message opens and Remove asks at two widths", async ({
  page,
}) => {
  const own = await startWithProjects();
  try {
    await page.goto(`${own.url}/work`);

    for (const [scheme, ink, inkText] of [
      ["light", "rgb(192, 40, 28)", "rgb(17, 17, 17)"],
      ["dark", "rgb(204, 147, 147)", "rgb(220, 220, 204)"],
    ] as const) {
      await test.step(`${scheme} scheme`, async () => {
        await page.emulateMedia({ colorScheme: scheme });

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
      });
    }

    const cwd = join(own.dir, "p", "phone");
    writeFileSync(
      join(own.sessions, `${process.ppid}.json`),
      JSON.stringify({ pid: process.ppid, sessionId: "s-fonts", name: "Fix fonts", cwd }),
    );
    const phone = projectOf(page, "phone");
    const session = phone.locator('[data-piece="work-session"]');
    const status = session.locator('.session-line [data-part="status"]');
    const prompt = session.locator('[data-part="last-prompt"]');
    const response = session.locator('[data-part="last-response"]');
    const remove = session.locator('[data-part="remove"]');
    const long = "x".repeat(200);

    await test.step("a session goes idle: its line shows the mark and both messages, then Remove", async () => {
      // The running session is on the page before its state is posted.
      await expect(session.locator('[data-part="label"]')).toHaveText("Fix fonts");
      // 404 as the session has asked nothing, and docket is on in it from here.
      await page.request.post(`${own.url}/api/sessions/s-fonts/claim`, {
        data: { on: true },
      });
      const posted = await page.request.post(
        `${own.url}/api/sessions/s-fonts/state`,
        {
          data: {
            status: "idle",
            project: cwd,
            lastPrompt: `Make the headings smaller\nAnd the footer ${long}`,
            lastMessage: `Done: the headings are **20 px** now. ${long}`,
          },
        },
      );
      expect(posted.status(), "POST /api/sessions/s-fonts/state should succeed").toBe(200);

      await expect(status).toHaveText(/^idle since \d\d:\d\d$/);
      await expect(prompt).toContainText("Make the headings smaller");
      await expect(response).toContainText("20 px");
      await expect(remove).toHaveText("Remove");
      await expect(phone.locator('[data-part="header"]')).toHaveAttribute("data-blocked", "true");
      await expect(page.locator('[data-piece="tabs"] a[href="/work"]')).toHaveText(
        "Work (1 blocked, 1 idle)",
      );
      const tops: number[] = [];
      for (const part of [status, prompt, response, remove]) {
        tops.push((await part.boundingBox())?.y ?? NaN);
      }
      expect(tops, "the line, the two messages and Remove should read downwards").toEqual(
        [...tops].sort((a, b) => a - b),
      );
    });

    await test.step("the mark is bold and in --error-ink in both schemes", async () => {
      for (const [scheme, ink] of [
        ["light", "rgb(192, 40, 28)"],
        ["dark", "rgb(204, 147, 147)"],
      ] as const) {
        await page.emulateMedia({ colorScheme: scheme });

        expect(
          await status.evaluate((el) => {
            const style = getComputedStyle(el);
            return { color: style.color, weight: style.fontWeight };
          }),
          `the mark in the ${scheme} scheme`,
        ).toEqual({ color: ink, weight: "700" });
      }
    });

    await test.step("a press opens the owner's message", async () => {
      await prompt.locator("summary").click();

      await expect(prompt.locator("details")).toHaveAttribute("open", "");
      await expect(prompt.locator('[data-part="rest"]')).toBeVisible();
    });

    // Whether each is within the window's width and cuts nothing off sideways.
    const whole = async (parts: Locator[]) => {
      const result: boolean[] = [];
      for (const part of parts) {
        result.push(
          await part.evaluate((el) => {
            const r = el.getBoundingClientRect();
            return (
              r.width > 0 &&
              r.left >= -0.5 &&
              r.right <= document.documentElement.clientWidth + 0.5 &&
              el.scrollWidth <= el.clientWidth + 1
            );
          }),
        );
      }
      return result;
    };
    const sideways = () =>
      page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
    const height = async (button: Locator) => (await button.boundingBox())?.height;

    for (const width of [390, 360]) {
      await test.step(`an idle line at ${width}`, async () => {
        await page.setViewportSize({ width, height: 800 });

        expect(await whole([status, prompt, response, remove])).toEqual([true, true, true, true]);
        expect(await sideways(), "the page should not scroll sideways").toBe(0);
        expect(await height(remove), "Remove should be at least 32px high").toBeGreaterThanOrEqual(32);

        await remove.click();
        const question = session.locator('[data-part="remove-question"]');
        const yes = question.getByRole("button", { name: "Yes" });
        const no = question.getByRole("button", { name: "No" });

        expect(await whole([question, yes, no])).toEqual([true, true, true]);
        expect(await height(yes), "Yes should be at least 32px high").toBeGreaterThanOrEqual(32);
        expect(await height(no), "No should be at least 32px high").toBeGreaterThanOrEqual(32);
        await no.click();
        await expect(remove).toBeVisible();
      });
    }
  } finally {
    own.stop();
  }
});
