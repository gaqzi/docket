// Browser tests of the backlog page through a real page, server and a stand-in
// bd on PATH. The first alone proves the wiring from what bd lists in a known
// project, through GET /api/backlog, to the rows of GET /backlog. The second
// presses a project's name line twice: it alone proves that a press on the page
// folds the project and the next one unfolds it. The third types in the field
// "Find by label": it alone proves that the typed words narrow the listed
// beads, that a bead shown only for a match under it is drawn muted, and that
// a single key typed in the field moves no focus. The fourth presses the
// session named on a bead's line: it alone proves the wiring from a session file
// and a work record to that button, and from a press on it to the Work tab, the
// project unfolded and the session's line scrolled into view, and, when the
// line cannot be found, to the Work tab's top and not to where it was left. The
// last two
// set a bead's priority, by key and by tap: they alone prove the wiring from the
// page's choice, through POST /api/beads/{id}/priority, to `bd update` in the
// bead's project and the log. By key: j and k move the focus between beads and
// scroll to it, clear of the bar fixed at the top, a child's row is indented
// under its parent's, p and a digit set the priority, a lost reply is retried
// and applied once, and the bead keeps the focus when it moves to its new place.
// By tap: a press on a
// bead's row focuses it, its priority button and a choice set the priority,
// Enter and Space close the choices with no change, a press on it outside an
// opened bead closes the bead too, and a change not yet sent is kept across a
// reload.
//
// Which beads and projects are listed, their order, shape and failures, and the
// priority request's refusals, resends and project are go test
// (internal/server). A project with no beads, reading the backlog again, opening
// a row's bead, which bead j and k give, the choices' other keys, an epic's
// priority, the current priority chosen again, a refused change, the order of
// queued changes and the threads' changes beside them are elm-test (web/tests),
// as are the tree's order and levels, the fold's rules, and which beads and
// projects the field's words leave, with what is drawn and counted then, and
// which lines name a session, by what name.
// The bead panel's own cases are tested as e2e/page/bead-modal.spec.ts says.

import { test, expect, APIRequestContext, Page } from "@playwright/test";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/bar";
import { alphaListed } from "../helpers/backlog";
import { frames, restingY } from "../helpers/frames";

// The stand-in answers `bd config get issue_prefix` and
// `bd list --json --limit 0` from the files in <cwd>/.fixture, and
// `bd ready --json --limit 0` with no beads. It records each
// `bd update --priority <n> -- <id>` in <cwd>/.fixture/updates and sets that
// priority in the listed bead, which takes one bead to a line.
const standIn = `#!/bin/sh
if [ "$*" = "config get issue_prefix" ]; then
  cat .fixture/prefix
  exit 0
fi
if [ "$*" = "list --json --limit 0" ]; then
  cat .fixture/list.json
  exit 0
fi
if [ "$*" = "ready --json --limit 0" ]; then
  echo '[]'
  exit 0
fi
if [ "$#" = 5 ] && [ "$1 $2 $4" = "update --priority --" ]; then
  echo "$*" >> .fixture/updates
  sed -i "/\\"id\\":\\"$5\\"/s/\\"priority\\":[0-9]/\\"priority\\":$3/" .fixture/list.json
  exit 0
fi
echo "unexpected bd call: $*" >&2
exit 2
`;

const login = {
  id: "al-1",
  title: "Fix the login",
  status: "open",
  priority: 1,
  issue_type: "task",
};
const font = {
  id: "al-2",
  title: "Pick a font",
  status: "in_progress",
  priority: 2,
  issue_type: "task",
};

// A server that knows the project alpha, prefix al, whose bd lists the beads.
type Docket = { server: Server; tmp: string; alpha: string };

