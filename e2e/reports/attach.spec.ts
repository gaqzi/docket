// Browser tests of the report box's drop area, the dashed area that takes
// files by drop or by click. A drop, the file chooser and the Tab order are
// seen only by a browser, so they alone prove that a click, and Tab then
// Enter from the report text, open the chooser, and that a dropped file is
// listed below the area and filed with the report.
//
// Its cases are tested in web/tests/Reports/ReporterTest.elm (the box's
// controls), web/tests/Reports/ReportQueueTest.elm (filing),
// internal/server/reports_test.go (the attachments a report takes and refuses)
// and e2e/page/style-guide.spec.ts (the area's look and states).

import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { startServer, Server } from "../helpers/docket";

const servers: Server[] = [];

test.afterAll(() => {
  for (const s of servers) s.stop();
});

test.use({ viewport: { width: 800, height: 600 } });

const dropArea = '[data-part="dropzone"]';

test("clicking the drop area opens the file chooser", async ({ page }) => {
  const server = await startServer();
  servers.push(server);
  await page.goto(`${server.url}/`);
  await page.keyboard.press("~");
  await expect(page.locator("#report-box")).toBeVisible();
  const area = page.locator(dropArea);
  await expect(area).toHaveText("Drop files here, or click to choose");
  const input = await page.locator("#report-files").boundingBox();
  expect(
    input!.width <= 1 && input!.height <= 1,
    "the file input should be visually hidden, its button and text with it",
  ).toBe(true);

  const chooser = page.waitForEvent("filechooser", { timeout: 3000 });
  await area.click();

  expect(await chooser, "a click should open the file chooser").toBeTruthy();

  await test.step("Tab from the report text and Enter open it", async () => {
    await page.locator("#report-text").focus();
    // Registered first: Playwright switches chooser interception on by a
    // message it does not wait on, so it needs a round trip (Tab, the focus
    // check) before Enter is pressed.
    const again = page.waitForEvent("filechooser", { timeout: 10_000 });

    await page.keyboard.press("Tab");

    await expect(
      page.locator("#report-files"),
      "Tab from the report text should land on the file input",
    ).toBeFocused();
    await page.keyboard.press("Enter");
    expect(await again, "Enter should open the file chooser").toBeTruthy();
  });
});

test("a file dropped on the drop area is filed with the report", async ({
  page,
}) => {
  const server = await startServer();
  servers.push(server);
  await page.goto(`${server.url}/`);
  await page.keyboard.press("~");
  await expect(page.locator("#report-box")).toBeVisible();
  await page.locator("#report-text").fill("the File button looks odd");

  const transfer = await page.evaluateHandle(() => {
    const dt = new DataTransfer();
    dt.items.add(new File(["png"], "screen.png", { type: "image/png" }));
    return dt;
  });
  await page.locator(dropArea).dispatchEvent("drop", { dataTransfer: transfer });
  const name = page.locator("#report-box").getByText("screen.png");
  await expect(name).toBeVisible();
  const areaBox = await page.locator(dropArea).boundingBox();
  const nameBox = await name.boundingBox();
  expect(
    nameBox!.y,
    "the file name should sit below the drop area",
  ).toBeGreaterThanOrEqual(areaBox!.y + areaBox!.height);
  await expect(
    page.locator(dropArea).getByText("screen.png"),
    "the file name should not be inside the drop area",
  ).toHaveCount(0);
  await page.locator("#report-send").click();

  await expect(page.locator("#report-notice")).toHaveText("Filed r1");
  const lines = readFileSync(join(server.dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  const last = JSON.parse(lines[lines.length - 1]);
  expect(last.action, "the log should end with the report.filed line").toBe(
    "report.filed",
  );
  expect(last.data.attachments).toEqual(["screen.png"]);
});
