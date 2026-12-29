// That an open page takes what docket has without a reload: when it polls, and
// when docket comes back having lost a line of its log.
// The cases: the Elm and Go tests of state.

import { test, expect, APIRequestContext, Browser, Page } from "@playwright/test";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { restartServer, Server, startServer } from "../helpers/docket";
import { fillDocket } from "../helpers/full-docket";
import { clockStart, drawn, loadedAt, notYet } from "../helpers/screen";
import { session } from "../helpers/session";
import { fields, sessionName, thread, threadIn, underProject } from "../threads/you";

let server: Server;
// The dockets the running test started.
const servers: Server[] = [];

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Runs the held clock up to the given time after the load.
const runUntil = async (page: Page, sinceLoad: number) => {
  const now = await page.evaluate(() => Date.now());
  await page.clock.runFor(loadedAt + sinceLoad - now);
};

test("a new ask shows by itself", async ({ page }) => {
  server = await startServer();
  servers.push(server);
  const post = (id: string, project: string, source: string, question: string) =>
    session(server.url, id, project).asks([{ question }], { source });
  await post("s1", "/work/shop", "story-1", "Which port?");
  await post("s2", "/work/blog", "post-7", "Which title?");
  await post("s3", "/work/shop", "story-4", "Keep the flag?");

  const boardRequests: string[] = [];
  const boardStatuses: number[] = [];
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/snapshot") {
      boardRequests.push(r.url());
    }
  });
  page.on("response", (r) => {
    if (new URL(r.url()).pathname === "/api/snapshot") {
      boardStatuses.push(r.status());
    }
  });
  // Held from before the load, so that a poll comes only when the clock is run.
  await page.clock.install({ time: clockStart });
  await page.clock.pauseAt(new Date(loadedAt));
  const loaded = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/snapshot",
  );
  await page.goto(`${server.url}/`);
  await loaded;
  await page.evaluate(() => {
    (window as unknown as { openedOnce: boolean }).openedOnce = true;
  });

  await drawn(page, () =>
    expect(thread(page, "Keep the flag?")).toContainText("Keep the flag?", notYet),
  );
  await expect(page).toHaveTitle("(3) docket");
  await expect(page.getByRole("heading", { level: 2 })).toHaveText([
    "/work/shop",
    "/work/blog",
  ]);
  const shop = underProject(page, "/work/shop");
  const blog = underProject(page, "/work/blog");
  await expect(sessionName(shop).filter({ hasText: /^s1$/ })).toBeVisible();
  await expect(sessionName(shop).filter({ hasText: /^s3$/ })).toBeVisible();
  await expect(sessionName(shop).filter({ hasText: /^s2$/ })).toHaveCount(0);
  await expect(sessionName(blog).filter({ hasText: /^s2$/ })).toBeVisible();

  const requestsAtLoad = boardRequests.length;
  await post("s2", "/work/blog", "post-7", "Which tags?");

  await test.step("1.4 s after the load: you do not see the new ask yet", async () => {
    await runUntil(page, 1400);

    expect(
      boardRequests.length - requestsAtLoad,
      "the page should make no GET /api/snapshot request before 1.5 s pass",
    ).toBe(0);
    await expect(thread(page, "Which tags?")).toHaveCount(0);
  });

  // The page polls at least every 1.5 s, an Elm test, so with these two steps a
  // new ask shows within 3 s.
  await test.step("1.5 s after the load: you see the new ask under its session", async () => {
    const polled = page.waitForResponse(
      (r) => new URL(r.url()).pathname === "/api/snapshot",
      { timeout: 10_000 },
    );
    await runUntil(page, 1500);
    await polled;

    await drawn(page, () =>
      expect(thread(page, "Which tags?")).toContainText("Which tags?", notYet),
    );
    await expect(threadIn(blog, "Which tags?")).toBeVisible();
    await expect(threadIn(shop, "Which tags?")).toHaveCount(0);
    expect(
      await page.evaluate(
        () => (window as unknown as { openedOnce?: boolean }).openedOnce,
      ),
      "the page should not have reloaded",
    ).toBe(true);
  });

  await test.step("the new ask is shown: the tab's title counts it", async () => {
    await expect(page).toHaveTitle("(4) docket");
  });

  await test.step("docket answers that nothing is new: you still see a later ask", async () => {
    await page.clock.runFor(1500);
    await expect
      .poll(() => boardStatuses.includes(304), {
        message: "a poll with nothing new should be answered 304",
      })
      .toBe(true);

    await post("s1", "/work/shop", "story-1", "Which host?");
    await page.clock.runFor(1500);

    await drawn(page, () =>
      expect(thread(page, "Which host?")).toContainText("Which host?", notYet),
    );
    const seen = boardStatuses.length;
    await page.clock.runFor(1500);
    await expect
      .poll(() => boardStatuses.length > seen, {
        message: "the page should poll again after the change",
      })
      .toBe(true);
    expect(
      boardStatuses[seen],
      "the page's next poll after the change should be answered 304",
    ).toBe(304);
  });
});

async function outOfStepPageCatchesUp(browser: Browser, request: APIRequestContext) {
  const full = await startServer();
  servers.push(full);
  await fillDocket(request, full.url, "/work/shop");
  // The line the restarted docket's log will not hold.
  await session(full.url, "f13", "/work/shop").asks([{ question: "Which disk?", options: ["a", "b"] }]);

  const context = await browser.newContext({ viewport: { width: 800, height: 300 } });
  const page = await context.newPage();
  await page.goto(`${full.url}/`);
  await expect(page.getByText("Which disk?", { exact: true })).toBeVisible();
  // The first thread of the full docket that is shown.
  const answer = fields(thread(page, "Which port for service 0-25?"));
  await answer.click();
  await page.keyboard.type("half an answer");
  await expect(answer).toHaveValue("half an answer");

  // No poll reaches docket until the new ask is posted, so the first one
  // finds the restarted docket back at the page's seq.
  await page.route("**/api/snapshot*", (route) => route.abort());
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

    await session(full.url, "f12", "/work/shop").asks([{ question: "Which host?", options: ["a", "b"] }]);
    await page.unroute("**/api/snapshot*");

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

test("a page ahead of a docket that lost a line catches up, once", async ({ browser, request }) => {
  test.setTimeout(120_000);
  await outOfStepPageCatchesUp(browser, request);
});
