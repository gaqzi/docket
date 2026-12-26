// The browser test of the reporter, on two dockets: ~ opens the box, Enter
// files a report that keeps what was on screen (answer, open detail, scroll,
// focus) and leaves the box open and empty, Escape closes it, and its folder restores the page on a second
// docket without a write. It alone proves a report filed and restored end to
// end, that its upload names cards by reference while the folder holds them
// whole, that a real 304 poll leaves the report's history alone, and the filed
// notice's fixed place. The step "a page out of step with the server catches
// up once", on a third docket and its restart, alone proves that a page showing
// a full board, whose server comes back on the same address with a log one line
// shorter and takes a new ask before the page polls again (so the server is
// back at the page's seq), shows that ask once within 3 seconds, drops what the
// log lost and keeps the typed text.
//
// Its cases are tested in:
// - web/tests/ReporterTest.elm: which keys open the box (the key left of 1
//   typing § among them) and that they do nothing in a field; that the history
//   holds no Tick or BoardUnchanged and a 304 is BoardUnchanged; a report
//   whose BoardLoaded has no tag field; a project folded while every card was
//   sent.
// - web/tests/ReportQueueTest.elm: a refused report staying listed with the
//   server's text, and the rest of the queue of unsent reports
//   (report-queue.spec.ts is its browser test).
// - web/tests/ReportSizeTest.elm: which messages a report keeps within its
//   budget, the cut to the last empty board among them.
// - web/tests/ApiTest.elm: a refused filing is the server's error text.
// - internal/server/report_refs_test.go: what is stored for each card named by
//   reference, the uploads refused with 409, and a resent report.
// - internal/server/board_since_test.go: which requests get the whole board.
// - internal/server/server_test.go: a report over 32 MiB is refused, logging
//   and writing nothing.
// The report button's and box's fixed places are style-guide.spec.ts.

