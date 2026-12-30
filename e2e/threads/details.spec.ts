// That you open and close what a thread holds: all its details or one option's,
// the earlier thread it quotes, and the last message of a session that waits.
// The cases: the Elm and Go tests of threads.

import { test, expect, APIRequestContext, Locator, Page } from "@playwright/test";
import {
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { clockStart, drawn, frames, loadedAt, notYet, sectionLink } from "../helpers/screen";
import { restartServer, Server, startServer } from "../helpers/docket";
import { Ask, session } from "../helpers/session";
import {
  boldText, flagFirstLine, flagRest, numberedItems, openDetails, option, optionDetails, quotedAnswer, quotedBriefing,
  quotedQuestion, quoteOf, stackIn, thread, threadIn, underProject, waitingFlag, waitingFor, whileOn, whileOpen,
  whilePickAnswered,
} from "./you";

let server: Server;
const servers: Server[] = [];
// The folder of the log that outlives a restart, when a test has one.
let logDir: string | undefined;

async function start(log?: string) {
  server = await startServer([], log);
  servers.push(server);
}

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
  if (logDir) rmSync(logDir, { recursive: true, force: true });
  logDir = undefined;
});

// A server with one thread, about the port, whose first option is suggested.
async function startWithPort(asked: Pick<Ask, "options" | "details">) {
  await start();
  await session(server.url, "s1", "/work/shop").asks([
    { question: "Which port?", why: "It is the simplest.", ...asked },
  ]);
}

const startWithTwoDetails = () =>
  startWithPort({
    options: ["8080", "9090"],
    details: [
      { title: "Today", body: "We use 4747." },
      { title: "Tomorrow", body: "We will use 8080." },
    ],
  });

const startWithOptionDetails = () =>
  startWithPort({
    options: ["8080", "9090", "7070"],
    details: [
      { title: "Why 7070", body: "Nothing else listens there.", option: "7070" },
      { title: "Why 8080", body: "The default.", option: "8080" },
      { title: "Today", body: "We use 4747." },
    ],
  });

// Opens the page and goes to the port's thread.
async function openOnPort(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Which port?")).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(thread(page, "Which port?"))).toHaveCount(1);
}

// Restoring a filed report, which opens details again, is run by
// e2e/reports/filing.spec.ts.
test("you open all details of a thread, and close them", async ({ page }) => {
  await startWithTwoDetails();
  const port = thread(page, "Which port?");
  await openOnPort(page);

  await page.keyboard.press("Shift+D");

  await expect(openDetails(port)).toHaveCount(2);
  await expect(whileOn(port)).toHaveCount(1);

  await page.keyboard.press("Shift+D");

  await expect(openDetails(port)).toHaveCount(0);
  await expect(whileOn(port)).toHaveCount(1);
});

test("you open one option's details, and close them", async ({ page }) => {
  await startWithOptionDetails();
  const shown = optionDetails(thread(page, "Which port?"));
  await openOnPort(page);

  await page.keyboard.press("Shift+C");

  await expect(shown).toBeVisible();
  await expect(shown.getByRole("heading", { level: 3 })).toHaveText("7070");
  await expect(shown.getByText("Why 7070", { exact: true })).toBeVisible();
  await expect(shown.getByText("Nothing else listens there.", { exact: true })).toBeVisible();
  await expect(shown.getByText("Why 8080", { exact: true })).toHaveCount(0);
  await expect(shown.getByText("The default.", { exact: true })).toHaveCount(0);
  await expect(shown.getByText("Today", { exact: true })).toHaveCount(0);
  await expect(
    optionDetails(page),
    "only the thread you are on should show an option's details",
  ).toHaveCount(1);

  await test.step("you press Shift+C again, and the option's details close", async () => {
    await page.keyboard.press("Shift+C");

    await expect(optionDetails(page)).toHaveCount(0);
  });
});

const refusal = "thread c1 is no longer in docket's log files";

const closedFiles = () =>
  readdirSync(logDir!).filter((name) => /^log-.*\.jsonl$/.test(name));

