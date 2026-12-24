// Browser test of switching between the Threads, Work and Backlog tabs. It
// alone proves what only a browser shows of the switch: a typed answer still in
// its field after a trip to the backlog, the address with Back and Forward, the
// address when a tab leaves a report reopened on Backlog and Back to it, each
// tab's scroll position, kept across a reload, and left alone when a list
// shorter on return grows again, the tabs on one line at 375 pixels, a pick
// not yet sent kept across a reload of /backlog and sent from there, a click
// outside a bead opened on Work or Backlog, and a glide left for Backlog.
//
// The tabs' links, counts and current mark, which clicks are left to the
// browser, the keys and the key list on Work and Backlog, what each tab shows,
// when the backlog is read, and reports are tested in web/tests. A pressed
// notification showing Threads is a step of notifications.spec.ts, what Work
// lists is work.spec.ts, and what the backlog lists is backlog.spec.ts.

import {
  test,
  expect,
  APIRequestContext,
  Page,
} from "@playwright/test";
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
import { Server, startServer } from "./server";

test.use({ viewport: { width: 1280, height: 600 } });

// The stand-in bd of backlog.spec.ts.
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
echo "unexpected bd call: $*" >&2
exit 2
`;

let server: Server;
let tmp: string;

const ask = (question: string, why: string) => ({
  question,
  options: ["8080", "9090"],
  recommendation: "8080",
  why,
});

// Tall enough that one card's thread is more than a window.
const long = "MMMMMMM ".repeat(500);

const post = async (
  request: APIRequestContext,
  asks: ReturnType<typeof ask>[],
) => {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: join(tmp, "alpha"),
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks,
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
};

// Every tab is made several windows tall, so each can be left scrolled.
test.beforeEach(async ({ request }) => {
  tmp = mkdtempSync(join(tmpdir(), "docket-tabs-"));
  const bin = join(tmp, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "bd"), standIn);
  chmodSync(join(bin, "bd"), 0o755);
  const alpha = join(tmp, "alpha");
  mkdirSync(join(alpha, ".fixture"), { recursive: true });
  writeFileSync(join(alpha, ".fixture", "prefix"), "al\n");
  writeFileSync(
    join(alpha, ".fixture", "list.json"),
    JSON.stringify(
      Array.from({ length: 80 }, (_, n) => ({
        id: `al-${n + 1}`,
        title: `Bead ${n + 1}`,
        status: "open",
        priority: 2,
        issue_type: "task",
      })),
    ),
  );
  server = await startServer([], undefined, {
    PATH: `${bin}:${process.env.PATH}`,
  });

  // The units Work lists, under one running session. The first is blocked on the
  // owner, so the Work tab has its longest name.
  writeFileSync(
    join(server.sessions, `${process.pid}.json`),
    JSON.stringify({
      pid: process.pid,
      sessionId: "s-work",
      name: "Docket dispatch",
      cwd: alpha,
    }),
  );
  const records = join(alpha, ".dispatch/tabs/work-status");
  mkdirSync(records, { recursive: true });
  for (let n = 1; n <= 80; n++) {
    writeFileSync(
      join(records, `al-${n}`),
      [
        "version: 1",
        `project: ${alpha}`,
        `title: Unit ${n}`,
        ...(n === 1
          ? ["standing: blocked", "waiting on: human"]
          : ["standing: working"]),
        "session: s-work",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );
  }

  await post(request, [
    ask("Which port?", "It is the simplest."),
    ask("Which host?", long),
    ask("Which user?", long),
  ]);
  // The project is known once its prefix is looked up, which runs in the
  // background.
  await expect
    .poll(
      async () => {
        const reply = await request.get(`${server.url}/api/backlog`);
        const body: { projects: { name: string }[] } = await reply.json();
        return body.projects.map((project) => project.name);
      },
      { message: "GET /api/backlog should list alpha" },
    )
    .toEqual(["alpha"]);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

const tabs = (page: Page) => page.locator('[data-piece="tabs"]');
const threadsTab = (page: Page) =>
  tabs(page).getByRole("link", { name: /^Threads( \(\d+\))?$/ });
const workTab = (page: Page) =>
  tabs(page).getByRole("link", { name: /^Work( \(\d+ blocked\))?$/ });
const backlogTab = (page: Page) =>
  tabs(page).getByRole("link", { name: /^Backlog( \(\d+ ready\))?$/ });
const thread = (page: Page) => page.locator("#card-c1");
const field = (page: Page) => thread(page).getByRole("textbox");
const beads = (page: Page) =>
  page.locator('section[data-piece="backlog-project"]');

// What the page shows of where the owner is.
const where = async (page: Page) => ({
  path: new URL(page.url()).pathname + new URL(page.url()).search,
  current: (
    await tabs(page).locator('a[aria-current="page"]').allTextContents()
  ).map((name) => name.replace(/ \(\d+( blocked| ready)?\)$/, "")),
  threads: await thread(page).isVisible(),
  work: await page.locator("#work").isVisible(),
  backlog: await beads(page).isVisible(),
});

const onThreads = {
  path: "/",
  current: ["Threads"],
  threads: true,
  work: false,
  backlog: false,
};
const onWork = {
  path: "/work",
  current: ["Work"],
  threads: false,
  work: true,
  backlog: false,
};
const onBacklog = {
  path: "/backlog",
  current: ["Backlog"],
  threads: false,
  work: false,
  backlog: true,
};

// A report filed while Backlog showed, reopened.
const onReopened = { ...onBacklog, path: "/?report=r1" };

const shows = (page: Page, expected: typeof onThreads) =>
  expect.poll(() => where(page)).toEqual(expected);

const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

// Resolves once that many more frames have been drawn.
const frames = (page: Page, count: number) =>
  page.evaluate(
    (count) =>
      new Promise<void>((done) => {
        const next = (left: number) =>
          left === 0 ? done() : requestAnimationFrame(() => next(left - 1));
        next(count);
      }),
    count,
  );

// The furthest down the page can be scrolled.
const bottom = (page: Page) =>
  page.evaluate(
    () => document.documentElement.scrollHeight - window.innerHeight,
  );

const scrollTo = async (page: Page, y: number) => {
  await page.evaluate((to) => window.scrollTo(0, to), y);
  expect(await scrollY(page), "the page should be tall enough").toBe(y);
};

// The answers in the server's log, by card.
const answeredInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "card.answered")
    .map((line) => line.data.card);

test("the owner switches between the threads, Work and the backlog by tab", async ({
  page,
  request,
}) => {
  await page.goto(`${server.url}/`);
  await shows(page, onThreads);

  await test.step("a typed answer survives a trip to the backlog", async () => {
    await field(page).fill("4747");
    const read = page.waitForRequest(
      (request) => new URL(request.url()).pathname === "/api/backlog",
      // Well inside the 15 s between the backlog page's reads.
      { timeout: 5_000 },
    );

    await backlogTab(page).click();

    await read;
    await shows(page, onBacklog);
    await threadsTab(page).click();
    await shows(page, onThreads);
    await expect(field(page)).toHaveValue("4747");
  });

  await test.step("Back returns to the threads and Forward to the backlog", async () => {
    await backlogTab(page).click();
    await shows(page, onBacklog);

    await page.goBack();
    await shows(page, onThreads);

    await page.goForward();
    await shows(page, onBacklog);
  });

  await test.step("a tab leaves a report reopened on Backlog, and Back returns to it", async () => {
    await page.keyboard.press("~");
    await page.locator("#report-text").fill("the backlog is hard to scan");
    await page.locator("#report-text").press("Enter");
    await expect(page.locator("#report-notice")).toHaveText("Filed r1");
    await page.goto(`${server.url}/?report=r1`);
    await shows(page, onReopened);

    await threadsTab(page).click();
    await shows(page, onThreads);

    await page.goBack();
    await shows(page, onReopened);

    await workTab(page).click();
    await shows(page, onWork);
    await page.goBack();
    await shows(page, onReopened);

    await backlogTab(page).click();
    await shows(page, onBacklog);
  });

  await test.step("a tab opens where the owner left it, a first visit at the top", async () => {
    await page.goto(`${server.url}/`);
    await shows(page, onThreads);
    await scrollTo(page, 500);
    // A click raised on the link does not first scroll it into view, which
    // would change the position the owner leaves.
    await backlogTab(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await expect.poll(() => scrollY(page)).toBe(0);

    await scrollTo(page, 900);
    await threadsTab(page).dispatchEvent("click");
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);

    await backlogTab(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await expect.poll(() => scrollY(page)).toBe(900);

    await page.goBack();
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);

    await page.reload();
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);
    await backlogTab(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await expect.poll(() => scrollY(page)).toBe(900);

    await page.reload();
    await shows(page, onBacklog);
    await expect.poll(() => scrollY(page)).toBe(900);
    await page.goBack();
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);

    // Threads is left at its end and is shorter on the return.
    const left = await bottom(page);
    await scrollTo(page, left);
    await backlogTab(page).dispatchEvent("click");
    await shows(page, onBacklog);
    const withdrawn = await request.post(
      `${server.url}/api/sessions/s1/withdraw`,
      { data: { cards: ["c3"] } },
    );
    expect(withdrawn.status(), "POST withdraw should succeed").toBe(200);
    await expect(threadsTab(page)).toHaveText("Threads (2)");
    await threadsTab(page).dispatchEvent("click");
    await shows(page, onThreads);
    await expect(page.locator("#card-c3")).toHaveCount(0);
    const end = await bottom(page);
    expect(end, "the list should be shorter").toBeLessThan(left);
    await expect.poll(() => scrollY(page)).toBe(end);

    await post(request, [ask("Which path?", long)]);
    await expect(page.locator("#card-c4")).toContainText("Which path?");
    expect(
      await bottom(page),
      "the list should reach the old position again",
    ).toBeGreaterThanOrEqual(left);
    // A resize is observed before the next frame is painted.
    await page.evaluate(
      () =>
        new Promise((painted) =>
          requestAnimationFrame(() => requestAnimationFrame(painted)),
        ),
    );
    expect(await scrollY(page), "the page should not move").toBe(end);
  });

  await test.step("Work has its own address and keeps its place", async () => {
    await page.goto(`${server.url}/`);
    await shows(page, onThreads);
    await scrollTo(page, 500);
    await workTab(page).dispatchEvent("click");
    await shows(page, onWork);
    await expect.poll(() => scrollY(page)).toBe(0);

    await scrollTo(page, 700);
    await threadsTab(page).dispatchEvent("click");
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);
    await workTab(page).dispatchEvent("click");
    await shows(page, onWork);
    await expect.poll(() => scrollY(page)).toBe(700);

    await page.reload();
    await shows(page, onWork);
    await expect.poll(() => scrollY(page)).toBe(700);
    await page.goBack();
    await shows(page, onThreads);
    await page.goForward();
    await shows(page, onWork);
  });

  await test.step("the tabs fit on one line at 375 px wide", async () => {
    await page.setViewportSize({ width: 375, height: 800 });

    const layout = await tabs(page)
      .getByRole("link")
      .evaluateAll((links) => {
        const boxes = links.map((link) => link.getBoundingClientRect());
        return {
          // A link is a flex item, one box however its label wraps, so its
          // lines are counted by its height.
          linesPerTab: links.map((link, n) => {
            const style = getComputedStyle(link);
            const around = [
              style.paddingTop,
              style.paddingBottom,
              style.borderTopWidth,
              style.borderBottomWidth,
            ].reduce((sum, width) => sum + parseFloat(width), 0);
            return Math.round(
              (boxes[n].height - around) / parseFloat(style.lineHeight),
            );
          }),
          rows: new Set(boxes.map((box) => Math.round(box.top))).size,
          inside: boxes.every(
            (box) => box.left >= 0 && box.right <= window.innerWidth,
          ),
        };
      });
    expect(layout).toEqual({ linesPerTab: [1, 1, 1], rows: 1, inside: true });
    await page.setViewportSize({ width: 1280, height: 600 });
  });

  await test.step("a pick not yet sent when /backlog is reloaded is sent once", async () => {
    await page.goto(`${server.url}/`);
    await page.route("**/api/cards/c1/answer", (route) => route.abort());
    await thread(page)
      .getByRole("button", { name: "8080 (suggested)" })
      .click();
    await backlogTab(page).click();
    await shows(page, onBacklog);

    await page.reload();

    await shows(page, onBacklog);
    const sync = page.locator('[data-piece="sync"]');
    await expect(sync).toBeVisible();
    expect(answeredInLog(), "nothing is sent yet").toEqual([]);
    await page.unroute("**/api/cards/c1/answer");
    await expect(sync).toHaveCount(0);
    expect(answeredInLog(), "one card.answered line for c1").toEqual(["c1"]);
  });

  await test.step("a click outside a bead opened on Work or Backlog closes it and still does what it did", async () => {
    const panel = page.locator('[data-piece="bead-panel"]');
    const unitBead = (id: string) =>
      page.locator('#work [data-part="id"]').getByText(id, { exact: true });
    await page.goto(`${server.url}/work`);
    await unitBead("al-2").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-2");

    await unitBead("al-3").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-3");

    await backlogTab(page).click();
    await shows(page, onBacklog);
    await expect(panel).toHaveCount(0);

    await page.goto(`${server.url}/backlog`);
    const bead = (id: string) => beads(page).getByText(id, { exact: true });
    await bead("al-1").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-1");

    await bead("al-2").click();
    await expect(panel.locator('[data-part="id"]')).toHaveText("al-2");

    await threadsTab(page).click();
    await shows(page, onThreads);
    await expect(panel).toHaveCount(0);
  });

  await test.step("a glide left for Backlog is over there, and Threads returns to where it was left", async () => {
    await post(request, [ask("Which shell?", long), ask("Which editor?", long)]);
    await expect(page.locator("#card-c6")).toContainText("Which editor?");
    await backlogTab(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await scrollTo(page, 300);
    await threadsTab(page).dispatchEvent("click");
    await shows(page, onThreads);
    await page.keyboard.press("j");
    await expect(page.locator("#card-c2")).toHaveAttribute(
      "data-place",
      "focused",
    );
    await frames(page, 30);
    await scrollTo(page, await bottom(page));
    // The tab is clicked from inside the page once the glide up to c4 is well
    // on its way.
    await page.evaluate(() => {
      const start = window.scrollY;
      const leave = () => {
        if (start - window.scrollY < 300) return;
        window.removeEventListener("scroll", leave);
        Object.assign(window, {
          leftAt: window.scrollY,
          short: document.getElementById("card-c4")!.getBoundingClientRect().top,
        });
        document
          .querySelector<HTMLElement>('[data-piece="tabs"] a[href="/backlog"]')!
          .click();
      };
      window.addEventListener("scroll", leave);
    });

    await page.keyboard.press("a");

    await shows(page, onBacklog);
    const { leftAt, short } = await page.evaluate(() => {
      const { leftAt, short } = window as unknown as {
        leftAt: number;
        short: number;
      };
      return { leftAt, short };
    });
    expect(short, "c4 should still be short of its place").toBeLessThan(-1);
    await frames(page, 30);
    expect(await scrollY(page), "Backlog should not move").toBe(300);
    await page.evaluate(() =>
      window.addEventListener(
        "wheel",
        (e) =>
          setTimeout(() =>
            Object.assign(window, { wheelTaken: e.defaultPrevented }),
          ),
        { once: true, passive: true },
      ),
    );
    await page.mouse.move(640, 400);
    await page.mouse.wheel(0, 50);
    const wheelTaken = await page.waitForFunction(() => {
      const { wheelTaken } = window as unknown as { wheelTaken?: boolean };
      return wheelTaken === undefined ? false : { wheelTaken };
    });
    expect(
      await wheelTaken.jsonValue(),
      "the wheel on Backlog should be the browser's, as with no glide under way",
    ).toEqual({ wheelTaken: false });
    await threadsTab(page).dispatchEvent("click");
    await shows(page, onThreads);
    await frames(page, 30);
    expect(
      await scrollY(page),
      "Threads should be where it was left, and stay there",
    ).toBe(leftAt);
  });
});
