// That you file a report with ~ and Enter, and its saved page opens on a second
// docket as it was, without a write: filed and restored end to end.
// The cases: the Elm and Go tests of reports.

import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import {
  cpSync,
  readdirSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { barBottom, reportField, filedLine, reportForm } from "../helpers/screen";
import {
  activeLabel, activeLabels, answeredLabel, detail, fields, openDetails, stack, thread, whileElsewhere, whileOn,
} from "../threads/you";
import { fileInput } from "./you";

const root = resolve(__dirname, "..", "..");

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

test.use({ viewport: { width: 800, height: 300 } });

test("you file a report, and its saved page opens as it was", async ({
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
    if (new URL(r.url()).pathname === "/api/snapshot" && r.status() === 304) {
      unchanged++;
    }
  });
  await page.clock.install();
  await page.goto(`${first.url}/`);
  const asked = thread(page, "Which port?");
  await expect(asked).toContainText("Which port?");
  // The page sits idle over 3 polls before you touch it, so that the report
  // filed below is also an idle page's report, and these real 304 polls must
  // leave its history alone.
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
  const today = (await detail(asked).elementHandle())!;
  const detailSettled = today.evaluate(
    (el) =>
      new Promise<void>((resolve) => {
        el.addEventListener(
          "toggle",
          () => setTimeout(resolve, 0),
          { once: true },
        );
      }),
  );
  await asked.getByText("Today", { exact: true }).click();
  await expect(openDetails(asked)).toHaveCount(1);
  await detailSettled;
  // Opening the detail has the page jump, a few frames later, until the
  // detail's end is at the end of the reading space: the window's 300 px less
  // the 142 px kept at its bottom. A scroll made before that jump lands would
  // be undone by it.
  await expect
    .poll(
      async () => {
        const box = (await detail(asked).boundingBox())!;
        return Math.abs(box.y + box.height - (300 - 142));
      },
      { message: "the page should rest with the detail's end at the reading space's end" },
    )
    .toBeLessThanOrEqual(1);
  await fields(asked).fill("maybe 80");
  await page.evaluate(() => window.scrollTo(0, 150));
  expect(
    await page.evaluate(() => window.scrollY),
    "the page should be tall enough to scroll",
  ).toBeGreaterThan(0);

  await page.mouse.click(1, 1);
  await page.keyboard.press("~");

  await expect(reportForm(page)).toBeVisible();
  await expect(reportField(page)).toBeFocused();
  await expect(fields(asked)).toHaveValue("maybe 80");
  // No element on the page carries an inline style.
  await expect(page.locator("[style]")).toHaveCount(0);

  await page.keyboard.type("the suggested mark is easy to miss");
  const picture = join(state, "card.png");
  writeFileSync(picture, png);
  await fileInput(page).setInputFiles(picture);
  const scrolledTo = await page.evaluate(() => window.scrollY);
  expect(scrolledTo, "the page is scrolled when Enter is pressed").toBeGreaterThan(0);
  await reportField(page).press("Enter");

  await expect(filedLine(page)).toHaveText("Filed r1");
  // The line that says so has a fixed place, below the bar.
  await expect(filedLine(page)).toHaveCSS("position", "fixed");
  const bottom = await barBottom(page);
  expect(
    (await filedLine(page).boundingBox())!.y,
    "the line that says it was filed should be below the bar",
  ).toBeGreaterThanOrEqual(bottom);
  await expect(filedLine(page)).toHaveCSS("right", "8px");
  await expect(reportForm(page)).toBeVisible();
  await expect(reportField(page)).toHaveValue("");
  // No element on the page carries an inline style.
  await expect(page.locator("[style]")).toHaveCount(0);
  await expect(openDetails(asked)).toHaveCount(1);

  const answered = await request.post(`${first.url}/api/threads/c1/answer`, {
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
  const types: string[] = kept.messages.map((m: { type: string }) => m.type);
  const toggled = types.indexOf("DetailToggled");
  const typed = types.indexOf("TypedChanged");
  expect(
    kept.messages,
    "each message holds its step's name and nothing else",
  ).toEqual(types.map((type) => ({ type })));
  expect(
    toggled >= 0 && toggled < typed,
    `the detail comes before the typing in ${JSON.stringify(types)}`,
  ).toBe(true);
  expect(kept.scroll.y, "the scroll at filing is kept").toBe(scrolledTo);
  expect(typeof kept.scroll.x).toBe("number");

  await test.step("you filed after the page sat idle, and the report holds one BoardLoaded and no Tick", async () => {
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

  await test.step("the upload names each thread instead of sending its text", async () => {
    const uploaded = await page.evaluate(
      () => (window as unknown as { uploadedPages: string[] }).uploadedPages,
    );
    expect(uploaded, "the report is uploaded once").toHaveLength(1);
    const [part] = uploaded;
    expect(
      JSON.parse(part).model.board.sessions.flatMap(
        (s: { cards: unknown[] }) => s.cards,
      ),
      "the page part names the threads by reference",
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

  await test.step("you press Escape, and the report box closes", async () => {
    await expect(reportField(page)).toBeFocused();

    await reportField(page).press("Escape");

    await expect(reportForm(page)).toHaveCount(0);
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
  // The page polls /api/snapshot again once the report is restored, a poll after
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

  // These checks show that the folder holds the threads whole, though the
  // upload names them by reference: no poll of /api/snapshot gave the page the
  // question and the detail it draws.
  const restored = thread(agent, "Which port?");
  await expect(restored).toContainText("Which port?");
  await expect(openDetails(restored)).toHaveCount(1);
  await expect(openDetails(restored)).toContainText("We use 4747.");
  await expect(fields(restored)).toHaveValue("maybe 80");
  await expect(
    answeredLabel(restored),
    "the restored page shows c1 as filed, unanswered",
  ).toHaveCount(0);
  const fromSecond = await (
    await request.get(`${second.url}/api/snapshot`)
  ).json();
  expect(
    fromSecond.sessions[0].cards[0].answer,
    "the second server's log is cut at the report, so c1 is unanswered",
  ).toBe("");
  await expect(
    reportForm(agent),
    "the restored page should have the reporter box closed",
  ).toHaveCount(0);

  await test.step("you are on the thread you were on when you filed", async () => {
    expect(
      readFileSync(join(folder, "page.json"), "utf8"),
      "the report records which thread you were on",
    ).toContain("CardFocused");
    await expect(whileOn(restored)).toHaveCount(1);
    await expect(activeLabel(stack(agent, "s1"))).toHaveText("active");
    await expect(
      activeLabels(agent),
      "no other stack is active",
    ).toHaveCount(1);
    await expect(whileElsewhere(thread(agent, "Question of story-2?"))).toHaveCount(1);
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
    duringRestore.filter((r) => r === "GET /api/snapshot"),
    "restoring should not poll /api/snapshot",
  ).toEqual([]);
  await expect
    .poll(() => agent.evaluate(() => window.scrollY), {
      message: "the recorded scroll should be applied after the restore",
    })
    .toBe(scrolledTo);

  await agent.clock.runFor(1500);
  await expect
    .poll(() => requests.filter((r) => r === "GET /api/snapshot").length, {
      message: "the restored page should poll /api/snapshot again",
    })
    .toBeGreaterThan(0);
  expect(
    readFileSync(copiedLog),
    "opening the report should leave the copy's log unchanged",
  ).toEqual(before);
});