// A restarted server with the thread about the host, c2, which follows the one
// about the port, c1: answered, sent, and since then in a closed log file.
async function startWithFollowUp(request: APIRequestContext) {
  logDir = mkdtempSync(join(tmpdir(), "docket-e2e-log-"));
  const log = join(logDir, "log.jsonl");
  await start(log);
  const url = server.url;
  const post = async (path: string, data: unknown) => {
    const reply = await request.post(`${url}${path}`, {
      headers: { "Docket-Page": "builder" },
      data,
    });
    expect(reply.status(), `POST ${path} should succeed`).toBe(200);
  };
  // Starts docket again, after it was stopped.
  const startAgain = async () => {
    server = await restartServer(url, [], log);
    servers.push(server);
  };
  const restart = async () => {
    server.stop();
    await startAgain();
  };
  const ask = (question: string, extra: object) => ({
    session: "s1",
    project: "/work/shop",
    source: "story-1",
    kind: "story",
    briefing: "The server needs a port",
    asks: [
      {
        question,
        options: ["8080", "9090"],
        recommendation: "Use 8080",
        why: "It is free on every machine.",
        ...extra,
      },
    ],
  });

  await post(
    "/api/asks",
    ask("Which port?", {
      details: [{ title: "Today", body: "We use **4747**." }],
    }),
  );
  await post("/api/threads/c1/answer", { answer: "9090" });
  await post("/api/sessions/s1/send", {});
  await post("/api/sessions/s1/claim", {});

  // A log whose first line is of a day long over, so that docket, with no thread
  // open, answered or parked, goes on in a new file at its next line. That line
  // is s1's own, as a session with nothing open that no running process holds
  // leaves as a new file starts, unless its line is the one that starts it.
  server.stop();
  writeFileSync(
    log,
    readFileSync(log, "utf8").replace(/"at":"\d{4}-\d{2}-\d{2}/, '"at":"2026-03-10'),
  );
  await startAgain();
  await post("/api/sessions/s1/off", {});
  expect(closedFiles(), "c1 should be in a closed file").toHaveLength(1);
  expect(
    readFileSync(join(logDir, closedFiles()[0]), "utf8"),
    "the closed file should hold c1's ask",
  ).toMatch(/"asks\.posted".*"Which port\?"/);
  await post("/api/asks", ask("Which host?", { follows: "c1" }));
  await restart();
}

test("you open the earlier thread from its quote, also from a closed log file", async ({
  page,
  request,
}) => {
  await startWithFollowUp(request);

  await page.goto(`${server.url}/`);
  const host = thread(page, "Which host?");
  const quote = quoteOf(host);
  const press = host.getByRole("button", { name: /Which port\?/ });
  const bolded = boldText(quote).filter({ hasText: "4747" });
  const expectShort = async () => {
    await expect(press).toHaveAttribute("aria-expanded", "false");
    await expect(bolded).toHaveCount(0);
  };
  const expectOpen = async () => {
    await expect(press).toHaveAttribute("aria-expanded", "true");
    await expect(bolded).toBeVisible();
  };

  await test.step("you press the quote, and the whole earlier thread opens from the closed file", async () => {
    await expectShort();

    await press.click();

    await expectOpen();
    await expect(quote).toContainText("The server needs a port");
    await expect(quote).toContainText("It is free on every machine.");
  });

  await test.step("you press the open quote's briefing, and nothing folds", async () => {
    await quotedBriefing(quote).click();
    // The page redraws on a later frame, so a fold would not show at once.
    await frames(page, 2);

    await expectOpen();
  });

  await test.step("you reload with the quote open, and it is short again", async () => {
    await page.reload();

    await expectShort();
  });

  await test.step("you press the open quote's question line, and it folds", async () => {
    await press.click();
    await expectOpen();

    await press.click();

    await expectShort();
    await expect(quotedAnswer(quote)).toHaveText("9090");
  });

  await test.step("you press Enter on the quote, and it opens with your focus kept on its button", async () => {
    await press.focus();

    await page.keyboard.press("Enter");

    await expectOpen();
    await expect(press).toBeFocused();
  });

  await test.step("you press b beside the open quote, and pick on the follow-up", async () => {
    const picked = option(host, "9090 ✓");
    await expect(whileOpen(host)).toHaveCount(1);
    await expect(picked).toHaveCount(0);

    await page.keyboard.press("b");

    await expect(whilePickAnswered(host)).toHaveCount(1);
    await expect(picked).toBeVisible();
  });

  await test.step("you press the quote with the closed file deleted, and the page says the thread is gone", async () => {
    for (const name of closedFiles()) rmSync(join(logDir!, name));
    await page.reload();

    await press.click();

    await expect(quote).toContainText(refusal);
    await expect(quotedQuestion(quote)).toHaveText("Which port?");
    await expect(quotedAnswer(quote)).toHaveText("9090");
  });
});

// The flag's computed box and text size.
const flagStyle = (flag: Locator) =>
  flag.evaluate((element) => {
    const style = getComputedStyle(element);
    return {
      marginTop: style.marginTop,
      marginBottom: style.marginBottom,
      padding: style.padding,
      borderLeft: style.borderLeft,
      backgroundColor: style.backgroundColor,
      fontSize: style.fontSize,
    };
  });

// A server with two sessions of two projects, each with one thread.
async function startWithTwoProjects() {
  await start();
  const ask = (id: string, project: string, source: string, question: string) =>
    session(server.url, id, project).asks(
      [{ question, options: ["yes", "no"], why: "It is the simplest." }],
      { source },
    );
  await ask("s1", "/work/shop", "story-1", "Which port?");
  await ask("s2", "/work/blog", "post-7", "Which title?");
}

test("you open the last message of a session that waits for you", async ({ page }) => {
  await startWithTwoProjects();
  const url = server.url;

  await page.clock.install({ time: clockStart });
  await page.clock.pauseAt(new Date(loadedAt));
  const loaded = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/snapshot",
  );
  await page.goto(`${url}/`);
  await loaded;
  await drawn(page, () => expect(thread(page, "Which title?")).toHaveCount(1, notYet));
  const stack = stackIn(underProject(page, "/work/blog"), "s2");
  const flag = waitingFlag(stack);

  // Alone proves that a waiting state posted to the server reaches the flag and
  // the last message, drawn as markdown, in that session's stack in a real
  // browser at a poll, that a long message starts folded to its first line and
  // opens on a press of that line, and that the flag keeps its box and text size
  // there, folded and opened. Its cases, such as the flag leaving, another
  // waitingFor text, a session with no thread, which message is sent, a one-line
  // message and folding again at the next wait, are go test, elm-test and mod
  // tests (decision dk-gzc).
  await test.step("a session waits on a permission prompt, and you open its last message from the flagged first line", async () => {
    const steps = Array.from({ length: 12 }, (_, i) => `Migrate table ${i + 1}.`);
    await session(url, "s2", "/work/blog").waits("permission prompt", {
      lastMessage: [
        "I'll run the **migration** now.",
        "",
        ...steps.map((step, i) => `${i + 1}. ${step}`),
      ].join("\n"),
    });
    await page.clock.runFor(1500);

    await drawn(page, () =>
      expect(waitingFor(flag)).toHaveText("waiting: permission prompt", notYet),
    );
    const firstLine = flagFirstLine(flag);
    const rest = flagRest(flag);
    const items = numberedItems(rest);
    await expect(firstLine).toHaveText("I'll run the migration now.");
    await expect(boldText(firstLine)).toHaveText("migration");
    await expect(items).toHaveText(steps);
    await expect(rest).toBeHidden();
    // The colours are the light palette's error ink and the ground of a thread.
    const boxed = {
      marginTop: "12px",
      marginBottom: "12px",
      padding: "8px 12px",
      borderLeft: "4px solid rgb(192, 40, 28)",
      backgroundColor: "rgb(246, 246, 244)",
      fontSize: "14px",
    };
    expect(await flagStyle(flag), "the folded flag's style").toEqual(boxed);

    await firstLine.click();

    await drawn(page, () => expect(items.first()).toBeVisible(notYet));
    await expect(items.last()).toBeVisible();
    expect(await flagStyle(flag), "the opened flag's style").toEqual(boxed);
  });

  // Alone proves that an idle state posted to the server reaches a real browser
  // at a poll and leaves a session with an open thread unflagged, so the link to
  // Work counts no idle session. The idle flag of a session without threads is
  // on its Work line, which e2e/sessions/remove.spec.ts holds. The other cases
  // of the flag, the name, the messages and the fold are go test, elm-test and
  // mod tests.
  await test.step("a session goes idle with a thread open, and you see no flag on it", async () => {
    await session(url, "s2", "/work/blog").goesIdle();
    await page.clock.runFor(1500);

    // The waiting flag leaving shows that the page has drawn the idle state.
    await drawn(page, () => expect(flag).toHaveCount(0, notYet));
    await expect(threadIn(stack, "Which title?")).toBeVisible();
    await expect(sectionLink(page, "Work")).toHaveText("Work");
    await expect(sectionLink(page, "Work")).toHaveAttribute("href", "/work");
  });
});
