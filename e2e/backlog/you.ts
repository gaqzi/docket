// What you see and do on the Backlog. This is the one place that knows its
// markup.

import type { Page } from "@playwright/test";

const scheduler = (page: Page) => page.locator('[data-piece="scheduler"]');
const switchButton = (page: Page, label: string) => scheduler(page).getByRole("button", { name: label, exact: true });

export const startButton = (page: Page) => switchButton(page, "Start the scheduler");
export const stopButton = (page: Page) => switchButton(page, "Stop the scheduler");

// Whether the scheduler reads on or off, and the mark of a press that docket
// does not have yet.
export const schedulerState = (page: Page) => scheduler(page).locator('[data-part="state"]');
export const schedulerUnsent = (page: Page) => scheduler(page).locator('[data-part="unsent"]');
