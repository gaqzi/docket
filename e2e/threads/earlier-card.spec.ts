// Browser test of opening the earlier card from a follow-up's quote of it,
// with a closed log file of a restarted docket behind it. It alone proves what
// only a real browser and server show: the whole card read from that file, a
// press on anything but its question line folding nothing, a reload of a page
// with the quote open drawing it short, Enter opening it with the focus kept on
// its button, the keys then acting on the follow-up and not on the quoted card,
// and, with the file deleted, a press saying the card is gone.
//
// The reply of GET /api/cards/{id}, the reading of closed files and the other
// refusals are go tests (internal/server). What the quote shows short, open,
// loading and refused, the marked answer and an unreachable server are
// elm-test (web/tests).
//
// The test of a session's state alone proves what a poll of a real server brings
// to that session's stack: the flag of a waiting one with its last message, and
// no flag for an idle one with a card open.

import { test, expect, Locator, Page } from "@playwright/test";
import {
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { frames } from "../helpers/screen";
import { restartServer, Server, startServer } from "../helpers/docket";
import { session } from "../helpers/session";

const refusal = "thread c1 is no longer in docket's log files";

let server: Server | undefined;
let logDir: string;

test.beforeEach(() => {
  logDir = mkdtempSync(join(tmpdir(), "docket-e2e-log-"));
});

test.afterEach(() => {
  server?.stop();
  rmSync(logDir, { recursive: true, force: true });
});

const closedFiles = () =>
  readdirSync(logDir).filter((name) => /^log-.*\.jsonl$/.test(name));

test("a press on the quote opens the earlier card from a closed log file, and says when that file is gone", async ({
  page,
  request,
}) => {
  const log = join(logDir, "log.jsonl");
  server = await startServer([], log);
  const url = server.url;
  const post = async (path: string, data: unknown) => {
    const reply = await request.post(`${url}${path}`, {
      headers: { "Docket-Page": "builder" },
      data,
    });
    expect(reply.status(), `POST ${path} should succeed`).toBe(200);
  };
  const restart = async () => {
    server?.stop();
    server = await restartServer(url, [], log);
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
  await post("/api/cards/c1/answer", { answer: "9090" });
  await post("/api/sessions/s1/send", {});
  await post("/api/sessions/s1/claim", {});

  // A log whose first line is of a day long over, so that docket, with no card
  // open, answered or parked, goes on in a new file at its next line. That line
  // is s1's own, as a session with nothing open that no running process holds
  // leaves as a new file starts, unless its line is the one that starts it.
  server.stop();
  writeFileSync(
    log,
    readFileSync(log, "utf8").replace(/"at":"\d{4}-\d{2}-\d{2}/, '"at":"2026-03-10'),
  );
  server = await restartServer(url, [], log);
  await post("/api/sessions/s1/off", {});
  expect(closedFiles(), "c1 should be in a closed file").toHaveLength(1);
  expect(
    readFileSync(join(logDir, closedFiles()[0]), "utf8"),
    "the closed file should hold c1's ask",
  ).toMatch(/"asks\.posted".*"Which port\?"/);
  await post("/api/asks", ask("Which host?", { follows: "c1" }));
  await restart();

  await page.goto(`${url}/`);
  const card = page.locator("#card-c2");
  const quote = card.locator('[data-part="follows"]');
  const press = card.getByRole("button", { name: /Which port\?/ });
  const detail = quote.locator("strong", { hasText: "4747" });
  const expectShort = async () => {
    await expect(press).toHaveAttribute("aria-expanded", "false");
    await expect(detail).toHaveCount(0);
  };
  const expectOpen = async () => {
    await expect(press).toHaveAttribute("aria-expanded", "true");
    await expect(detail).toBeVisible();
  };

  await test.step("a press on the quote opens the whole earlier card from the closed file", async () => {
    await expectShort();

    await press.click();

    await expectOpen();
    await expect(quote).toContainText("The server needs a port");
    await expect(quote).toContainText("It is free on every machine.");
  });

  await test.step("a press on the open quote's briefing folds nothing", async () => {
    await quote.locator('[data-part="follows-briefing"]').click();
    // The page redraws on a later frame, so a fold would not show at once.
    await frames(page, 2);

    await expectOpen();
  });

  await test.step("after a reload with the quote open it is short again", async () => {
    await page.reload();

    await expectShort();
  });

  await test.step("a press on the open quote's question line folds it", async () => {
    await press.click();
    await expectOpen();

    await press.click();

    await expectShort();
    await expect(quote.locator('[data-part="follows-answer"]')).toHaveText("9090");
  });

  await test.step("Enter on the focused quote opens it and keeps the focus on its button", async () => {
    await press.focus();

    await page.keyboard.press("Enter");

    await expectOpen();
    await expect(press).toBeFocused();
  });

  await test.step("b beside the open quote picks on the follow-up", async () => {
    const picked = card.getByRole("button", { name: "9090 ✓", exact: true });
    await expect(card).toHaveAttribute("data-state", "open");
    await expect(picked).toHaveCount(0);

    await page.keyboard.press("b");

    await expect(card).toHaveAttribute("data-state", "answered, picked");
    await expect(picked).toBeVisible();
  });

  await test.step("with the closed file deleted a press says the card is gone", async () => {
    for (const name of closedFiles()) rmSync(join(logDir, name));
    await page.reload();

    await press.click();

    await expect(quote).toContainText(refusal);
    await expect(quote.locator('[data-part="follows-question"]')).toHaveText("Which port?");
    await expect(quote.locator('[data-part="follows-answer"]')).toHaveText("9090");
  });
});

const clockStart = new Date("2030-01-01T00:00:00Z");
// The held page time at which the page loads, so its poll timer starts.
const loadedAt = clockStart.getTime() + 1000;

// The page draws on animation frames, which only the held clock gives; a
// response or an event may arrive before the page asks for its frame, so step
// the clock until the assertion holds. The assertion passes notYet as its
// timeout, so it gives up and lets the clock step: a timeout of 0 would wait
// for ever.
const notYet = { timeout: 100 };
const drawn = (page: Page, assertion: () => Promise<void>) =>
  expect(async () => {
    await page.clock.runFor(16);
    await assertion();
  }).toPass();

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

test("a waiting session is flagged in its stack, and an idle one with a card open is not", async ({
  page,
}) => {
  server = await startServer();
  const url = server.url;
  const ask = (id: string, project: string, source: string, question: string) =>
    session(url, id, project).asks(
      [{ question, options: ["yes", "no"], why: "It is the simplest." }],
      { source },
    );
  // s1's card makes s2's c2.
  await ask("s1", "/work/shop", "story-1", "Which port?");
  await ask("s2", "/work/blog", "post-7", "Which title?");

  await page.clock.install({ time: clockStart });
  await page.clock.pauseAt(new Date(loadedAt));
  const loaded = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/board",
  );
  await page.goto(`${url}/`);
  await loaded;
  await drawn(page, () =>
    expect(page.locator("#card-c2")).toContainText("Which title?", notYet),
  );
  const blog = page.locator('[data-piece="board"]', {
    has: page.getByRole("heading", { level: 2, name: "/work/blog", exact: true }),
  });

  // Alone proves that a waiting state posted to the server reaches the flag and
  // the last message, drawn as markdown, in that session's stack in a real
  // browser at a poll, that a long message starts folded to its first line and
  // opens on a press of that line, and that the flag keeps its box and text size
  // there, folded and opened. Its cases, such as the flag leaving, another
  // waitingFor text, a session with no card, which message is sent, a one-line
  // message and folding again at the next wait, are go test, elm-test and mod
  // tests (decision dk-gzc).
  await test.step("a session waiting on a permission prompt is flagged in its stack with its last message folded to its first line, which opens on a press", async () => {
    const steps = Array.from({ length: 12 }, (_, i) => `Migrate table ${i + 1}.`);
    await session(url, "s2", "/work/blog").waits("permission prompt", {
      lastMessage: [
        "I'll run the **migration** now.",
        "",
        ...steps.map((step, i) => `${i + 1}. ${step}`),
      ].join("\n"),
    });
    await page.clock.runFor(1500);

    const waiting = blog
      .locator('[data-piece="stack"]', {
        has: page.locator('[data-part="session"]', { hasText: /^s2$/ }),
      })
      .locator('[data-part="waiting"]');
    await drawn(page, () =>
      expect(waiting.locator('[data-part="waiting-for"]')).toHaveText(
        "waiting: permission prompt",
        notYet,
      ),
    );
    const firstLine = waiting.locator('summary [data-part="first-line"]');
    const rest = waiting.locator('[data-part="rest"]');
    const items = rest.locator('[data-part="rich-text"] ol > li');
    await expect(firstLine).toHaveText("I'll run the migration now.");
    await expect(firstLine.locator("strong")).toHaveText("migration");
    await expect(items).toHaveText(steps);
    await expect(rest).toBeHidden();
    // The colours are the light palette's error ink and card ground.
    const boxed = {
      marginTop: "12px",
      marginBottom: "12px",
      padding: "8px 12px",
      borderLeft: "4px solid rgb(192, 40, 28)",
      backgroundColor: "rgb(246, 246, 244)",
      fontSize: "14px",
    };
    expect(await flagStyle(waiting), "the folded flag's style").toEqual(boxed);

    await firstLine.click();

    await drawn(page, () => expect(items.first()).toBeVisible(notYet));
    await expect(items.last()).toBeVisible();
    expect(await flagStyle(waiting), "the opened flag's style").toEqual(boxed);
  });

  // Alone proves that an idle state posted to the server reaches a real browser
  // at a poll and leaves a session with an open card unflagged, so the Work
  // tab's link counts no idle session. The idle flag of a session without
  // threads is on its Work line, which e2e/sessions/remove.spec.ts holds. The other
  // cases of the flag, the name, the messages and the fold are go test, elm-test
  // and mod tests.
  await test.step("a session that goes idle with a card open is not flagged", async () => {
    await session(url, "s2", "/work/blog").goesIdle();
    await page.clock.runFor(1500);

    const stack = blog.locator('[data-piece="stack"]', {
      has: page.locator('[data-part="session"]', { hasText: /^s2$/ }),
    });
    // The waiting flag leaving shows that the page has drawn the idle state.
    await drawn(page, () =>
      expect(stack.locator('[data-part="waiting"]')).toHaveCount(0, notYet),
    );
    await expect(stack.locator("#card-c2")).toBeVisible();
    await expect(page.locator('[data-piece="tabs"] a[href="/work"]')).toHaveText("Work");
  });
});
