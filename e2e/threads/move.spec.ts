// That you move between threads, stacks and fields and see where you land, that
// what you type in a field stays text, and where the page says to start.
// The cases: the Elm and Go tests of threads.

import { test, expect, Locator, Page } from "@playwright/test";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { Server, linesInLog, startServer } from "../helpers/docket";
import { rexStandIn } from "../helpers/rex";
import { session } from "../helpers/session";
import { bar, barBottom, clearOfTheLine, frames, keyList, outlineBelow, sectionLinks, stacksLine, whollyInView } from "../helpers/screen";
import {
  activeLabel, briefing, firstOption, notSentLine, option, park, sessionMark, sessionName, stack, startHereTag, thread,
  typingTag, whileElsewhere, whileOn, whilePickAnswered, whileTypeAnswered, whileTypingIn,
} from "./you";

let server: Server;
const servers: Server[] = [];

async function start(args: string[] = []) {
  server = await startServer(args);
  servers.push(server);
}

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Asks of a session, each with the first of its options suggested.
const ask = (
  id: string,
  source: string,
  asks: { question: string; options?: string[]; why?: string }[],
  briefing = "the next step",
  project = "/work/shop",
) =>
  session(server.url, id, project).asks(
    asks.map((ask) => ({ options: ["yes", "no"], why: "It is the simplest.", ...ask })),
    { source, briefing },
  );

// A server with one stack of three threads, c1 to c3.
async function startWithThree() {
  await start();
  await ask(
    "s1",
    "story-1",
    ["Which port?", "Which title?", "Keep the flag?"].map((question) => ({ question })),
  );
}

async function open(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Keep the flag?")).toHaveCount(1);
}

test("you move onto a briefing, and one below the window comes into view", async ({ page }) => {
  await startWithThree();
  await ask("s2", "story-2", [{ question: "Which index?" }], "Search is next.", "/work/till");
  const first = briefing(page).filter({ hasText: "the next step" });
  const later = briefing(page).filter({ hasText: "Search is next." });
  const port = thread(page, "Which port?");
  const look = (of: Locator) =>
    of.evaluate((el) => {
      const s = getComputedStyle(el);
      return [s.backgroundColor, s.color, s.outlineStyle, s.outlineWidth, s.outlineColor];
    });

  await page.setViewportSize({ width: 1000, height: 500 });
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Which index?")).toHaveCount(1);

  await page.keyboard.press("j");

  await expect(whileOn(first)).toHaveCount(1);
  const activeBriefing = await look(first);

  await page.keyboard.press("j");

  await expect(whileOn(port)).toHaveCount(1);
  expect(activeBriefing, "an active briefing should look as the thread you are on does").toEqual(await look(port));
  await expect(later).not.toBeInViewport();

  await page.keyboard.press("l");

  await expect(whileOn(later)).toHaveCount(1);
  await expect.poll(() => whollyInView(later), { message: "the briefing should be wholly in view" }).toBe(true);
  await expect.poll(() => clearOfTheLine(later), { message: "the briefing should be clear of the line at the bottom" }).toBe(true);
});

