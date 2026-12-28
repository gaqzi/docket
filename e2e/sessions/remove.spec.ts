// That a session you remove stays away, over a reload before docket has the
// remove too, and that an idle session's line shows its last messages and asks
// before it is removed, whole on a phone.
// The cases: the Elm and Go tests of sessions.

import { test, expect, Locator } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { outOfReach } from "../helpers/connection";
import { linesInLog, Server, startServer } from "../helpers/docket";
import { sectionLink, sidewaysBy } from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { answerElsewhere, detail, detailToggle, removedLines, stack, thread } from "../threads/you";
import {
  projectHeader,
  projectInWork,
  projectsInWork,
  sessionNames,
  sessionRow,
  sessionsIn,
  sessionStatus,
  whileBlocked,
} from "../work/you";
import {
  lastPromptOn,
  lastResponseOn,
  notSent,
  refusals,
  removeOn,
  removeQuestion,
  restOf,
} from "./you";

let server: Server;

const removedInLog = () => linesInLog(server, "session.removed").map((line) => line.data.session);

test.beforeEach(async () => {
  server = await startServer();
});

// Session s1 has one thread open and one answered, not sent. Session s2 is there
// so that the page shows when it has drawn the threads.
async function askInTwoSessions() {
  const ask = (id: string, questions: string[]) =>
    session(server.url, id, "/work/shop").asks(
      questions.map((question) => ({ question, options: ["yes", "no"], why: "It is the simplest." })),
    );
  const [, title] = await ask("s1", ["Which port?", "Which title?"]);
  await ask("s2", ["Which name?"]);
  await answerElsewhere(server.url, title, "yes");
}

test.afterEach(() => {
  server?.stop();
});

test("you remove a session, and its stack stays away", async ({ page }) => {
  await askInTwoSessions();
  const reachAgain = await outOfReach(page, "**/api/sessions/s1/remove");
  await page.goto(`${server.url}/`);
  const s1 = stack(page, "s1");
  const removed = removedLines(page);
  const unsent = notSent(page);

  await test.step("you press Remove and Yes, and the stack goes before docket has the remove", async () => {
    await s1.getByRole("button", { name: "Remove", exact: true }).click();

    const question = removeQuestion(s1);
    await expect(question).toContainText("Remove s1 from the docket?");
    await question.getByRole("button", { name: "Yes", exact: true }).click();

    await expect(s1).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");
  });

  await test.step("you reload before it is sent, and the stack stays away", async () => {
    await page.reload();

    await expect(stack(page, "s2")).toBeVisible();
    await expect(s1).toHaveCount(0);
    await expect(thread(page, "Which port?").or(thread(page, "Which title?"))).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");
    expect(removedInLog(), "docket should not have the remove yet").toEqual([]);
  });

  await test.step("it is sent once docket can be reached again", async () => {
    await reachAgain();

    // The wait before the next attempt may have grown to several seconds.
    await expect(unsent).toHaveCount(0, { timeout: 15_000 });
    await expect(s1).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(refusals(page)).toHaveCount(0);
    expect(removedInLog(), "one session.removed line for s1").toEqual(["s1"]);
  });
});

