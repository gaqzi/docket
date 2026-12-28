// What you see and do with a report. This is the one place that knows its
// markup.

import type { Page } from "@playwright/test";

// The form you write a report in, only while it is open, and its text field.
export const reportForm = (page: Page) => page.locator("#report-box");
export const reportField = (page: Page) => page.locator("#report-text");
