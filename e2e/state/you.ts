// What the page keeps of your changes that docket does not have yet. This is the
// one place that knows where.

import type { Page } from "@playwright/test";

// The changes the page keeps in its storage for after a reload.
export const keptChanges = (page: Page) =>
  page.evaluate(() => JSON.parse(localStorage.getItem("docket.unsent") ?? "[]"));