test("you go to the next thread and back, clear of the bar", async ({ page }) => {
  await startWithThree();
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");

  await open(page);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(port)).toHaveCount(1);
  await test.step("the thread you are on shows its outline below it, above the next thread", async () => {
    const { seen, want } = await outlineBelow(page, "c1", 2);
    expect(seen, "both rows under c1 should be its outline, not c2's ground").toEqual([want, want]);
  });

  await page.keyboard.press("j");

  await expect(whileOn(title)).toHaveCount(1);
  await expect(whileElsewhere(port)).toHaveCount(1);

  await page.keyboard.press("k");

  await expect(whileOn(port)).toHaveCount(1);

  await test.step("you go to a thread below the window, and it scrolls into view", async () => {
    await page.setViewportSize({ width: 1000, height: 300 });
    await expect(flag).not.toBeInViewport();

    await page.keyboard.press("j");
    await page.keyboard.press("j");

    await expect(whileOn(flag)).toHaveCount(1);
    await expect(flag).toBeInViewport();
  });

  // Nine threads for the steps on the bar. c9 is taller than the window.
  await ask(
    "s1",
    "story-2",
    Array.from({ length: 6 }, (_, i) => ({
      question: `Which one, ${i + 4}?`,
      why: i === 5 ? "MMMMMMM ".repeat(500) : "It is the simplest.",
    })),
    "the step after",
  );
  const numbered = (n: number) => thread(page, `Which one, ${n}?`);
  await expect(numbered(9)).toHaveCount(1);
  await page.setViewportSize({ width: 1000, height: 600 });

  const rect = (target: Locator) =>
    target.evaluate((el) => {
      const r = el.getBoundingClientRect();
      return { top: r.top, bottom: r.bottom, height: r.height };
    });

  await test.step("you scroll to the end, and the bar stays at the window's top over the threads while the stacks line leaves the view", async () => {
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));

    await expect(bar(page)).toBeVisible();
    expect((await rect(bar(page))).top, "the bar's top").toBe(0);
    await expect(sectionLinks(page)).toHaveText(["Threads (9)", "Work", "Backlog (0 ready)", "Feed", "Trends"]);
    await expect(bar(page).getByRole("button", { name: "Report", exact: true })).toBeInViewport();
    await expect(stacksLine(page)).not.toBeInViewport();
    await expect(bar(page), "the bar's ground is solid").toHaveCSS("background-color", /^rgb\(/);
    const through = await bar(page).evaluate((el) => {
      const r = el.getBoundingClientRect();
      return [2, r.width / 2, r.width - 2].filter(
        (x) => !el.contains(document.elementFromPoint(x, r.top + r.height / 2)),
      );
    });
    expect(through, "where a thread lies over the bar").toEqual([]);
  });

  await test.step("you go to a thread taller than the room under the bar, and its top is at the bar's bottom", async () => {
    // One press more than the threads, for the briefing over story-2.
    for (let n = 3; n <= 9; n++) await page.keyboard.press("j");

    await expect(whileOn(numbered(9))).toHaveCount(1);
    const bottom = await barBottom(page);
    expect((await rect(numbered(9))).height, "c9 should not fit under the bar").toBeGreaterThan(600 - bottom);
    await expect
      .poll(async () => Math.abs((await rect(numbered(9))).top - bottom), {
        message: "c9's top should be at the bar's bottom",
      })
      .toBeLessThanOrEqual(1);
  });

  // With you on thread `from` and it at the window's top, k moves to thread
  // `to` above it.
  const kClearsBar = async (from: number, to: number) => {
    await numbered(from).evaluate((el) => window.scrollBy(0, Math.ceil(el.getBoundingClientRect().top)));
    expect((await rect(numbered(to))).bottom, `c${to} should be above the window`).toBeLessThanOrEqual(0);

    await page.keyboard.press("k");

    await expect(whileOn(numbered(to))).toHaveCount(1);
    await expect
      .poll(() => whollyInView(numbered(to)), { message: `c${to} should be in view, clear of the bar` })
      .toBe(true);
  };

  await test.step("you go back to a thread above the window, and it is clear of the bar", () => kClearsBar(9, 8));

  await test.step("you go back at 800 px, and the thread is clear of the taller bar", async () => {
    const wide = await barBottom(page);
    await page.setViewportSize({ width: 800, height: 600 });
    expect(await barBottom(page), "the bar should be taller than at 1000 px").toBeGreaterThan(wide);

    await kClearsBar(8, 7);

    await page.setViewportSize({ width: 1000, height: 600 });
  });

  await test.step("you Shift+Tab to a field out of view, and it is clear of the bar", async () => {
    const field = numbered(4).getByRole("textbox");
    for (const from of ["above the window", "behind the bar"]) {
      await test.step(from, async () => {
        const bottom = await barBottom(page);
        // Focus the control after the field, then put the field out of view.
        await field.evaluate((el, from) => {
          const all = Array.from(
            document.querySelectorAll<HTMLElement>("a[href], button:not([disabled]), textarea, input, summary"),
          );
          all[all.indexOf(el as HTMLElement) + 1].focus({ preventScroll: true });
          const r = el.getBoundingClientRect();
          window.scrollBy(0, from === "behind the bar" ? r.top - 2 : r.bottom + 20);
        }, from);
        const hidden = await rect(field);
        expect(hidden.top, "the field should start under the bar or higher").toBeLessThan(bottom);

        await page.keyboard.press("Shift+Tab");

        await expect(field).toBeFocused();
        await expect
          .poll(async () => (await rect(field)).top, { message: "the field's top should clear the bar" })
          .toBeGreaterThanOrEqual(bottom - 0.5);
      });
    }
  });
});

