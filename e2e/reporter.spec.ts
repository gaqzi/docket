// Browser tests of the reporter: ~ opens it, Enter files a report that keeps
// what was on screen, and its folder restores the page on a second docket
// without touching anything. One main path across two servers. The button,
// empty-Enter, the size limit, message round trips and the fold are Go and
// Elm unit tests, so this stays one path. A second, short path covers the
// key left of 1 (typing §): it opens the reporter, Esc closes it, and the
// same key does nothing in a field. Two more short paths cover the board
// polls: an idle page's report holds one BoardLoaded and no Tick or
// BoardUnchanged, and a report filed before polls were conditional restores.
// Two more cover a report's size: one filed after the board emptied restores
// the page as filed, and a refused one keeps the box open and says why. Which
// messages a report keeps within its budget is an Elm table test. The main
// path alone proves the filed notice's fixed place; the report button's and
// box's are style-guide.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { Server, startServer } from "./server";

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

test.use({ viewport: { width: 800, height: 300 } });

test("a report keeps what was on screen and its folder restores the page", async ({
  page,
  browser,
  request,
}) => {
  const first = await startServer();
  servers.push(first);
  const state = first.dir;

  const posted = await request.post(`${first.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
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

  await page.clock.install();
  await page.goto(`${first.url}/`);
  const card = page.locator("#card-c1");
  await expect(card).toContainText("Which port?");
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
  await expect(page.locator("#report-notice")).toHaveCSS("top", "40px");
  await expect(page.locator("#report-notice")).toHaveCSS("right", "8px");
  await expect(page.locator("#report-box")).toHaveCount(0);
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
});

test("the key left of 1 typing § opens the reporter, but not in a field", async ({
  page,
  request,
}) => {
  const server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c1")).toContainText("Which port?");
  const backquote = (target: string) =>
    page.evaluate((selector) => {
      document.querySelector(selector)!.dispatchEvent(
        new KeyboardEvent("keydown", {
          code: "Backquote",
          key: "§",
          bubbles: true,
        }),
      );
    }, target);

  await backquote("body");
  await expect(page.locator("#report-box")).toBeVisible();
  await expect(page.locator("#report-text")).toBeFocused();

  await page.keyboard.press("Escape");
  await expect(page.locator("#report-box")).toHaveCount(0);

  await c1Answer(page).focus();
  await backquote("#card-c1 textarea");
  // A pick on c1 comes after any report the keydown would have opened. It is
  // a dispatched click, not a key or a mouse click, so it lands even if an
  // opened box took the focus or covers the card; once it has landed, an
  // opened box would show.
  await page
    .locator("#card-c1")
    .getByRole("button", { name: "8080 (suggested)" })
    .dispatchEvent("click");
  await expect(page.locator("#card-c1")).toHaveAttribute(
    "data-state",
    "answered, picked",
  );
  await expect(
    page.locator("#report-box"),
    "Backquote in a field should not open the reporter",
  ).toHaveCount(0);
});

test("a page idle across 304 polls files a report with one BoardLoaded and no Tick", async ({
  page,
  request,
}) => {
  const server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);

  let unchanged = 0;
  page.on("response", (r) => {
    if (new URL(r.url()).pathname === "/api/board" && r.status() === 304) {
      unchanged++;
    }
  });
  await page.clock.install();
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c1")).toContainText("Which port?");
  for (let polls = 1; polls <= 3; polls++) {
    await page.clock.runFor(1500);
    await expect
      .poll(() => unchanged, {
        message: `the page should have had ${polls} polls answered 304`,
      })
      .toBeGreaterThanOrEqual(polls);
  }

  await page.mouse.click(1, 1);
  await page.keyboard.press("~");
  await expect(page.locator("#report-text")).toBeFocused();
  await page.keyboard.type("idle");
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText("Filed r1");

  const filed = await request.get(`${server.url}/api/reports/r1`, {
    headers: { "Docket-Page": "reader" },
  });
  expect(filed.status(), "GET /api/reports/r1 should succeed").toBe(200);
  const types = (
    (await filed.json()).messages as { type: string }[]
  ).map((m) => m.type);
  expect(
    types.filter((t) => t === "BoardLoaded"),
    "the report holds exactly one BoardLoaded",
  ).toEqual(["BoardLoaded"]);
  expect(types, "the report holds no Tick").not.toContain("Tick");
  expect(types, "the report holds no BoardUnchanged").not.toContain(
    "BoardUnchanged",
  );
});

test("a report filed before polls were conditional still restores", async ({
  page,
  request,
}) => {
  const server = await startServer();
  servers.push(server);
  // The live board shares the report's seq and units but holds a different
  // card, so only the report's own BoardLoaded can put "Which port?" on the page.
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/p",
      source: "story-1",
      briefing: "the live story",
      asks: [
        {
          question: "Which host?",
          options: ["a", "b"],
          recommendation: "a",
          why: "It is near.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);

  const live = await (await request.get(`${server.url}/api/board`)).json();
  const board = {
    seq: live.seq,
    units: live.units,
    sessions: [
      {
        session: "s1",
        project: "/work/p",
        cards: [
          {
            id: "c1",
            source: "story-1",
            question: "Which port?",
            options: ["8080", "9090"],
            blocks: "the report story",
            recommendation: "Use 8080",
            why: "It is free.",
            details: [],
            status: "answered",
            answer: "8080",
          },
        ],
      },
    ],
  };
  const filed = await request.post(`${server.url}/api/reports`, {
    headers: { "Docket-Page": "old-page" },
    multipart: {
      text: "from before",
      page: JSON.stringify({
        model: { page: "old-page" },
        messages: [
          { type: "Started" },
          { type: "BoardLoaded", board },
          { type: "Tick", millis: 1000 },
          { type: "Tick", millis: 2500 },
        ],
        scroll: { x: 0, y: 0 },
      }),
    },
  });
  expect(filed.status(), "POST /api/reports should succeed").toBe(200);
  expect((await filed.json()).id).toBe("r1");

  await page.goto(`${server.url}/?report=r1`);

  await expect(page.locator("#card-c1")).toContainText("Which port?");
  await expect(page.locator("#card-c1")).toContainText("Answered");
  await expect(page.locator("#card-c1")).not.toContainText("Which host?");
  await expect(
    page.getByText("not valid"),
    "a tagless BoardLoaded should decode without a notice",
  ).toHaveCount(0);
});

// Gives a docket one unit in /work/shop, so the work tree has a project to fold.
function addShopUnit(server: Server) {
  const cwd = join(server.dir, "p", "shop");
  writeFileSync(
    join(server.sessions, `${process.pid}.json`),
    JSON.stringify({
      pid: process.pid,
      sessionId: "s-1a2b3c4d5e",
      name: "Shop dispatch",
      cwd,
    }),
  );
  const records = join(cwd, ".dispatch/shop/work-status");
  mkdirSync(records, { recursive: true });
  writeFileSync(
    join(records, "sh-1"),
    [
      "version: 1",
      "project: /work/shop",
      "title: Checkout",
      "standing: working",
      "session: s-1a2b3c4d5e",
      `session pid: ${process.pid}`,
      "",
    ].join("\n"),
  );
}

const shopProject = (page: Page) =>
  page.locator('#work [data-piece="work-project"]', {
    has: page.locator('[data-part="header"] [data-part="name"]', {
      hasText: /^shop$/,
    }),
  });

test("a report filed after the board emptied restores the page as filed", async ({
  page,
  browser,
  request,
}) => {
  const first = await startServer();
  servers.push(first);
  addShopUnit(first);
  const ask = (session: string, source: string, question: string) =>
    request.post(`${first.url}/api/asks`, {
      data: {
        session,
        project: "/work/shop",
        source,
        briefing: "the next step",
        asks: [
          {
            question,
            options: ["8080", "9090"],
            recommendation: "8080",
            why: "It is the simplest.",
          },
        ],
      },
    });
  expect((await ask("s1", "story-1", "Which port?")).status()).toBe(200);

  await page.goto(`${first.url}/`);
  await expect(page.locator("#card-c1")).toContainText("Which port?");
  await shopProject(page).locator('[data-part="header"]').click();
  await expect(shopProject(page)).toHaveAttribute("data-state", "folded");
  await page.getByRole("button", { name: "8080 (suggested)" }).click();
  await page.getByRole("button", { name: "Send 1 answer" }).click();
  await expect(
    page.locator("#card-c1"),
    "the board should draw no card once c1 is sent",
  ).toHaveCount(0);
  expect((await ask("s2", "story-2", "Which host?")).status()).toBe(200);
  await expect(page.locator("#card-c2")).toContainText("Which host?");

  await page.mouse.click(1, 1);
  await page.keyboard.press("~");
  await expect(page.locator("#report-text")).toBeFocused();
  await page.keyboard.type("after empty");
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText("Filed r1");

  const folder = join(first.dir, "reports", "r1");
  const kept = JSON.parse(readFileSync(join(folder, "page.json"), "utf8"));
  const firstMessage = kept.messages[0];
  expect(firstMessage.type, "r1's first message is a BoardLoaded").toBe(
    "BoardLoaded",
  );
  const cards = firstMessage.board.sessions.flatMap(
    (s: { cards: { status: string }[] }) => s.cards,
  );
  expect(
    cards.map((c: { status: string }) => c.status),
    "r1's first message is the BoardLoaded that drew no card",
  ).toEqual(["sent"]);

  const seq = Number(readFileSync(join(folder, "seq"), "utf8"));
  const replay = join(first.dir, "replay");
  cpSync(folder, join(replay, "reports", "r1"), { recursive: true });
  const copiedLog = join(replay, "log.jsonl");
  const logLines = readFileSync(join(first.dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  writeFileSync(copiedLog, logLines.slice(0, seq).join("\n") + "\n");
  const second = await startServer([], copiedLog);
  servers.push(second);
  addShopUnit(second);

  const agent = await (
    await browser.newContext({ viewport: { width: 800, height: 300 } })
  ).newPage();
  await agent.goto(`${second.url}/?report=r1`);

  await expect(agent.locator("#card-c2")).toContainText("Which host?");
  await expect(
    shopProject(agent),
    "the second docket's page shows /work/shop folded",
  ).toHaveAttribute("data-state", "folded");
});

test("a refused report keeps the box open and says why", async ({
  page,
}) => {
  const server = await startServer();
  servers.push(server);
  const big = join(server.dir, "big.bin");
  writeFileSync(big, Buffer.alloc(33 * 1024 * 1024));

  await page.goto(`${server.url}/`);
  await page.mouse.click(1, 1);
  await page.keyboard.press("~");
  await expect(page.locator("#report-text")).toBeFocused();
  await page.keyboard.type("too big");
  await page.locator("#report-files").setInputFiles(big);
  await page.locator("#report-text").press("Enter");

  await expect(page.locator("#report-error")).toHaveText(
    "attachments over 32 MiB",
  );
  await expect(page.locator("#report-box")).toBeVisible();
  await expect(page.locator("#report-text")).toHaveValue("too big");
  expect(
    existsSync(join(server.dir, "reports", "r1")),
    "no report should be filed",
  ).toBe(false);
  expect(
    readFileSync(join(server.dir, "log.jsonl"), "utf8"),
    "the log should hold no report.filed line",
  ).not.toContain("report.filed");
});