import { test, expect, APIRequestContext, Browser, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import {
  cpSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { buildBoardF } from "./board-f";
import { restartServer, Server, startServer } from "./server";
import { barBottom } from "./bar";

const root = resolve(__dirname, "..");

// A 1x1 transparent PNG.
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==",
  "base64",
);

let expectedBuild: string;
const servers: Server[] = [];

test.beforeAll(() => {
  const revision = execFileSync("git", ["rev-parse", "HEAD"], {
    cwd: root,
    encoding: "utf8",
  }).trim();
  const modified =
    execFileSync("git", ["status", "--porcelain"], {
      cwd: root,
      encoding: "utf8",
    }).trim() !== "";
  expectedBuild = modified ? `${revision}-modified` : revision;
});

test.afterAll(() => {
  for (const s of servers) s.stop();
});

const c1Answer = (page: Page) => page.locator("#card-c1 textarea");

const stackOf = (page: Page, session: string) =>
  page.locator('[data-piece="stack"]', {
    has: page.locator('[data-part="session"]', {
      hasText: new RegExp(`^${session}$`),
    }),
  });

test.use({ viewport: { width: 800, height: 300 } });

test("a report keeps what was on screen and its folder restores the page", async ({
  page,
  browser,
  request,
}) => {
  test.setTimeout(120_000);
  const first = await startServer();
  servers.push(first);
  const state = first.dir;

  const posted = await request.post(`${first.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
          details: [{ title: "Today", body: "We use 4747." }],
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  for (const [session, source] of [
    ["s2", "story-2"],
    ["s3", "story-3"],
    ["s4", "story-4"],
  ]) {
    const more = await request.post(`${first.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source,
        kind: "story",
        briefing: "the next step",
        asks: [
          {
            question: `Question of ${source}?`,
            options: ["yes", "no"],
            recommendation: "yes",
            why: "It is the simplest.",
          },
        ],
      },
    });
    expect(more.status(), "POST /api/asks should succeed").toBe(200);
  }

  const pageIds = new Set<string>();
  page.on("request", (r) => {
    const id = r.headers()["docket-page"];
    if (id) pageIds.add(id);
  });

  // The page part of each report uploaded, read where the page sends it: the
  // browser does not show a test a body that carries a file.
  await page.addInitScript(() => {
    const uploaded: string[] = [];
    Object.assign(window, { uploadedPages: uploaded });
    const send = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.send = function (body) {
      if (body instanceof FormData) uploaded.push(String(body.get("page")));
      return send.call(this, body);
    };
  });

  let unchanged = 0;
  page.on("response", (r) => {
    if (new URL(r.url()).pathname === "/api/board" && r.status() === 304) {
      unchanged++;
    }
  });
  await page.clock.install();
  await page.goto(`${first.url}/`);
  const card = page.locator("#card-c1");
  await expect(card).toContainText("Which port?");
  // The page sits idle over 3 polls before the owner touches it, so that the
  // report filed below is also an idle page's report.
  for (let polls = 1; polls <= 3; polls++) {
    await page.clock.runFor(1500);
    await expect
      .poll(() => unchanged, {
        message: `the page should have had ${polls} polls answered 304`,
      })
      .toBeGreaterThanOrEqual(polls);
  }
  // The native toggle event fires in a queued task after the click opens
  // the details; wait until it and Elm's earlier listener have run, so the
  // typing below cannot be logged before the toggle.
  const detailSettled = page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        document.querySelector("#card-c1 details")!.addEventListener(
          "toggle",
          () => setTimeout(resolve, 0),
          { once: true },
        );
      }),
  );
  await card.getByText("Today", { exact: true }).click();
  await expect(card.locator("details[open]")).toHaveCount(1);
  await detailSettled;
  // Opening the detail has the page jump, a few frames later, until the
  // detail's end is at the end of the reading space: the window's 300 px less
  // the 142 px kept at its bottom. A scroll made before that jump lands would
  // be undone by it.
  await expect
    .poll(
      async () => {
        const box = (await card.locator("details").boundingBox())!;
        return Math.abs(box.y + box.height - (300 - 142));
      },
      { message: "the page should rest with the detail's end at the reading space's end" },
    )
    .toBeLessThanOrEqual(1);
  await c1Answer(page).fill("maybe 80");
  await page.evaluate(() => window.scrollTo(0, 150));
  expect(
    await page.evaluate(() => window.scrollY),
    "the page should be tall enough to scroll",
  ).toBeGreaterThan(0);

  await page.mouse.click(1, 1);
  await page.keyboard.press("~");

  await expect(page.locator("#report-box")).toBeVisible();
  await expect(page.locator("#report-text")).toBeFocused();
  await expect(c1Answer(page)).toHaveValue("maybe 80");
  // No element on the board carries an inline style.
  await expect(page.locator("[style]")).toHaveCount(0);

  await page.keyboard.type("the suggested mark is easy to miss");
  const cardPng = join(state, "card.png");
  writeFileSync(cardPng, png);
  await page.locator("#report-files").setInputFiles(cardPng);
  const scrolledTo = await page.evaluate(() => window.scrollY);
  expect(scrolledTo, "the page is scrolled when Enter is pressed").toBeGreaterThan(0);
  await page.locator("#report-text").press("Enter");

  await expect(page.locator("#report-notice")).toHaveText("Filed r1");
  await expect(page.locator("#report-notice")).toHaveCSS("position", "fixed");
  const bottom = await barBottom(page);
  expect(
    (await page.locator("#report-notice").boundingBox())!.y,
    "the notice should open below the bar",
  ).toBeGreaterThanOrEqual(bottom);
  await expect(page.locator("#report-notice")).toHaveCSS("right", "8px");
  await expect(page.locator("#report-box")).toBeVisible();
  await expect(page.locator("#report-text")).toHaveValue("");
  // No element on the board carries an inline style.
  await expect(page.locator("[style]")).toHaveCount(0);
  await expect(card.locator("details[open]")).toHaveCount(1);

  const answered = await request.post(`${first.url}/api/cards/c1/answer`, {
    headers: { "Docket-Page": "reader" },
    data: { answer: "8080" },
  });
  expect(answered.status(), "answering c1 after filing should succeed").toBe(
    200,
  );

  const logLines = readFileSync(join(state, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  const last = JSON.parse(
    logLines.find((l) => JSON.parse(l).action === "report.filed")!,
  );
  expect(
    logLines.length,
    "the log should hold lines after the report line, for the cut to drop",
  ).toBeGreaterThan(last.seq);
  expect(pageIds.size, "the page should use one page id").toBe(1);
  expect(last.session, "the line's session is the page id").toBe(
    [...pageIds][0],
  );
  expect(last.data.id).toBe("r1");
  expect(last.data.text).toBe("the suggested mark is easy to miss");
  expect(last.data.build, "the build is the repo's revision").toBe(
    expectedBuild,
  );
  expect(
    last.data.pageCommit,
    "the page's commit is that of the docket serving it",
  ).toBe(expectedBuild);
  expect(last.data.attachments).toEqual(["card.png"]);
  expect(last.data.page, "the line names the folder format").toBe("folder");
  expect(last.data.model, "the line holds no model").toBeUndefined();
  expect(last.data.messages, "the line holds no messages").toBeUndefined();
  expect(last.data.scroll, "the line holds no scroll").toBeUndefined();

  const folder = join(state, "reports", "r1");
  expect(readdirSync(folder).sort()).toEqual(["card.png", "page.json", "seq"]);
  expect(readFileSync(join(folder, "card.png"))).toEqual(png);
  const seq = readFileSync(join(folder, "seq"), "utf8");
  expect(seq, "seq is the report line's number and a newline").toBe(
    `${last.seq}\n`,
  );
  const kept = JSON.parse(readFileSync(join(folder, "page.json"), "utf8"));
  expect(kept.model.page, "the model holds the page id").toBe([...pageIds][0]);
  expect(kept.model.typed.c1).toBe("maybe 80");
  expect(kept.model.open).toEqual([{ card: "c1", title: "Today" }]);
  const types = kept.messages.map(
    (m: { type: string; card?: string; text?: string }) =>
      m.type === "TypedChanged" || m.type === "DetailToggled"
        ? `${m.type}`
        : "",
  );
  const toggled = kept.messages.findIndex(
    (m: { type: string }) => m.type === "DetailToggled",
  );
  const typed = kept.messages.findIndex(
    (m: { type: string }) => m.type === "TypedChanged",
  );
  expect(kept.messages[toggled], "the detail toggle is kept").toEqual({
    type: "DetailToggled",
    card: "c1",
    title: "Today",
    open: true,
  });
  expect(kept.messages[typed], "the typed text is kept").toEqual({
    type: "TypedChanged",
    card: "c1",
    text: "maybe 80",
  });
  expect(
    toggled >= 0 && toggled < typed,
    `the detail comes before the typing in ${JSON.stringify(types)}`,
  ).toBe(true);
  expect(kept.scroll.y, "the scroll at filing is kept").toBe(scrolledTo);
  expect(typeof kept.scroll.x).toBe("number");

  await test.step("a page idle across 304 polls files a report with one BoardLoaded and no Tick", async () => {
    const all = (kept.messages as { type: string }[]).map((m) => m.type);
    expect(
      all.filter((t) => t === "BoardLoaded"),
      "the report holds exactly one BoardLoaded",
    ).toEqual(["BoardLoaded"]);
    expect(all, "the report holds no Tick").not.toContain("Tick");
    expect(all, "the report holds no BoardUnchanged").not.toContain(
      "BoardUnchanged",
    );
  });

  await test.step("the upload names each card instead of sending its text", async () => {
    const uploaded = await page.evaluate(
      () => (window as unknown as { uploadedPages: string[] }).uploadedPages,
    );
    expect(uploaded, "the report is uploaded once").toHaveLength(1);
    const [part] = uploaded;
    expect(
      JSON.parse(part).model.board.sessions.flatMap(
        (s: { cards: unknown[] }) => s.cards,
      ),
      "the page part names the board's cards by reference",
    ).toEqual(
      ["c1", "c2", "c3", "c4"].map((id) => ({
        cardRef: id,
        status: "open",
        answer: "",
      })),
    );
    for (const question of [
      "Which port?",
      "Question of story-2?",
      "Question of story-3?",
      "Question of story-4?",
    ]) {
      expect(part, `the page part holds no question ${question}`).not.toContain(
        question,
      );
    }
  });

  await test.step("Escape closes the report box", async () => {
    await expect(page.locator("#report-text")).toBeFocused();

    await page.locator("#report-text").press("Escape");

    await expect(page.locator("#report-box")).toHaveCount(0);
  });

  const replay = join(state, "replay");
  cpSync(folder, join(replay, "reports", "r1"), { recursive: true });
  const copiedLog = join(replay, "log.jsonl");
  writeFileSync(copiedLog, logLines.slice(0, Number(seq)).join("\n") + "\n");
  const before = readFileSync(copiedLog);
  const second = await startServer([], copiedLog);
  servers.push(second);

  const agent = await (
    await browser.newContext({ viewport: { width: 800, height: 300 } })
  ).newPage();
  const requests: string[] = [];
  agent.on("request", (r) => {
    if (r.url().startsWith(second.url)) {
      requests.push(`${r.method()} ${new URL(r.url()).pathname}`);
    }
  });
  // The page polls the board again once the report is restored, a poll after
  // however long a loaded machine takes to get here, so what counts as
  // "during the restore" is what came before the report's response.
  const reportLoaded = "RESPONSE /api/reports/r1";
  agent.on("response", (r) => {
    if (r.url() === `${second.url}/api/reports/r1`) {
      requests.push(reportLoaded);
    }
  });
  await agent.clock.install();
  await agent.goto(`${second.url}/?report=r1`);

  const restored = agent.locator("#card-c1");
  await expect(restored).toContainText("Which port?");
  await expect(restored.locator("details[open]")).toHaveCount(1);
  await expect(restored.locator("details[open]")).toContainText("We use 4747.");
  await expect(c1Answer(agent)).toHaveValue("maybe 80");
  await expect(
    restored.locator(".answered-label"),
    "the restored page shows c1 as filed, unanswered",
  ).toHaveCount(0);
  const secondBoard = await (
    await request.get(`${second.url}/api/board`)
  ).json();
  expect(
    secondBoard.sessions[0].cards[0].answer,
    "the second server's log is cut at the report, so c1 is unanswered",
  ).toBe("");
  await expect(
    agent.locator("#report-box"),
    "the restored page should have the reporter box closed",
  ).toHaveCount(0);

  await test.step("the restored page has the focus the report was filed with", async () => {
    expect(
      readFileSync(join(folder, "page.json"), "utf8"),
      "the report records the card focus",
    ).toContain("CardFocused");
    await expect(restored).toHaveAttribute("data-place", "focused");
    await expect(
      stackOf(agent, "s1").locator('[data-part="active-label"]'),
    ).toHaveText("active");
    await expect(
      agent.locator('[data-part="active-label"]'),
      "no other stack is active",
    ).toHaveCount(1);
    await expect(agent.locator("#card-c2")).toHaveAttribute(
      "data-place",
      "none",
    );
  });

  expect(requests, "the report should have been fetched").toContain(
    reportLoaded,
  );
  const duringRestore = requests.slice(0, requests.indexOf(reportLoaded));
  expect(
    requests.filter((r) => r.startsWith("POST")),
    "restoring should send no write",
  ).toEqual([]);
  expect(
    duringRestore.filter((r) => r === "GET /api/board"),
    "restoring should not poll the board",
  ).toEqual([]);
  await expect
    .poll(() => agent.evaluate(() => window.scrollY), {
      message: "the recorded scroll should be applied after the restore",
    })
    .toBe(scrolledTo);

  await agent.clock.runFor(1500);
  await expect
    .poll(() => requests.filter((r) => r === "GET /api/board").length, {
      message: "the restored page should poll the board again",
    })
    .toBeGreaterThan(0);
  expect(
    readFileSync(copiedLog),
    "opening the report should leave the copy's log unchanged",
  ).toEqual(before);

  await test.step("a page out of step with the server catches up once", async () => {
    await outOfStepPageCatchesUp(browser, request);
  });
});

