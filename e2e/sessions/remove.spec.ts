// Browser tests of "Remove". The test of a session's stack alone proves a remove
// end to end: that the press asks and Yes puts "Removed s1" where the stack
// was before docket has the remove, that the page keeps the remove in the
// browser's storage and the stack away over a reload, on a board that still
// holds the session, and that a remove whose reply is lost reaches the real
// server again under its change id, so that one line is logged.
//
// The test of an idle line alone proves that an idle state posted to the server
// reaches the session's Work line, with its mark's colour and weight, that a
// press there opens the owner's message, and that the line's messages, Remove,
// Yes and No are whole and high enough on a phone.
//
// No, Esc, a refusal, how long the line stays, Undo and a partial reply are
// elm-test (web/tests); the withdrawn cards, a repeat, a resend's reply, a
// restart and a session that posts again are go tests (internal/server,
// internal/board).

import { test, expect, APIRequestContext, Locator } from "@playwright/test";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { session } from "../helpers/session";

let server: Server;

const removedInLog = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "session.removed")
    .map((line) => line.data.session);

test.beforeEach(async () => {
  server = await startServer();
});

// Session s1 has card c1 open and card c2 answered, not sent. Session s2 is
// there so that the page shows when it has drawn a board.
async function askInTwoSessions(request: APIRequestContext) {
  for (const session of ["s1", "s2"]) {
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source: "story-1",
        kind: "story",
        briefing: "the next step",
        asks: (session === "s1" ? ["Which port?", "Which title?"] : ["Which name?"]).map(
          (question) => ({
            question,
            options: ["yes", "no"],
            recommendation: "yes",
            why: "It is the simplest.",
          }),
        ),
      },
    });
    expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
  }
  const answered = await request.post(`${server.url}/api/cards/c2/answer`, {
    headers: { "Docket-Page": "setup" },
    data: { answer: "yes" },
  });
  expect(answered.status(), "answering c2 should succeed").toBe(200);
}

test.afterEach(() => {
  server?.stop();
});

test("Remove takes a session's stack off the page once, though the reply is lost", async ({
  page,
  request,
}) => {
  await askInTwoSessions(request);
  let link: "down" | "loses the next reply" | "holds" = "down";
  const changes: string[] = [];
  let held = 0;
  let deliver = () => {};
  const delivered = new Promise<void>((done) => (deliver = done));
  await page.context().route("**/api/sessions/s1/remove", async (route) => {
    changes.push(route.request().headers()["docket-change"]);
    if (link === "down") {
      await route.abort();
      return;
    }
    if (link === "loses the next reply") {
      link = "holds";
      await route.fetch();
      await route.abort();
      return;
    }
    // Held so that the line can be read before the resend lands.
    held += 1;
    await delivered;
    await route.continue();
  });
  await page.goto(`${server.url}/`);
  const stackOf = (session: string) =>
    page.locator('[data-piece="stack"]').filter({
      has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
    });
  const stack = stackOf("s1");
  const removed = page.locator('[data-part="removed"]');
  const unsent = page.locator('[data-part="unsent"]');

  await test.step("Remove asks, and Yes takes the stack away before docket has the remove", async () => {
    await stack.getByRole("button", { name: "Remove", exact: true }).click();

    const question = stack.locator('[data-part="remove-question"]');
    await expect(question).toContainText("Remove s1 from the docket?");
    await question.getByRole("button", { name: "Yes", exact: true }).click();

    await expect(stack).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");
  });

  await test.step("a reload before the remove is sent keeps the stack away", async () => {
    await page.reload();

    await expect(stackOf("s2")).toBeVisible();
    await expect(stack).toHaveCount(0);
    await expect(page.locator("#card-c1, #card-c2")).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");
    expect(removedInLog(), "docket should not have the remove yet").toEqual([]);
  });

  await test.step("a remove whose reply is lost is sent again and logged once", async () => {
    link = "loses the next reply";

    // The page waits up to 10 s between two attempts.
    await expect
      .poll(() => held, { message: "the remove should be sent again", timeout: 30_000 })
      .toBe(1);
    await expect(stack).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(unsent).toHaveText("Not sent yet");

    deliver();

    await expect(unsent).toHaveCount(0);
    await expect(stack).toHaveCount(0);
    await expect(removed).toContainText("Removed s1");
    await expect(page.locator('[data-part="refused"]')).toHaveCount(0);
    expect(new Set(changes).size, "every attempt should carry the same change id").toBe(1);
    expect(removedInLog(), "one session.removed line for s1").toEqual(["s1"]);
  });
});

test("an idle line is marked; a message opens and Remove asks at two widths", async ({
  page,
}) => {
  // Units in two projects, one of them blocked, which the Work tab counts beside
  // the idle session. All five units stay, though no check names dk-1, dk-2,
  // dk-4 or sh-1: their lines are part of what could make the whole page scroll
  // sideways, which the "an idle line at" steps check.
  const docket = join(server.dir, "p", "docket");
  writeFileSync(
    join(server.sessions, `${process.pid}.json`),
    JSON.stringify({ pid: process.pid, sessionId: "s-1a2b3c4d5e", name: "Docket dispatch", cwd: docket }),
  );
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
  await page.locator('#work [data-piece="work-project"]').first().waitFor();
  writeFileSync(
    join(server.sessions, `${process.ppid}.json`),
    JSON.stringify({ pid: process.ppid, sessionId: "s-fonts", name: "Fix fonts", cwd }),
  );
  const phone = page.locator('#work [data-piece="work-project"]', {
    has: page.locator('[data-part="header"] [data-part="name"]', { hasText: /^phone$/ }),
  });
  const place = phone.locator('[data-piece="work-session"]');
  const status = place.locator('.session-line [data-part="status"]');
  const prompt = place.locator('[data-part="last-prompt"]');
  const response = place.locator('[data-part="last-response"]');
  const remove = place.locator('[data-part="remove"]');
  const long = "x".repeat(200);

  await test.step("a session goes idle: its line shows the mark and both messages, then Remove", async () => {
    // The running session is on the page before its state is posted.
    await expect(place.locator('[data-part="label"]')).toHaveText("Fix fonts");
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
      const question = place.locator('[data-part="remove-question"]');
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
