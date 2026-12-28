// The browser test of the queue of unsent reports: a report whose reply is
// lost, one filed while reports fail, a reload while they still fail, sends
// working again, and a report the server refuses. It alone proves that the
// page's resend reaches the real server and files the report once, that
// reports and their attached files are kept in IndexedDB "docket-reports"
// across a reload and leave it once filed, put back or discarded, and what
// only a browser shows: the box emptying with the cursor in its text, the
// cursor staying in the next report when an earlier one is confirmed, where the
// list sits, and the same file being choosable again.
//
// Its cases are tested in:
// - web/tests/Reports/ReportQueueTest.elm: the order of reports, their ids,
//   headers and timeout, the retry waits, the list's texts and buttons, Put
//   back and Discard, what is stored, a page restored from a report.
// - web/tests/Connection/RequestsTest.elm: which replies file, refuse or fail a
//   report.
// - internal/server/change_test.go: a resent report is filed once.
// - e2e/page/style-guide.spec.ts: how the list's entries are painted.

import { test, expect, Page } from "@playwright/test";
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/screen";

const servers: Server[] = [];

test.afterAll(() => {
  for (const s of servers) s.stop();
});

test.use({ viewport: { width: 800, height: 600 } });

// A 1x1 transparent PNG.
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==",
  "base64",
);

// How many reports the page's storage holds. Call it only once the page has
// stored a report: opening a database that is not there would create it empty.
const storedReports = (page: Page) =>
  page.evaluate(
    () =>
      new Promise<number>((done, fail) => {
        const open = indexedDB.open("docket-reports");
        open.onerror = () => fail(open.error);
        open.onsuccess = () => {
          const db = open.result;
          const count = db
            .transaction("docket-reports")
            .objectStore("docket-reports")
            .count();
          count.onerror = () => fail(count.error);
          count.onsuccess = () => {
            db.close();
            done(count.result);
          };
        };
      }),
  );

const bottomOf = async (page: Page, selector: string) => {
  const box = (await page.locator(selector).boundingBox())!;
  return box.y + box.height;
};

