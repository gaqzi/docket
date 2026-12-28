// That a report you file over a patchy connection reaches docket once, and that it
// and its files are kept across a reload until filed, put back or discarded.
// The cases: the Elm and Go tests of reports.

import { test, expect, Page } from "@playwright/test";
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Server, linesInLog, startServer } from "../helpers/docket";
import { barBottom, box, reportButton, reportField, filedLine, reportForm } from "../helpers/screen";
import {
  cancelButton, discardButton, fileReportButton, fileInput, putBackButton, unsentList, unsentReports, unsentState,
} from "./you";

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

test("a report you file over a patchy connection is filed once", async ({ page }) => {
  test.setTimeout(120_000);
  const server = await startServer();
  servers.push(server);
  const shot = join(server.dir, "shot.png");
  writeFileSync(shot, png);
  const filedTexts = () => linesInLog(server, "report.filed").map((l) => l.data.text);

  const form = reportForm(page);
  const text = reportField(page);
  const files = fileInput(page);
  const list = unsentList(page);
  const entry = unsentReports(page);
  const state = unsentState(page);
  const filed = filedLine(page);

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
  await reportButton(page).click();
  await text.fill("slow on bus");

  await fileReportButton(page).click();

  await test.step("you press File, and the box empties and keeps your cursor", async () => {
    await expect(form).toBeVisible();
    await expect(text).toHaveValue("");
    await expect(text).toBeFocused();
  });

  await test.step("your report is listed below the buttons, and below the bar once you close the box", async () => {
    await expect(entry).toContainText("slow on bus");
    const listed = await box(list);
    expect(listed.top, "the list should be below File").toBeGreaterThanOrEqual(
      (await box(fileReportButton(page))).bottom,
    );
    expect(listed.top, "the list should be below Cancel").toBeGreaterThanOrEqual(
      (await box(cancelButton(page))).bottom,
    );

    await cancelButton(page).click();

    await expect(form).toHaveCount(0);
    await expect(list).toHaveCSS("position", "fixed");
    await expect(list).toHaveCSS("right", "8px");
    expect(
      (await box(list)).top,
      "the list should be below the bar",
    ).toBeGreaterThanOrEqual(await barBottom(page));
  });

  await test.step("the reply is lost, and your report is filed once", async () => {
    // The page's resend goes to the real docket, which must file the report once.
    await expect
      .poll(() => changes.length, { message: "the report should be sent again" })
      .toBe(2);
    expect(changes[1], "the resend carries the same change id").toBe(changes[0]);

    await test.step("it is confirmed while you write the next one, and your cursor stays", async () => {
      await reportButton(page).click();
      await text.fill("the next one");

      release();

      await expect(filed).toHaveText("Filed r1");
      await expect(text).toBeFocused();
      await expect(text).toHaveValue("the next one");
    });

    await expect(list).toHaveCount(0);
    expect(filedTexts(), "one report.filed line").toEqual(["slow on bus"]);
    expect(readdirSync(join(server.dir, "reports"))).toEqual(["r1"]);
    await cancelButton(page).click();
  });

  mode = "fail";
  await reportButton(page).click();
  await text.fill("with a picture");
  await files.setInputFiles(shot);
  await expect(form.getByText("shot.png", { exact: true })).toBeVisible();

  await fileReportButton(page).click();

  await expect(entry).toContainText("with a picture");
  await expect(state).toHaveText("Waiting for a connection");

  await test.step("you choose the same file again after filing", async () => {
    await expect(form.getByText("shot.png", { exact: true })).toHaveCount(0);
    await expect(files).toHaveValue("");

    await files.setInputFiles(shot);

    await expect(form.getByText("shot.png", { exact: true })).toBeVisible();
    await cancelButton(page).click();
  });

  await test.step("you reload, and your unsent report is still listed", async () => {
    await page.reload();

    await expect(entry).toHaveCount(1);
    await expect(entry).toContainText("with a picture");
    expect(await storedReports(page), "the report is still stored").toBe(1);
    expect(filedTexts(), "nothing more has been filed").toEqual(["slow on bus"]);
  });

  await test.step("sends work again, and it is filed with its file", async () => {
    mode = "send";

    // The wait before the next attempt may have grown to several seconds.
    await expect(filed).toHaveText("Filed r2", { timeout: 15_000 });
    await expect(list).toHaveCount(0);
    expect(filedTexts()).toEqual(["slow on bus", "with a picture"]);
    expect(readFileSync(join(server.dir, "reports", "r2", "shot.png"))).toEqual(png);
    await expect
      .poll(() => storedReports(page), { message: "the report should leave storage" })
      .toBe(0);
  });

  await test.step("docket refuses a report, and Put back brings back its text and file", async () => {
    mode = "refuse";
    await reportButton(page).click();
    await text.fill("too big");
    await files.setInputFiles(shot);
    await expect(form.getByText("shot.png", { exact: true })).toBeVisible();
    await fileReportButton(page).click();
    await expect(state).toHaveText("Not filed: attachments over 32 MiB");

    // After a reload the page holds no file of its own.
    await page.reload();
    await expect(state).toHaveText("Not filed: attachments over 32 MiB");
    await putBackButton(page).click();

    await expect(text).toHaveValue("too big");
    await expect(form.getByText("shot.png", { exact: true })).toBeVisible();
    await expect(list).toHaveCount(0);
    await expect
      .poll(() => storedReports(page), { message: "the report should leave storage" })
      .toBe(0);
  });

  await test.step("you press Discard, and the refused report is gone", async () => {
    await fileReportButton(page).click();
    await expect(state).toHaveText("Not filed: attachments over 32 MiB");

    await discardButton(page).click();

    await expect(list).toHaveCount(0);
    await expect
      .poll(() => storedReports(page), { message: "the report should leave storage" })
      .toBe(0);
  });
});