async function startDocket(beads: object[]): Promise<Docket> {
  const tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const bin = join(tmp, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "bd"), standIn);
  chmodSync(join(bin, "bd"), 0o755);

  const alpha = join(tmp, "alpha");
  const fixture = join(alpha, ".fixture");
  mkdirSync(fixture, { recursive: true });
  writeFileSync(join(fixture, "prefix"), "al\n");
  const lines = beads.map((bead) => JSON.stringify(bead)).join(",\n");
  writeFileSync(join(fixture, "list.json"), `[${lines}]\n`);

  const server = await startServer([], undefined, {
    PATH: `${bin}:${process.env.PATH}`,
  });

  const posted = await fetch(`${server.url}/api/asks`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      session: "s1",
      project: alpha,
      source: "story-1",
      kind: "story",
      briefing: "the login story",
      asks: [
        {
          question: "Which first?",
          options: ["Login", "Font"],
          recommendation: "Login",
          why: "It is quick.",
        },
      ],
    }),
  });
  expect(posted.status, "POST /api/asks should succeed").toBe(200);
  return { server, tmp, alpha };
}

function stopDocket(docket: Docket | undefined) {
  docket?.server.stop();
  if (docket) rmSync(docket.tmp, { recursive: true, force: true });
}

// The page reads only every 15 s, so the project is waited for before the page
// opens.
async function openBacklog(page: Page, request: APIRequestContext, url: string) {
  await alphaListed(request, url);
  await page.goto(`${url}/backlog`);
}

test.describe("backlog", () => {
  let docket: Docket;

  test.beforeAll(async () => {
    // Listed against priority order, so the page's order is not bd's.
    docket = await startDocket([font, login]);
  });

  test.afterAll(() => {
    stopDocket(docket);
  });

  test("an unclosed bead is listed with its status and priority", async ({
    page,
    request,
  }) => {
    await openBacklog(page, request, docket.server.url);
    const section = page.locator('section[data-piece="backlog-project"]');
    await expect(section.locator('[data-part="name"]')).toHaveText(["alpha"]);
    await expect
      .poll(() =>
        section.locator('[data-part="bead"]').evaluateAll((rows) =>
          rows.map((row) => {
            const text = (part: string) =>
              row.querySelector(`[data-part="${part}"]`)?.textContent;
            return {
              id: text("id"),
              title: text("title"),
              status: text("status"),
              priority: text("priority"),
            };
          }),
        ),
      )
      .toEqual([
        { id: "al-1", title: "Fix the login", status: "open", priority: "P1" },
        {
          id: "al-2",
          title: "Pick a font",
          status: "in_progress",
          priority: "P2",
        },
      ]);
  });

  test("a press on a project's name line folds it and a second unfolds it", async ({
    page,
    request,
  }) => {
    await openBacklog(page, request, docket.server.url);
    const section = page.locator('section[data-piece="backlog-project"]');
    const header = section.locator('button[data-part="header"]');
    const shown = () =>
      section.evaluate((el) => {
        const line = el.querySelector('button[data-part="header"]');
        const text = (part: string) =>
          line?.querySelector(`[data-part="${part}"]`)?.textContent;
        return {
          expanded: line?.getAttribute("aria-expanded"),
          mark: line?.firstElementChild?.textContent,
          name: text("name"),
          count: text("count"),
          beads: Array.from(
            el.querySelectorAll('[data-part="bead"] [data-part="id"]'),
            (id) => id.textContent,
          ),
        };
      });
    const unfolded = {
      expanded: "true",
      mark: "▾",
      name: "alpha",
      count: "2 beads",
      beads: ["al-1", "al-2"],
    };
    await expect.poll(shown).toEqual(unfolded);

    await header.click();

    await expect
      .poll(shown)
      .toEqual({ ...unfolded, expanded: "false", mark: "▸", beads: [] });

    await header.click();

    await expect.poll(shown).toEqual(unfolded);
  });
});

