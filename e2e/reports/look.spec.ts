// Browser tests of how the report box looks. They alone prove where it opens
// and how wide it is, on a phone and in a desktop window.
// The cases: the Elm and Go tests of reports.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { barBottom, box, fontSize, openAtWidth, openOnPhone, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";

const question =
  "Which port should the proxy listen on while the old one is still bound?";

let server: Server;

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => server?.stop());

// The one card behind the report box.
const askForThePort = () =>
  session(server.url, "s1", "/work/shop").asks([
    { question, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
  ]);

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

test("the report box fits a phone", async ({ browser }) => {
  await askForThePort();
  const { page, context } = await openOnPhone(browser, server.url);
  await expect(page.locator("#card-c1")).toContainText(question);

  await test.step("the report box", async () => {
    await page.locator("#report-button").tap();

    const b = await box(page.locator("#report-box"));
    expect(b.left, "the box should be 8 pixels inside the left edge").toBeCloseTo(
      8,
      1,
    );
    expect(b.right, "the box should be 8 pixels inside the right edge").toBeCloseTo(
      390 - 8,
      1,
    );
    await expectNoSidewaysScroll(page);
    expect(b.top, "the box should open below the bar").toBeGreaterThanOrEqual(await barBottom(page));
  });

  const reportText = page.locator('#report-box textarea[data-part="text"]');

  await test.step("the report box's field is big enough not to zoom the phone", async () => {
    expect(
      await fontSize(reportText),
      "the report field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("held sideways, the report box's field is big enough not to zoom the phone", async () => {
    await page.setViewportSize({ width: 844, height: 390 });

    expect(
      await fontSize(reportText),
      "the report field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await context.close();
});

test("a desktop window keeps its report box width", async ({ page }) => {
  await askForThePort();
  await openAtWidth(page, server.url, 1280);
  await expect(page.locator("#card-c1")).toContainText(question);

  await page.locator("#report-button").click();

  const b = await box(page.locator("#report-box"));
  expect(b.right - b.left, "the report box should be 320 pixels wide").toBe(320);
});
