// That going between the sections, by name and with Back and Forward, keeps what you typed and where
// you had scrolled, and that a reload keeps where you had scrolled and a pick not yet sent.
// The cases: the Elm and Go tests of page.

import { test, expect, Page } from "@playwright/test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { outOfReach } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { bdStandIn, projectKnown, writeProject } from "../helpers/project";
import {
  backlogProjects, currentSection, feedSection, filedLine, frames, reportField, sectionLink, syncLine, workSection,
} from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { pick, thread, whileOn } from "../threads/you";
import { pressOnceScrolledUp } from "./you";

test.use({ viewport: { width: 1280, height: 600 } });

let server: Server;
let tmp: string;
// The session that asks, and the ids of its first three threads.
let s1: ReturnType<typeof session>;
let first: string[];

const ask = (question: string, why: string) => ({
  question,
  options: ["8080", "9090"],
  recommendation: "8080",
  why,
});

// Tall enough that one thread is more than a window.
const long = "MMMMMMM ".repeat(500);

// Every section is made several windows tall, so each can be left scrolled.
test.beforeEach(async ({ request }) => {
  tmp = mkdtempSync(join(tmpdir(), "docket-sections-"));
  const { PATH } = bdStandIn(tmp);
  const alpha = join(tmp, "alpha");
  writeProject(
    alpha,
    "al",
    Array.from({ length: 80 }, (_, n) => ({
      id: `al-${n + 1}`,
      title: `Bead ${n + 1}`,
      status: "open",
      priority: 2,
      issue_type: "task",
    })),
  );
  server = await startServer([], undefined, { PATH });

  // The units Work lists, under one running session.
  writeSessionFile(server.sessions, { pid: process.pid, sessionId: "s-work", name: "Docket dispatch", cwd: alpha });
  const records = join(alpha, ".dispatch/sections/work-status");
  mkdirSync(records, { recursive: true });
  for (let n = 1; n <= 80; n++) {
    writeFileSync(
      join(records, `al-${n}`),
      [
        "version: 1",
        `project: ${alpha}`,
        `title: Unit ${n}`,
        "standing: working",
        "session: s-work",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );
  }

  s1 = session(server.url, "s1", alpha);
  first = await s1.asks([
    ask("Which port?", "It is the simplest."),
    ask("Which host?", long),
    ask("Which user?", long),
  ]);
  await projectKnown(request, server.url, "alpha");
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

const threadsLink = (page: Page) => sectionLink(page, "Threads");
const workLink = (page: Page) => sectionLink(page, "Work");
const backlogLink = (page: Page) => sectionLink(page, "Backlog");
const feedLink = (page: Page) => sectionLink(page, "Feed");
const port = (page: Page) => thread(page, "Which port?");
const field = (page: Page) => port(page).getByRole("textbox");

// What the page shows of where the owner is.
const where = async (page: Page) => ({
  path: new URL(page.url()).pathname + new URL(page.url()).search,
  current: (
    await currentSection(page).allTextContents()
  ).map((name) => name.replace(/ \(\d+( blocked| ready)?\)$/, "")),
  threads: await port(page).isVisible(),
  work: await workSection(page).isVisible(),
  backlog: await backlogProjects(page).isVisible(),
  feed: await feedSection(page).isVisible(),
});

const onThreads = {
  path: "/",
  current: ["Threads"],
  threads: true,
  work: false,
  backlog: false,
  feed: false,
};
const onWork = {
  path: "/work",
  current: ["Work"],
  threads: false,
  work: true,
  backlog: false,
  feed: false,
};
const onBacklog = {
  path: "/backlog",
  current: ["Backlog"],
  threads: false,
  work: false,
  backlog: true,
  feed: false,
};
const onFeed = {
  path: "/feed",
  current: ["Feed"],
  threads: false,
  work: false,
  backlog: false,
  feed: true,
};

// A report filed while Backlog showed, reopened.
const onReopened = { ...onBacklog, path: "/?report=r1" };

const shows = (page: Page, expected: typeof onThreads) =>
  expect.poll(() => where(page)).toEqual(expected);

const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

// The furthest down the page can be scrolled.
const bottom = (page: Page) =>
  page.evaluate(
    () => document.documentElement.scrollHeight - window.innerHeight,
  );

const scrollTo = async (page: Page, y: number) => {
  await page.evaluate((to) => window.scrollTo(0, to), y);
  expect(await scrollY(page), "the page should be tall enough").toBe(y);
};

// The answers in the server's log, by the thread's id.
const answeredInLog = () => linesInLog(server, "card.answered").map((line) => line.data.card);

test("you go between the sections, and each is as you left it", { tag: "@long" }, async ({
  page,
  request,
}) => {
  await page.goto(`${server.url}/`);
  await shows(page, onThreads);

  await test.step("you go to the backlog and back, and your typed answer is still there", async () => {
    await field(page).fill("4747");
    const read = page.waitForRequest(
      (request) => new URL(request.url()).pathname === "/api/backlog",
      // Well inside the 15 s between the backlog page's reads.
      { timeout: 5_000 },
    );

    await backlogLink(page).click();

    await read;
    await shows(page, onBacklog);
    await threadsLink(page).click();
    await shows(page, onThreads);
    await expect(field(page)).toHaveValue("4747");
  });

  await test.step("Back returns to the threads and Forward to the backlog", async () => {
    await backlogLink(page).click();
    await shows(page, onBacklog);

    await page.goBack();
    await shows(page, onThreads);

    await page.goForward();
    await shows(page, onBacklog);
  });

  await test.step("you leave a report reopened on Backlog by a section's name, and Back returns to it", async () => {
    await page.keyboard.press("~");
    await reportField(page).fill("the backlog is hard to scan");
    await reportField(page).press("Enter");
    await expect(filedLine(page)).toHaveText("Filed r1");
    await page.goto(`${server.url}/?report=r1`);
    await shows(page, onReopened);

    await threadsLink(page).click();
    await shows(page, onThreads);

    await page.goBack();
    await shows(page, onReopened);

    await workLink(page).click();
    await shows(page, onWork);
    await page.goBack();
    await shows(page, onReopened);

    await backlogLink(page).click();
    await shows(page, onBacklog);
  });

  await test.step("each section opens where you left it, a first visit at the top", async () => {
    await page.goto(`${server.url}/`);
    await shows(page, onThreads);
    await scrollTo(page, 500);
    // A click raised on the link does not first scroll it into view, which
    // would change the position you leave.
    await backlogLink(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await expect.poll(() => scrollY(page)).toBe(0);

    await scrollTo(page, 900);
    await threadsLink(page).dispatchEvent("click");
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);

    await backlogLink(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await expect.poll(() => scrollY(page)).toBe(900);

    await page.goBack();
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);

    await page.reload();
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);
    await backlogLink(page).dispatchEvent("click");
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
    await backlogLink(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await s1.withdraws(first[2]);
    await expect(threadsLink(page)).toHaveText("Threads (2)");
    await threadsLink(page).dispatchEvent("click");
    await shows(page, onThreads);
    await expect(thread(page, "Which user?")).toHaveCount(0);
    const end = await bottom(page);
    expect(end, "the list should be shorter").toBeLessThan(left);
    await expect.poll(() => scrollY(page)).toBe(end);

    await s1.asks([ask("Which path?", long)]);
    await expect(thread(page, "Which path?")).toBeVisible();
    expect(
      await bottom(page),
      "the list should reach the old position again",
    ).toBeGreaterThanOrEqual(left);
    await frames(page, 2);
    expect(await scrollY(page), "the page should not move").toBe(end);
  });

  await test.step("Work has its own address and keeps its place", async () => {
    await page.goto(`${server.url}/`);
    await shows(page, onThreads);
    await scrollTo(page, 500);
    await workLink(page).dispatchEvent("click");
    await shows(page, onWork);
    await expect.poll(() => scrollY(page)).toBe(0);

    await scrollTo(page, 700);
    await threadsLink(page).dispatchEvent("click");
    await shows(page, onThreads);
    await expect.poll(() => scrollY(page)).toBe(500);
    await workLink(page).dispatchEvent("click");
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

  await test.step("Feed has its own address", async () => {
    await page.goto(`${server.url}/`);
    await shows(page, onThreads);
    await feedLink(page).click();
    await shows(page, onFeed);

    await page.reload();
    await shows(page, onFeed);
    await page.goBack();
    await shows(page, onThreads);
  });

  await test.step("a pick not yet sent when you reload /backlog is sent once", async () => {
    await page.goto(`${server.url}/`);
    const reachDocket = await outOfReach(page, `**/api/threads/${first[0]}/answer`);
    await pick(port(page), "8080 (suggested)");
    await backlogLink(page).click();
    await shows(page, onBacklog);

    await page.reload();

    await shows(page, onBacklog);
    const sync = syncLine(page);
    await expect(sync).toBeVisible();
    expect(answeredInLog(), "nothing is sent yet").toEqual([]);
    await reachDocket();
    await expect(sync).toHaveCount(0);
    expect(answeredInLog(), "one card.answered line, for Which port?").toEqual([first[0]]);
  });

  await test.step("a glide left for Backlog is over there, and Threads returns to where it was left", async () => {
    await threadsLink(page).click();
    await shows(page, onThreads);
    await s1.asks([ask("Which shell?", long), ask("Which editor?", long)]);
    await expect(thread(page, "Which editor?")).toBeVisible();
    await backlogLink(page).dispatchEvent("click");
    await shows(page, onBacklog);
    await scrollTo(page, 300);
    await threadsLink(page).dispatchEvent("click");
    await shows(page, onThreads);
    await page.keyboard.press("j");
    await expect(whileOn(thread(page, "Which host?"))).toHaveCount(1);
    await frames(page, 30);
    await scrollTo(page, await bottom(page));
    // Backlog is pressed from inside the page once the glide up to "Which path?"
    // is well on its way.
    const whereLeft = await pressOnceScrolledUp(page, 300, backlogLink(page), thread(page, "Which path?"));

    await page.keyboard.press("a");

    await shows(page, onBacklog);
    const { leftAt, short } = await whereLeft();
    expect(short, "Which path? should still be short of its place").toBeLessThan(-1);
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
    await threadsLink(page).dispatchEvent("click");
    await shows(page, onThreads);
    await frames(page, 30);
    expect(
      await scrollY(page),
      "Threads should be where it was left, and stay there",
    ).toBe(leftAt);
  });
});
