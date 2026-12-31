// What you do on Trends, and what you see of it there.

import { Page } from "@playwright/test";

export const projectPicker = (page: Page) => page.getByRole("combobox", { name: "Project" });

// The dot of the story in the chart of working time, its first.
export const storyDot = (page: Page, id: string) => page.getByRole("button", { name: new RegExp(`^${id}, `) }).first();

// The box over the charts, which says whether the work got worse.
export const verdict = (page: Page) => page.locator('[data-piece="trends"] [data-part="verdict"]');