test("letters typed in a field are text, not keys", async ({ page }) => {
  await startWithThree();
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");
  const requests: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && /\/(send|undo)$/.test(r.url())) requests.push(r.url());
  });
  await open(page);
  // With c1 answered, u would undo it and S would send it, and from c2 both
  // j and k have a thread to move to.
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await page.keyboard.press("a");
  await expect(whilePickAnswered(port)).toHaveCount(1);
  await expect(whileOn(title)).toHaveCount(1);
  await page.keyboard.press("t");
  await expect(whileTypingIn(title)).toHaveCount(1);
  // c1's unsent line moves c2 up as it leaves, so read the outline after it.
  await expect(notSentLine(port)).toHaveCount(0);
  await test.step("the thread you type in shows its outline below it, above the next thread", async () => {
    const { seen, want } = await outlineBelow(page, "c2", 1);
    expect(seen, "the row under c2 should be its outline, not c3's ground").toEqual([want]);
  });
  const field = title.getByRole("textbox");

  const typed = async (keys: string, value: string) => {
    await page.keyboard.type(keys);
    await expect(field).toHaveValue(value);
    await expect(whileTypingIn(title)).toHaveCount(1);
  };

  await test.step("you type j and k", () => typed("jk", "jk"));
  await test.step("you type S", () => typed("S", "jkS"));
  await test.step("you type u", () => typed("u", "jkSu"));
  await test.step("you type ?, and no key list opens", async () => {
    await typed("?", "jkSu?");
    await expect(keyList(page)).toHaveCount(0);
  });

  // Enter answers c2, which comes after any request a typed key would have sent.
  await page.keyboard.press("Enter");
  await expect(whileTypeAnswered(title)).toHaveCount(1);
  expect(requests, "no send and no undo should reach the server").toEqual([]);
  expect(await session(server.url, "s1", "/work/shop").takes(), "s1 should have nothing sent").toBeUndefined();
  await expect(whilePickAnswered(port)).toHaveCount(1);

  await test.step("you go into a field and are typing, and you leave it and are not", async () => {
    await expect(whileOn(flag)).toHaveCount(1);

    await flag.getByRole("textbox").focus();

    await expect(whileTypingIn(flag)).toHaveCount(1);
    await expect(typingTag(flag)).toHaveText("Typing");

    await option(flag, "no").focus();

    await expect(whileOn(flag)).toHaveCount(1);
    await expect(typingTag(flag)).toHaveCount(0);
  });
});

test("you go from stack to stack", async ({ page }) => {
  await start();
  await ask("s1", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?" },
  ]);
  await ask("s2", "post-7", [{ question: "Ship it?" }]);
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const ship = thread(page, "Ship it?");

  await page.goto(`${server.url}/`);
  await expect(ship).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(title)).toHaveCount(1);

  await test.step("you press l, and are on a thread of the next stack", async () => {
    await page.keyboard.press("l");
    await page.keyboard.press("j");

    await expect(whileOn(ship)).toHaveCount(1);
    await expect(whileElsewhere(title)).toHaveCount(1);
  });

  await test.step("you press h, and are on the first thread of the stack before", async () => {
    await page.keyboard.press("h");
    await page.keyboard.press("j");

    await expect(whileOn(port)).toHaveCount(1);
    await expect(whileElsewhere(ship)).toHaveCount(1);
  });
});

// The picks and parks in the server's log, in the order they stand in it.
const kept = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "card.answered" || line.action === "card.later")
    .map((line) => `${line.action} ${line.data.card}`);

// With nothing open in the first stack, after a pick and a park the server kept
// and a later session's ask.
test("the first open thread is where to start", async ({ page }) => {
  await start();
  await ask("s1", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?" },
  ]);
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const logs = thread(page, "Keep the logs?");

  await page.goto(`${server.url}/`);
  await firstOption(port).click();
  await expect(port).toContainText("Answered");
  await park(title);
  await expect(title).toContainText("parked");
  // The page shows both before it has stored them, and it drops each from
  // storage once the server has it, so the server's log is what to wait on.
  await expect
    .poll(kept, { message: "the pick and the park should be kept before the reload" })
    .toEqual(["card.answered c1", "card.later c2"]);
  await ask("s2", "story-2", [{ question: "Keep the logs?" }]);

  await page.goto(`${server.url}/`);

  await expect(logs).toHaveCount(1);
  await expect(startHereTag(logs)).toHaveText("Start here");
  await expect(startHereTag(page)).toHaveCount(1);
});

