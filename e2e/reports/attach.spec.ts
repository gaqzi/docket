// That you choose a file for a report by click and by key, and drop one that is
// then filed with it, which only a browser shows.
// The cases: the Elm and Go tests of reports.

import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { startServer, Server } from "../helpers/docket";
import { box, reportField, filedLine, reportForm } from "../helpers/screen";
import { dropArea, dropFile, fileReportButton, fileInput } from "./you";

const servers: Server[] = [];

test.afterAll(() => {
  for (const s of servers) s.stop();
});

test.use({ viewport: { width: 800, height: 600 } });

test("you choose a file by click and by key", async ({ page }) => {
  const server = await startServer();
  servers.push(server);
  await page.goto(`${server.url}/`);
  await page.keyboard.press("~");
  await expect(reportForm(page)).toBeVisible();
  const area = dropArea(page);
  await expect(area).toHaveText("Drop files here, or click to choose");
  const input = await fileInput(page).boundingBox();
  expect(
    input!.width <= 1 && input!.height <= 1,
    "the file input should be visually hidden, its button and text with it",
  ).toBe(true);

  const chooser = page.waitForEvent("filechooser", { timeout: 3000 });
  await area.click();

  expect(await chooser, "a click should open the file chooser").toBeTruthy();

  await test.step("you press Tab from the report text, then Enter, and the chooser opens", async () => {
    await reportField(page).focus();
    // Registered first: Playwright switches chooser interception on by a
    // message it does not wait on, so it needs a round trip (Tab, the focus
    // check) before Enter is pressed.
    const again = page.waitForEvent("filechooser", { timeout: 10_000 });

    await page.keyboard.press("Tab");

    await expect(
      fileInput(page),
      "Tab from the report text should land on the file input",
    ).toBeFocused();
    await page.keyboard.press("Enter");
    expect(await again, "Enter should open the file chooser").toBeTruthy();
  });
});

test("you drop a file, and it is filed with the report", async ({
  page,
}) => {
  const server = await startServer();
  servers.push(server);
  await page.goto(`${server.url}/`);
  await page.keyboard.press("~");
  await expect(reportForm(page)).toBeVisible();
  await reportField(page).fill("the File button looks odd");

  await dropFile(page, "screen.png");
  const name = reportForm(page).getByText("screen.png");
  await expect(name).toBeVisible();
  const areaEdges = await box(dropArea(page));
  const nameEdges = await box(name);
  expect(
    nameEdges.top,
    "the file name should sit below the drop area",
  ).toBeGreaterThanOrEqual(areaEdges.bottom);
  await expect(
    dropArea(page).getByText("screen.png"),
    "the file name should not be inside the drop area",
  ).toHaveCount(0);
  await fileReportButton(page).click();

  await expect(filedLine(page)).toHaveText("Filed r1");
  const lines = readFileSync(join(server.dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  const last = JSON.parse(lines[lines.length - 1]);
  expect(last.action, "the log should end with the report.filed line").toBe(
    "report.filed",
  );
  expect(last.data.attachments).toEqual(["screen.png"]);
});