async function outOfStepPageCatchesUp(browser: Browser, request: APIRequestContext) {
  const full = await startServer();
  servers.push(full);
  const shown = await buildBoardF(request, full.url, "/work/shop");
  const ask = async (session: string, question: string) => {
    const posted = await request.post(`${full.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source: "story-1",
        kind: "story",
        briefing: "the next step",
        asks: [{ question, options: ["a", "b"], recommendation: "a", why: "It is the simplest." }],
      },
    });
    expect(posted.status(), `POST /api/asks for ${question} should succeed`).toBe(200);
  };
  // The line the restarted server's log will not hold.
  await ask("f13", "Which disk?");

  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(`${full.url}/`);
  await expect(page.getByText("Which disk?", { exact: true })).toBeVisible();
  const answer = page.locator(`#card-${shown} textarea`);
  await answer.click();
  await page.keyboard.type("half an answer");
  await expect(answer).toHaveValue("half an answer");

  // No poll reaches a server until the new ask is posted, so the first one
  // finds the restarted server back at the page's seq.
  await page.route("**/api/board*", (route) => route.abort());
  const cut = mkdtempSync(join(tmpdir(), "docket-cut-"));
  try {
    const lines = readFileSync(full.log, "utf8").split("\n").filter((l) => l !== "");
    const log = join(cut, "log.jsonl");
    writeFileSync(log, lines.slice(0, -1).join("\n") + "\n");
    full.stop();
    await expect
      .poll(
        () =>
          fetch(`${full.url}/app.js`).then(
            () => "up",
            () => "down",
          ),
        { message: "the first server should free its port" },
      )
      .toBe("down");
    servers.push(await restartServer(full.url, [], log));

    await ask("f12", "Which host?");
    await page.unroute("**/api/board*");

    const host = page.getByText("Which host?", { exact: true });
    await expect(host, "Which host? should be shown within 3 seconds").toBeVisible({ timeout: 3000 });
    await expect(page.getByText("Which disk?", { exact: true }), "the ask the log lost should be gone").toHaveCount(0);
    await expect(host, "Which host? should be shown once").toHaveCount(1);
    await expect(answer, "the typed text should be kept").toHaveValue("half an answer");
  } finally {
    rmSync(cut, { recursive: true, force: true });
    await context.close();
  }
}