test.describe("a search of the backlog", () => {
  let docket: Docket;

  // al-2 and al-3 are al-1's children. al-2's label with a j keeps it listed
  // once a j is typed after "triage".
  test.beforeAll(async () => {
    docket = await startDocket([
      { ...login, issue_type: "epic", labels: ["area:cart"] },
      { ...font, parent: "al-1", labels: ["area:jobs", "triage"] },
      { ...login, id: "al-3", parent: "al-1", labels: ["area:mail"] },
    ]);
  });

  test.afterAll(() => {
    stopDocket(docket);
  });

  test("words typed in the field leave the beads whose labels hold them", async ({
    page,
    request,
  }) => {
    await openBacklog(page, request, docket.server.url);
    const section = page.locator('section[data-piece="backlog-project"]');
    const listedIds = section.locator('[data-part="id"]');
    const title = (name: string) =>
      section.locator('[data-part="title"]').getByText(name, { exact: true });
    const field = page.getByLabel("Find by label");
    await expect(listedIds).toHaveText(["al-1", "al-3", "al-2"]);

    await expect(field).toBeVisible();
    await field.pressSequentially("triage");

    await expect(listedIds).toHaveText(["al-1", "al-2"]);

    await test.step("a bead shown for a match under it is drawn muted", async () => {
      await expect(title("Fix the login"), "al-1, above the match").toHaveCSS(
        "color",
        "rgb(107, 107, 102)",
      );
      await expect(title("Pick a font"), "al-2, the match").toHaveCSS(
        "color",
        "rgb(17, 17, 17)",
      );
    });

    await test.step("j typed in the field moves no focus", async () => {
      await field.pressSequentially(" j");

      await expect(field).toHaveValue("triage j");
      await expect(listedIds).toHaveText(["al-1", "al-2"]);
      // The page draws on the next frame, after any move the key made.
      await frames(page, 2);
      await expect(section.locator('[data-place="focused"]')).toHaveCount(0);
    });
  });
});

test.describe("the session on a bead's line", () => {
  let docket: Docket;

  // al-1 is in progress in the running session "Cart dispatch", whose record
  // of it is in alpha. The records of abacus and zeta, whose names sort before
  // and after alpha's, put 40 lines above the session's line on the Work tab
  // and 40 below, so that it can be scrolled to any place in the window.
  const session = "s-1a2b3c4d5e";

  test.beforeAll(async () => {
    docket = await startDocket([{ ...login, status: "in_progress" }]);
    writeFileSync(
      join(docket.server.sessions, `${process.pid}.json`),
      JSON.stringify({
        pid: process.pid,
        sessionId: session,
        name: "Cart dispatch",
        cwd: docket.alpha,
      }),
    );
    const records = join(docket.alpha, ".dispatch/cart/work-status");
    mkdirSync(records, { recursive: true });
    const record = (id: string, project: string, of: string) =>
      writeFileSync(
        join(records, id),
        [
          "version: 1",
          `project: ${project}`,
          "title: Cart",
          "standing: working",
          `session: ${of}`,
          `session pid: ${process.pid}`,
          "",
        ].join("\n"),
      );
    record("al-1", docket.alpha, session);
    for (let n = 1; n <= 40; n++) {
      record(`ab-${n}`, "/p/abacus", "s-abacus");
      record(`ze-${n}`, "/p/zeta", "s-zeta");
    }
  });

  test.afterAll(() => {
    stopDocket(docket);
  });

  test("a press on it goes to the session's line on the Work tab", async ({
    page,
    request,
  }) => {
    await alphaListed(request, docket.server.url);
    await page.goto(`${docket.server.url}/work`);
    const alpha = page.locator('#work [data-piece="work-project"]', {
      has: page.locator('[data-part="header"] [data-part="name"]', {
        hasText: /^alpha$/,
      }),
    });
    const sessionLine = alpha.locator('[data-piece="work-session"]', {
      hasText: "Cart dispatch",
    });
    await expect(sessionLine).toBeVisible();
    await expect(
      sessionLine,
      "the session's line should start out of view",
    ).not.toBeInViewport();
    await alpha.locator('[data-part="header"]').click();
    await expect(alpha).toHaveAttribute("data-state", "folded");
    // Left at its top, so that only the jump to the line brings it into view.
    await page.evaluate(() => window.scrollTo(0, 0));
    const tabs = page.locator('[data-piece="tabs"]');
    await tabs.getByRole("link", { name: "Backlog" }).click();

    const named = page.getByRole("button", {
      name: "Cart dispatch, on the Work tab",
    });
    await expect(named).toHaveText("Cart dispatch");
    await named.click();

    await expect(tabs.locator('[aria-current="page"]')).toHaveText("Work");
    await expect(alpha).toHaveAttribute("data-state", "unfolded");
    const line = page.locator(
      `[data-piece="work-session"][id="work-line/alpha/${session}"]`,
    );
    await expect(line).toBeInViewport();
    // Read once the page rests, when no later scroll can still move the line.
    await restingY(page);
    const bottom = await barBottom(page);
    const place = await line
      .locator(".session-line")
      .evaluate((el, under) => {
        const box = el.getBoundingClientRect();
        return {
          underTheBar: box.top < under - 0.5,
          belowTheWindow: box.bottom > window.innerHeight + 0.5,
        };
      }, bottom);
    expect(place, "the session's line should stay in view").toEqual({
      underTheBar: false,
      belowTheWindow: false,
    });

    await test.step("when the line has gone, the Work tab is shown from its top", async () => {
      expect(
        await page.evaluate(() => window.scrollY),
        "Work should be left scrolled down",
      ).toBeGreaterThan(0);
      await tabs.getByRole("link", { name: "Backlog" }).click();
      await expect(named).toBeVisible();
      // The button and the line are drawn from one board, so the page cannot be
      // given one without the other: the lookup of the line by its id, which the
      // jump makes, finds nothing instead.
      await page.evaluate((gone) => {
        const find = document.getElementById.bind(document);
        document.getElementById = (id) => (id === gone ? null : find(id));
      }, `work-line/alpha/${session}`);

      await named.click();

      await expect(tabs.locator('[aria-current="page"]')).toHaveText("Work");
      await expect(line).toHaveCount(1);
      // A return to where Work was left comes a frame or more after the press.
      expect(await restingY(page), "Work's scroll").toBe(0);
    });
  });
});