test.describe(() => {
  // Short enough that the threads of one session push the next stack out of the
  // window.
  test.use({ viewport: { width: 1280, height: 600 } });

  const replaced = "s-claude-1";
  const successor = "s-claude-2";
  const working = "s-working";

  let tmp: string;
  let project: string;

  // A docket with a stand-in rex (-rex) and a project folder of its own
  // (-workspace). The stand-in's recorded arguments are all there is of rex: no
  // test runs rex or claude.
  test.beforeEach(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-mark-"));
    const workspace = join(tmp, "workspace");
    project = join(workspace, "docket");
    mkdirSync(project, { recursive: true });
    await start(["-rex", rexStandIn(join(tmp, "rex")), "-workspace", workspace]);
  });

  test.afterEach(() => {
    for (const s of servers.splice(0)) s.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  test("you follow \"replaced by\" to the new session's stack, and stay on your thread", async ({
    page,
    request,
  }) => {
    const post = async (path: string, data: object, headers: Record<string, string> = {}) => {
      const posted = await request.post(`${server.url}${path}`, { headers, data });
      expect(posted.status(), `POST ${path} should succeed`).toBe(200);
      return posted.json();
    };
    const askIn = (id: string, questions: string[]) =>
      ask(id, "story-1", questions.map((question) => ({ question })), "the next step", project);

    // A session docket started, which reported in, was told to land and wrote
    // its hand-off, so that docket opens a successor and replaces it.
    const { token: tabLabel } = await post(
      "/api/sessions/start",
      { project: "docket", mode: "auto", prompt: "fix the flaky test" },
      { "Docket-Page": "setup", "Docket-Change": "setup:s1" },
    );
    await post(`/api/sessions/${replaced}/started`, { tab: tabLabel });
    await post(`/api/sessions/${replaced}/land`, {});
    const handOvers = join(dirname(server.log), "handovers");
    mkdirSync(handOvers, { recursive: true });
    writeFileSync(join(handOvers, `${replaced}.md`), "Carry on with the test.\nEND OF HANDOVER\n");
    // The server looks for the hand-off every 2 s.
    const replacedLine = () => linesInLog(server, "session.replaced")[0];
    await expect
      .poll(replacedLine, { message: "the session should be replaced", timeout: 10_000 })
      .toBeTruthy();
    // Posted before the successor reports in, so that these threads stand
    // between the two stacks. A session has a stack only while it has a thread,
    // so the replaced one asks too, after the thread you will be on.
    await askIn(working, ["Which port?", "Which title?", "Which name?", "Which colour?"]);
    await askIn(replaced, ["Was the flag kept?"]);
    await post(`/api/sessions/${successor}/started`, { tab: replacedLine().data.tab });
    await askIn(successor, ["Keep the flag?"]);

    const mark = sessionMark(stack(page, replaced));
    const link = mark.getByRole("button", { name: successor, exact: true });
    const successorTop = sessionName(stack(page, successor));
    const yours = thread(page, "Which port?");
    const expectYouAreStillOnYourThread = async () => {
      // The page focuses in the frame after it asks; let any such frame pass.
      await frames(page, 2);
      await expect(whileOn(yours)).toHaveCount(1);
      await expect(activeLabel(stack(page, working))).toHaveText("active");
      await expect(activeLabel(stack(page, successor))).toHaveCount(0);
    };

    // toBeInViewport does not see that the fixed bar covers what is under it.
    const expectBelowTheBar = async () => {
      const bottom = await barBottom(page);
      expect((await successorTop.boundingBox())!.y, "the successor's stack should be below the bar").toBeGreaterThanOrEqual(bottom);
    };

    await page.goto(`${server.url}/`);
    await yours.getByRole("button", { name: "yes (suggested)" }).focus();
    await expect(whileOn(yours)).toHaveCount(1);

    await test.step("you click the new session's name, and its stack scrolls into view", async () => {
      await expect(mark).toHaveText(`replaced by ${successor}`);
      await expect(successorTop).not.toBeInViewport();
      // As tall as Send, for a finger.
      expect((await link.boundingBox())!.height, "the link as tall as Send").toBeGreaterThanOrEqual(44);

      await link.click();

      await expect(successorTop).toBeInViewport({ ratio: 1 });
      await expectBelowTheBar();
      await expectYouAreStillOnYourThread();
    });

    await test.step("you press Enter on the new session's name, and its stack scrolls into view", async () => {
      await page.evaluate(() => window.scrollTo(0, 0));
      await expect(successorTop).not.toBeInViewport();
      await link.focus();

      await page.keyboard.press("Enter");

      await expect(successorTop).toBeInViewport({ ratio: 1 });
      await expectBelowTheBar();
      await expectYouAreStillOnYourThread();
    });
  });
});
