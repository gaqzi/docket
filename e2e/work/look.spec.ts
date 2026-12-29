// How Work looks: its lines, its widths, what wraps on a phone, that a
// project that waits for you is marked, in light and dark, and that each
// session stands as one block: its name, what starts under it and the line
// down its left side, in a wide window and on a phone's width.
// The cases: the Elm and Go tests of work.

import { test, expect, Locator, Page } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { outOfReach } from "../helpers/connection";
import { Server, startServer } from "../helpers/docket";
import { box, sidewaysBy } from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import {
  closeTabOn, lastPromptOn, lastResponseOn, questionWords, removeOn, removeQuestion, renameButtonIn, saidBy,
} from "../sessions/you";
import {
  boxField, lineDownTheLeft, messageBox, messageButton, messageOn, messageRefused,
  messageText, messageUnsent, projectInWork, sessionInWork, sessionRow,
  sessionStatus,
  unitInWork, unitTitle,
} from "./you";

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
    const docket = projectInWork(page, "docket");

    await test.step("a long unit title", async () => {
      const short = await unitInWork(page, "dk-1").getByRole("button").boundingBox();
      const tall = await unitInWork(page, "dk-5").getByRole("button").boundingBox();
      expect(tall?.height, "a long title should not make the line taller").toBe(
        short?.height,
      );
      const titleOf = (id: string) =>
        unitInWork(page, id).locator("[data-part=title]");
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

      const short = await projectInWork(page, "shop")
        .locator('[data-part="header"]')
        .boundingBox();
      const header = projectInWork(page, long).locator('[data-part="header"]');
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
      const line = projectInWork(page, "shop").locator(".session-line");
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
      projectInWork(page, "phone")
        .locator(".session-line")
        .filter({ hasText: label });
    const backlog = lineOf("Plan the backlog");
    const fonts = lineOf("Fix fonts");
    const oneLine = (
      await projectInWork(page, "shop").locator(".session-line").boundingBox()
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
        const short = projectInWork(page, "shop").locator(".session-line");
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
      const progress = unitInWork(page, "dk-9").locator('[data-part="progress"]');
      const titleRow = (id: string) => unitInWork(page, id).locator(".unit-line");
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

test("a project that waits for you is marked, in light and dark", async ({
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

        const marked = await projectInWork(page, "docket").evaluate((piece) => {
          const header = piece.querySelector('[data-part="header"]') as HTMLElement;
          const name = header.querySelector('[data-part="name"]') as HTMLElement;
          const s = getComputedStyle(header);
          return {
            name: getComputedStyle(name).color,
            bar: { width: s.borderLeftWidth, style: s.borderLeftStyle, color: s.borderLeftColor },
          };
        });
        const plain = await projectInWork(page, "shop").evaluate((piece) => {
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
  } finally {
    own.stop();
  }
});

// Project shop: s1 "calm-otter-1a2b", busy, with unit sh-12 working; s2
// "brave-finch-3c4d", idle, with your last message and its last reply; and s3
// "quiet-heron-5e6f", waiting, with nothing under its name.
async function startWithShop(): Promise<Server> {
  const own = await startServer();
  const cwd = join(own.dir, "p", "shop");
  for (const [pid, sessionId, name, status] of [
    [process.pid, "s1", "calm-otter-1a2b", "busy"],
    [process.ppid, "s2", "brave-finch-3c4d", "idle"],
    [1, "s3", "quiet-heron-5e6f", "waiting"],
  ] as const) {
    writeSessionFile(own.sessions, { pid, sessionId, name, cwd, status });
  }
  const records = join(cwd, ".dispatch/fold/work-status");
  mkdirSync(records, { recursive: true });
  writeFileSync(
    join(records, "sh-12"),
    [
      "version: 1",
      `project: ${cwd}`,
      "title: Checkout",
      "standing: working",
      "session: s1",
      `session pid: ${process.pid}`,
      "",
    ].join("\n"),
  );
  await session(own.url, "s1", cwd).goesBusy();
  await session(own.url, "s2", cwd).goesIdle({ lastPrompt: "Make the headings smaller", lastMessage: "Done." });
  await session(own.url, "s3", cwd).waits("permission prompt");
  return own;
}

const colourAndWeight = (part: Locator) =>
  part.evaluate((el) => {
    const s = getComputedStyle(el);
    return { color: s.color, weight: s.fontWeight };
  });

// Each part starts where the unit does, and that is further in than the names.
async function expectOneIndent(unit: Locator, names: Locator[], parts: Record<string, Locator>, when: string) {
  const indent = (await box(unit)).left;
  for (const name of names) {
    expect.soft(indent, `a unit should start further in than a name ${when}`).toBeGreaterThan(
      (await box(name)).left + 1,
    );
  }
  for (const [what, part] of Object.entries(parts)) {
    expect.soft((await box(part)).left, `${what} should start where a unit does ${when}`).toBeCloseTo(indent, 0);
  }
}

// A line runs down the left of the session, from its name to the last of what
// belongs to it.
async function expectLineBeside(place: Locator, name: Locator, things: Locator[], who: string) {
  const line = await lineDownTheLeft(place);
  expect.soft(line.width, `${who} should have a line down its left`).toBeGreaterThanOrEqual(1);
  expect.soft(line.style, `the line of ${who} should be unbroken`).toBe("solid");
  expect.soft(line.color, `the line of ${who} should be in --rule`).toBe("rgb(216, 216, 212)");
  const beside = await box(place);
  const own = await box(name);
  expect.soft(own.left, `the line should be left of the name of ${who}`).toBeGreaterThanOrEqual(
    beside.left + line.width,
  );
  expect.soft(beside.top, `the line of ${who} should start by its name`).toBeLessThanOrEqual(own.top + 0.5);
  for (const thing of things) {
    expect.soft(beside.bottom, `the line of ${who} should reach its last thing`).toBeGreaterThanOrEqual(
      (await box(thing)).bottom - 0.5,
    );
  }
}

test("each session on Work stands as one block", async ({ browser }) => {
  const own = await startWithShop();
  // Without the service worker, so that page.route sees the page's requests.
  const context = await browser.newContext({ serviceWorkers: "block" });
  try {
    const page = await context.newPage();
    // Docket offers Close tab only for a tab it started itself, so the page is
    // told here that s2's can be closed.
    await page.route(
      (url) => url.pathname === "/api/snapshot",
      async (route) => {
        const reply = await route.fetch();
        if (reply.status() !== 200) return route.fulfill({ response: reply });
        const snapshot = await reply.json();
        for (const s of snapshot.sessions) if (s.session === "s2") s.closable = true;
        await route.fulfill({ response: reply, json: snapshot });
      },
    );
    await outOfReach(page, "**/api/sessions/s2/message");
    // The page sends no blank message, so s1's is blanked on its way for docket
    // to refuse it.
    await page.route("**/api/sessions/s1/message", (route) =>
      route.continue({ postData: JSON.stringify({ ...route.request().postDataJSON(), text: " " }) }),
    );
    await page.goto(`${own.url}/work`);

    const busy = sessionInWork(page, "calm-otter-1a2b");
    const idle = sessionInWork(page, "brave-finch-3c4d");
    const bare = sessionInWork(page, "quiet-heron-5e6f");
    const nameOf = (place: Locator) => place.locator('[data-part="label"]');
    const names = [busy, idle, bare].map(nameOf);
    const unit = unitInWork(page, "sh-12");
    const message = messageOn(idle);
    const refused = messageOn(busy);
    const field = boxField(messageBox(idle));
    const close = closeTabOn(idle);
    const remove = removeOn(idle);
    const question = removeQuestion(idle);
    const widths = [1280, 390];

    await test.step("a refused message stands under the busy session", async () => {
      await messageButton(busy).click();
      await boxField(messageBox(busy)).fill("Run the linter");
      await boxField(messageBox(busy)).press("Enter");
      await expect(messageRefused(refused)).toHaveText("Not sent: text must not be blank");
    });

    await test.step("a message not sent yet and an open message box stand under the idle session", async () => {
      await messageButton(idle).click();
      await field.fill("Continue with the tests");
      await field.press("Enter");
      await expect(messageUnsent(message)).toHaveText("Not sent yet");
      await messageButton(idle).click();
      await expect(field).toBeVisible();
      await expect(close).toBeVisible();
      await expect(remove).toBeVisible();
    });

    await test.step("a name is bold and in the ink of a unit's title, the rest of its line as before", async () => {
      expect((await colourAndWeight(unitTitle(unit))).color, "a unit's title should be in --ink").toBe(
        "rgb(17, 17, 17)",
      );
      for (const name of names) {
        expect.soft(await colourAndWeight(name), "a name should be bold and in --ink").toEqual({
          color: "rgb(17, 17, 17)",
          weight: "700",
        });
      }
      const muted = { color: "rgb(107, 107, 102)", weight: "400" };
      const marked = { color: "rgb(192, 40, 28)", weight: "700" };
      for (const [what, part, look] of [
        ["a busy status", sessionStatus(sessionRow(busy)), muted],
        ["the Rename button", renameButtonIn(sessionRow(busy)), muted],
        ["the Message button", messageButton(busy), muted],
        ["idle since", sessionStatus(sessionRow(idle)), marked],
        ["a waiting status", sessionStatus(sessionRow(bare)), marked],
      ] as const) {
        expect.soft(await colourAndWeight(part), `${what} should keep its look`).toEqual(look);
      }
    });

    for (const width of widths) {
      await test.step(`at ${width} wide, what belongs to a session starts at one indent`, async () => {
        await page.setViewportSize({ width, height: 900 });

        await expectOneIndent(
          unit,
          names,
          {
            '"You:"': saidBy(lastPromptOn(idle)),
            '"Session:"': saidBy(lastResponseOn(idle)),
            "a message not sent yet": messageText(message),
            "a refused message": messageText(refused),
            "why it was refused": messageRefused(refused),
            "the message box": field,
            "Close tab": close,
            Remove: remove,
          },
          `at ${width}`,
        );
      });

      await test.step(`at ${width} wide, a line runs down each session, with a gap before the next`, async () => {
        await expectLineBeside(busy, nameOf(busy), [unit], "a session with a unit");
        await expectLineBeside(idle, nameOf(idle), [message, field, close, remove], "a session with messages");
        await expectLineBeside(bare, nameOf(bare), [sessionRow(bare)], "a session with nothing under it");
        const row = await box(sessionRow(bare));
        expect.soft(
          (await box(bare)).bottom - row.bottom,
          "the line of a session with nothing under its name should end by its name",
        ).toBeLessThan(row.bottom - row.top);

        const blocks = [await box(busy), await box(idle), await box(bare)];
        const [first, second, third] = blocks.sort((a, b) => a.top - b.top);
        expect.soft(second.top - first.bottom, "the first two lines should have a gap").toBeGreaterThan(1);
        expect.soft(third.top - second.bottom, "the last two lines should have a gap").toBeGreaterThan(1);
        expect(await sidewaysBy(page), `the page should not scroll sideways at ${width}`).toBe(0);
      });
    }

    await test.step("the question of a remove starts at the same indent", async () => {
      await remove.click();
      await expect(question).toBeVisible();
      for (const width of widths) {
        await page.setViewportSize({ width, height: 900 });

        await expectOneIndent(unit, names, { "the question of a remove": questionWords(question) }, `at ${width}`);
      }
    });
  } finally {
    await context.close();
    own.stop();
  }
});