test("an idle session shows its last messages, and asks before Remove", { tag: "@long" }, async ({
  page,
}) => {
  // Units in two projects, one of them blocked, which Work's link counts beside
  // the idle session. All five units stay, though no check names dk-1, dk-2,
  // dk-4 or sh-1: their lines are part of what could make the whole page scroll
  // sideways, which the "on a phone" steps check.
  const docket = join(server.dir, "p", "docket");
  writeSessionFile(server.sessions, {
    pid: process.pid,
    sessionId: "s-1a2b3c4d5e",
    name: "Docket dispatch",
    cwd: docket,
  });
  const records = join(docket, ".dispatch/fold/work-status");
  mkdirSync(records, { recursive: true });
  for (const [id, project, title, ...lines] of [
    ["dk-1", "/p/docket", "Style guide", "standing: working"],
    ["dk-2", "/p/docket", "Report drop area", "standing: done", "branch: worktree-dk-2"],
    ["dk-3", "/p/docket", "Fold control", "standing: blocked", "waiting on: human"],
    ["dk-4", "/p/docket", "Lanes", "standing: working"],
    ["sh-1", "/p/shop", "Checkout", "standing: working"],
  ]) {
    writeFileSync(
      join(records, id),
      [
        "version: 1",
        `project: ${project}`,
        `title: ${title}`,
        ...lines,
        "session: s-1a2b3c4d5e",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );
  }
  const cwd = join(server.dir, "p", "phone");
  await page.goto(`${server.url}/work`);
  // Written once the page has drawn, so that the session reaches an open page.
  await projectsInWork(page).first().waitFor();
  writeSessionFile(server.sessions, { pid: process.ppid, sessionId: "s-fonts", name: "Fix fonts", cwd });
  const phone = projectInWork(page, "phone");
  const place = sessionsIn(phone);
  const status = sessionStatus(sessionRow(place));
  const prompt = lastPromptOn(place);
  const response = lastResponseOn(place);
  const remove = removeOn(place);
  const long = "x".repeat(200);

  await test.step("your session goes idle, and you see the mark, both messages and then Remove", async () => {
    // The running session is on the page before its state is posted.
    await expect(sessionNames(phone)).toHaveText("Fix fonts");
    // 404 as the session has asked nothing, and docket is on in it from here.
    await page.request.post(`${server.url}/api/sessions/s-fonts/claim`, {
      data: { on: true },
    });
    await session(server.url, "s-fonts", cwd).goesIdle({
      lastPrompt: `Make the headings smaller\nAnd the footer ${long}`,
      lastMessage: `Done: the headings are **20 px** now. ${long}`,
    });

    await expect(status).toHaveText(/^idle since \d\d:\d\d$/);
    await expect(prompt).toContainText("Make the headings smaller");
    await expect(response).toContainText("20 px");
    await expect(remove).toHaveText("Remove");
    await expect(whileBlocked(projectHeader(phone))).toHaveCount(1);
    await expect(sectionLink(page, "Work")).toHaveText("Work (1 blocked, 1 idle)");
    const tops: number[] = [];
    for (const part of [status, prompt, response, remove]) {
      tops.push((await part.boundingBox())?.y ?? NaN);
    }
    expect(tops, "the line, the two messages and Remove should read downwards").toEqual(
      [...tops].sort((a, b) => a - b),
    );
  });

  await test.step("you see the mark bold and in --error-ink in both schemes", async () => {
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

  await test.step("you press your message, and it opens", async () => {
    await detailToggle(prompt).click();

    await expect(detail(prompt)).toHaveAttribute("open", "");
    await expect(restOf(prompt)).toBeVisible();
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
  const height = async (button: Locator) => (await button.boundingBox())?.height;

  for (const width of [390, 360]) {
    await test.step(`on a phone ${width} wide you see the line whole, and Remove asks`, async () => {
      await page.setViewportSize({ width, height: 800 });

      expect(await whole([status, prompt, response, remove])).toEqual([true, true, true, true]);
      expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);
      expect(await height(remove), "Remove should be at least 32px high").toBeGreaterThanOrEqual(32);

      await remove.click();
      const question = removeQuestion(place);
      const yes = question.getByRole("button", { name: "Yes" });
      const no = question.getByRole("button", { name: "No" });

      expect(await whole([question, yes, no])).toEqual([true, true, true]);
      expect(await height(yes), "Yes should be at least 32px high").toBeGreaterThanOrEqual(32);
      expect(await height(no), "No should be at least 32px high").toBeGreaterThanOrEqual(32);
      await no.click();
      await expect(remove).toBeVisible();
    });
  }
});