test("a report is filed once over a patchy connection", async ({ page }) => {
  test.setTimeout(120_000);
  const server = await startServer();
  servers.push(server);
  const shot = join(server.dir, "shot.png");
  writeFileSync(shot, png);
  const filedLines = () =>
    readFileSync(server.log, "utf8")
      .split("\n")
      .filter((l) => l !== "")
      .map((l) => JSON.parse(l))
      .filter((l) => l.action === "report.filed")
      .map((l) => l.data.text);

  const box = page.locator("#report-box");
  const text = page.locator("#report-text");
  const files = page.locator("#report-files");
  const list = page.locator('[data-piece="unsent-reports"]');
  const entry = list.locator('[data-part="report"]');
  const state = entry.locator('[data-part="state"]');
  const notice = page.locator("#report-notice");

  let mode: "lose one reply" | "fail" | "send" | "refuse" = "lose one reply";
  const changes: string[] = [];
  let release = () => {};
  const released = new Promise<void>((done) => (release = done));
  await page.context().route("**/api/reports", async (route) => {
    changes.push(route.request().headers()["docket-change"]);
    if (mode === "fail") return route.abort();
    if (mode === "refuse") {
      return route.fulfill({
        status: 400,
        contentType: "application/json",
        body: JSON.stringify({ error: "attachments over 32 MiB" }),
      });
    }
    if (mode === "lose one reply") {
      if (changes.length === 1) {
        await route.fetch();
        return route.abort();
      }
      // Held so that the list can be read before the report is confirmed.
      await released;
    }
    return route.continue();
  });
  await page.goto(`${server.url}/`);
  await page.locator("#report-button").click();
  await text.fill("slow on bus");

  await page.locator("#report-send").click();

  await test.step("the box empties and stays open with the cursor in its text", async () => {
    await expect(box).toBeVisible();
    await expect(text).toHaveValue("");
    await expect(text).toBeFocused();
  });

  await test.step("the list sits below the buttons, and below the bar when the box is closed", async () => {
    await expect(entry).toContainText("slow on bus");
    const listed = (await list.boundingBox())!;
    expect(listed.y, "the list should be below File").toBeGreaterThanOrEqual(
      await bottomOf(page, "#report-send"),
    );
    expect(listed.y, "the list should be below Cancel").toBeGreaterThanOrEqual(
      await bottomOf(page, "#report-cancel"),
    );

    await page.locator("#report-cancel").click();

    await expect(box).toHaveCount(0);
    await expect(list).toHaveCSS("position", "fixed");
    await expect(list).toHaveCSS("right", "8px");
    expect(
      (await list.boundingBox())!.y,
      "the list should be below the bar",
    ).toBeGreaterThanOrEqual(await barBottom(page));
  });

  await test.step("a report whose reply was lost is filed once", async () => {
    await expect
      .poll(() => changes.length, { message: "the report should be sent again" })
      .toBe(2);
    expect(changes[1], "the resend carries the same change id").toBe(changes[0]);

    await test.step("its confirmation leaves the cursor in the next report", async () => {
      await page.locator("#report-button").click();
      await text.fill("the next one");

      release();

      await expect(notice).toHaveText("Filed r1");
      await expect(text).toBeFocused();
      await expect(text).toHaveValue("the next one");
    });

    await expect(list).toHaveCount(0);
    expect(filedLines(), "one report.filed line").toEqual(["slow on bus"]);
    expect(readdirSync(join(server.dir, "reports"))).toEqual(["r1"]);
    await page.locator("#report-cancel").click();
  });

  mode = "fail";
  await page.locator("#report-button").click();
  await text.fill("with a picture");
  await files.setInputFiles(shot);
  await expect(box.getByText("shot.png", { exact: true })).toBeVisible();

  await page.locator("#report-send").click();

  await expect(entry).toContainText("with a picture");
  await expect(state).toHaveText("Waiting for a connection");

  await test.step("the same file can be chosen again after filing", async () => {
    await expect(box.getByText("shot.png", { exact: true })).toHaveCount(0);
    await expect(files).toHaveValue("");

    await files.setInputFiles(shot);

    await expect(box.getByText("shot.png", { exact: true })).toBeVisible();
    await page.locator("#report-cancel").click();
  });

  await test.step("an unsent report is listed after a reload", async () => {
    await page.reload();

    await expect(entry).toHaveCount(1);
    await expect(entry).toContainText("with a picture");
    expect(await storedReports(page), "the report is still stored").toBe(1);
    expect(filedLines(), "nothing more has been filed").toEqual(["slow on bus"]);
  });

  await test.step("it is filed, file intact, when sends work again", async () => {
    mode = "send";

    // The wait before the next attempt may have grown to several seconds.
    await expect(notice).toHaveText("Filed r2", { timeout: 15_000 });
    await expect(list).toHaveCount(0);
    expect(filedLines()).toEqual(["slow on bus", "with a picture"]);
    expect(readFileSync(join(server.dir, "reports", "r2", "shot.png"))).toEqual(png);
    await expect
      .poll(() => storedReports(page), { message: "the report should leave storage" })
      .toBe(0);
  });

  await test.step("a refused report put back brings its text and file from storage", async () => {
    mode = "refuse";
    await page.locator("#report-button").click();
    await text.fill("too big");
    await files.setInputFiles(shot);
    await expect(box.getByText("shot.png", { exact: true })).toBeVisible();
    await page.locator("#report-send").click();
    await expect(state).toHaveText("Not filed: attachments over 32 MiB");

    // After a reload the page holds no file of its own.
    await page.reload();
    await expect(state).toHaveText("Not filed: attachments over 32 MiB");
    await page.locator('[data-part="put-back"]').click();

    await expect(text).toHaveValue("too big");
    await expect(box.getByText("shot.png", { exact: true })).toBeVisible();
    await expect(list).toHaveCount(0);
    await expect
      .poll(() => storedReports(page), { message: "the report should leave storage" })
      .toBe(0);
  });

  await test.step("Discard removes a refused report", async () => {
    await page.locator("#report-send").click();
    await expect(state).toHaveText("Not filed: attachments over 32 MiB");

    await page.locator('[data-part="discard"]').click();

    await expect(list).toHaveCount(0);
    await expect
      .poll(() => storedReports(page), { message: "the report should leave storage" })
      .toBe(0);
  });
});