test.describe("a bead's priority", () => {
  let docket: Docket;

  // al-1 is listed after al-2 until its priority is al-2's or above. al-3 is
  // al-1's child, so it stays below al-1 wherever al-1 goes.
  test.beforeEach(async () => {
    docket = await startDocket([
      { ...login, priority: 2 },
      { ...font, priority: 1 },
      { ...login, id: "al-3", title: "Check the logout", priority: 2, parent: "al-1" },
    ]);
  });

  test.afterEach(() => {
    stopDocket(docket);
  });

  const bead = (page: Page, id: string) =>
    page.locator('[data-part="bead"]').filter({
      has: page.locator('[data-part="id"]', { hasText: new RegExp(`^${id}$`) }),
    });

  const listedIds = (page: Page) => page.locator('[data-part="bead"] [data-part="id"]');

  const bdUpdates = () => {
    try {
      return readFileSync(join(docket.alpha, ".fixture", "updates"), "utf8").trim().split("\n");
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code === "ENOENT") return [];
      throw err;
    }
  };

  const prioritizedInLog = () =>
    readFileSync(docket.server.log, "utf8")
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line))
      .filter((line) => line.action === "bead.prioritized")
      .map((line) => line.data);

  const priorityRequest = /\/api\/beads\/al-1\/priority(\?|$)/;

  test("p and a number set the focused bead's priority", async ({ page, request }) => {
    let attempts = 0;
    let lose = () => {};
    const lost = new Promise<void>((done) => (lose = done));
    let release = () => {};
    const released = new Promise<void>((done) => (release = done));
    const resent: { status: number; body: unknown }[] = [];
    await page.context().route(priorityRequest, async (route) => {
      attempts += 1;
      if (attempts === 1) {
        // Held so that the mark is read before the server has the change.
        await lost;
        await route.fetch();
        await route.abort();
        return;
      }
      // Held so that the mark is read before the page hears of the change.
      await released;
      const response = await route.fetch();
      resent.push({ status: response.status(), body: await response.json() });
      await route.fulfill({ response });
    });
    await openBacklog(page, request, docket.server.url);
    const row = bead(page, "al-1");
    const priority = row.locator('[data-part="priority"]');
    const unsent = row.locator('[data-part="unsent"]');
    const choices = row.locator('[data-part="choices"]');
    await expect(listedIds(page)).toHaveText(["al-2", "al-1", "al-3"]);

    await test.step("j and k move the focus between beads, scrolled into view", async () => {
      // Room over the beads so that they start below a 200 px window, and room
      // under them so that the page can scroll them above it.
      await page.setViewportSize({ width: 1000, height: 200 });
      await page.evaluate(() => {
        document.querySelector<HTMLElement>('[data-piece="backlog-project"]')!.style.marginTop = "300px";
        document.body.style.paddingBottom = "1000px";
      });
      await expect(row).not.toBeInViewport();

      await page.keyboard.press("j");
      await expect(bead(page, "al-2")).toHaveAttribute("data-place", "focused");
      await page.keyboard.press("j");
      await expect(row).toHaveAttribute("data-place", "focused");
      await expect(bead(page, "al-2")).toHaveAttribute("data-place", "none");
      await page.keyboard.press("k");
      await expect(bead(page, "al-2")).toHaveAttribute("data-place", "focused");
      await page.keyboard.press("j");
      await expect(row).toHaveAttribute("data-place", "focused");
      await expect(row).toBeInViewport({ ratio: 1 });
      const bottom = await barBottom(page);
      const top = (id: string) => bead(page, id).evaluate((el) => el.getBoundingClientRect().top);
      await expect
        .poll(() => top("al-1"), { message: "al-1 should clear the bar" })
        .toBeGreaterThanOrEqual(bottom - 0.5);

      const above = await bead(page, "al-2").evaluate((el) => {
        window.scrollBy(0, el.getBoundingClientRect().bottom + 10);
        return el.getBoundingClientRect().bottom;
      });
      expect(above, "al-2 should be above the window").toBeLessThanOrEqual(0);
      const from = await restingY(page, 10);
      await page.evaluate(() => {
        const seen: number[] = [];
        Object.assign(window, { seen });
        window.addEventListener("scroll", () => seen.push(window.scrollY));
      });
      await page.keyboard.press("k");

      await expect(bead(page, "al-2")).toHaveAttribute("data-place", "focused");
      await expect
        .poll(() => top("al-2"), { message: "al-2 should clear the bar" })
        .toBeGreaterThanOrEqual(bottom - 0.5);
      await expect(bead(page, "al-2")).toBeInViewport({ ratio: 1 });
      const to = await restingY(page);
      const seen = await page.evaluate(() => (window as unknown as { seen: number[] }).seen);
      expect(
        seen.filter((y) => y > Math.min(from, to) && y < Math.max(from, to)),
        "k should go straight to al-2, with no glide",
      ).toEqual([]);
      await page.keyboard.press("j");
      await expect(row).toHaveAttribute("data-place", "focused");
    });

    await test.step("a child is indented under its parent, and j goes over it", async () => {
      const left = (id: string) =>
        bead(page, id)
          .getByRole("checkbox")
          .evaluate((el) => el.getBoundingClientRect().left);
      const indent = async () => (await left("al-3")) - (await left("al-1"));
      expect(await indent(), "al-3's checkbox, right of al-1's").toBeCloseTo(24, 0);
      for (const [width, px] of [[600, 16], [601, 24]]) {
        await page.setViewportSize({ width, height: 200 });
        expect(await indent(), `the indent in a window ${width} px wide`).toBeCloseTo(px, 0);
      }
      await page.setViewportSize({ width: 1000, height: 200 });

      await page.keyboard.press("j");
      await expect(bead(page, "al-3")).toHaveAttribute("data-place", "focused");
      await page.keyboard.press("k");
      await expect(row).toHaveAttribute("data-place", "focused");
    });

    await page.keyboard.press("p");

    await expect(choices.getByRole("button")).toHaveText(["0", "1", "2", "3", "4"]);
    await expect(choices.locator('[aria-current="true"]')).toHaveText(["2"]);

    await page.keyboard.press("1");

    await expect(choices).toHaveCount(0);
    await expect(priority).toHaveText("P1");
    await expect(unsent).toHaveText("Not sent yet");

    await test.step("a dropped connection still sets the priority once", async () => {
      lose();
      await expect.poll(() => attempts, { message: "the change should be sent again" }).toBe(2);
      await expect(unsent).toHaveText("Not sent yet");

      release();

      await expect(unsent).toHaveCount(0);
      expect(resent, "the server's reply to the resend").toEqual([{ status: 200, body: {} }]);
      expect(bdUpdates(), "bd update ran once, in alpha").toEqual(["update --priority 1 -- al-1"]);
      expect(prioritizedInLog(), "one bead.prioritized line").toEqual([
        expect.objectContaining({ id: "al-1", project: docket.alpha, priority: 1 }),
      ]);
    });

    await test.step("the bead takes its new place and keeps the focus", async () => {
      // Well under the 15 s between reads: the confirmed change itself moves it.
      await expect(listedIds(page)).toHaveText(["al-1", "al-3", "al-2"], { timeout: 2_000 });
      await expect(priority).toHaveText("P1");
      await expect(row).toHaveAttribute("data-place", "focused");
    });
  });

  test("a press on the priority and then on a choice sets it", async ({ page, request }) => {
    let failing = true;
    let attempts = 0;
    await page.context().route(priorityRequest, (route) => {
      attempts += 1;
      return failing ? route.abort() : route.continue();
    });
    await openBacklog(page, request, docket.server.url);
    const row = bead(page, "al-1");
    const priority = row.locator('[data-part="priority"]');
    const unsent = row.locator('[data-part="unsent"]');
    const choices = row.locator('[data-part="choices"]');

    await test.step("a press on a bead's row focuses it", async () => {
      await row.locator('[data-part="title"]').click();
      await expect(row).toHaveAttribute("data-place", "focused");
    });

    await test.step("Enter and Space close choices opened by a press, and do nothing else", async () => {
      for (const key of ["Enter", "Space"]) {
        await row.getByRole("button", { name: "P2", exact: true }).click();
        await expect(choices).toHaveCount(1);

        await page.keyboard.press(key);
        // The page draws on the next frame, after any press the key itself made.
        await frames(page, 2);

        await expect(choices, `the choices after ${key}`).toHaveCount(0);
        await expect(priority).toHaveText("P2");
        await expect(unsent).toHaveCount(0);
        expect(attempts, `changes sent after ${key}`).toBe(0);
      }
    });

    await test.step("a press on the priority outside an opened bead closes it and shows the choices", async () => {
      const panel = page.locator('[data-piece="bead-panel"]');
      await bead(page, "al-2").locator('[data-part="id"]').getByText("al-2").click();
      await expect(panel).toHaveCount(1);

      await row.getByRole("button", { name: "P2", exact: true }).click();

      await expect(panel).toHaveCount(0);
      await expect(choices).toHaveCount(1);
    });

    await choices.getByRole("button", { name: "0", exact: true }).click();

    await expect(choices).toHaveCount(0);
    await expect(priority).toHaveText("P0");
    await expect(unsent).toHaveText("Not sent yet");

    await test.step("a change not yet sent is kept across a reload and sent again", async () => {
      // A second attempt comes after a wait, long after the change is stored.
      await expect.poll(() => attempts, { message: "the change should be sent again" }).toBeGreaterThan(1);

      await page.reload();

      await expect(priority).toHaveText("P0");
      await expect(unsent).toHaveText("Not sent yet");
      expect(bdUpdates(), "nothing has reached the server").toEqual([]);

      failing = false;

      // The wait before the next attempt may have grown to several seconds.
      await expect(unsent).toHaveCount(0, { timeout: 15_000 });
      await expect(priority).toHaveText("P0");
      expect(bdUpdates(), "bd update ran once, in alpha").toEqual(["update --priority 0 -- al-1"]);
      expect(prioritizedInLog(), "one bead.prioritized line").toEqual([
        expect.objectContaining({ id: "al-1", project: docket.alpha, priority: 0 }),
      ]);
    });
  });
});
