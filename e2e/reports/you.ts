// What you see and do with reports. This is the one place that knows their
// markup.

import type { Locator, Page } from "@playwright/test";

// What the report form takes files by, and its buttons.
export const dropArea = (page: Page) => page.locator('[data-part="dropzone"]');
export const fileInput = (page: Page) => page.locator("#report-files");
export const fileReportButton = (page: Page) => page.locator("#report-send");
export const cancelButton = (page: Page) => page.locator("#report-cancel");

// Drops a picture of that name on the drop area.
export async function dropFile(page: Page, name: string) {
  const transfer = await page.evaluateHandle((name) => {
    const dt = new DataTransfer();
    dt.items.add(new File(["png"], name, { type: "image/png" }));
    return dt;
  }, name);
  await dropArea(page).dispatchEvent("drop", { dataTransfer: transfer });
}

// The list of reports not sent yet, its reports, what one says of where it
// stands, and the buttons of a refused one.
export const unsentList = (page: Page) => page.locator('[data-piece="unsent-reports"]');
export const unsentReports = (page: Page) => unsentList(page).locator('[data-part="report"]');
export const unsentState = (page: Page) => unsentReports(page).locator('[data-part="state"]');
export const putBackButton = (page: Page) => page.locator('[data-part="put-back"]');
export const discardButton = (page: Page) => page.locator('[data-part="discard"]');

// The button of the list of reports, only while it stands right after Report.
export const reportsButtonAfterReport = (page: Page) =>
  page.locator('#report-button + [data-piece="reports-button"]');

// The list of reports, its two groups, and a group's heading and lines.
export const reportsList = (page: Page) => page.locator('[data-piece="reports-list"]');
export const reportGroup = (page: Page, state: "unhandled" | "in-bead") =>
  reportsList(page).locator(`[data-part="group"][data-state="${state}"]`);
export const groupHeading = (group: Locator) => group.locator('[data-part="heading"]');
export const reportLines = (group: Locator) => group.locator('[data-part="report"]');

// What a line reads: the report's id, time and text, and of the bead it became
// its id, title and status.
export const lineId = (lines: Locator) => lines.locator('[data-part="id"]');
export const lineText = (lines: Locator) => lines.locator('[data-part="text"]');
export const lineTime = (lines: Locator) => lines.locator('[data-part="at"]');
export const lineBead = (lines: Locator) => lines.locator('[data-part="bead"]');
export const lineBeadTitle = (lines: Locator) => lines.locator('[data-part="title"]');
export const lineBeadStatus = (lines: Locator) => lines.locator('[data-part="status"]');

// The id of a bead in the list, which you press to open the bead.
export const beadLink = (page: Page, id: string) =>
  reportsList(page).locator('a[data-part="bead-link"]', { hasText: new RegExp(`^${id}$`) });
