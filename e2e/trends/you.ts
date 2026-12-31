// What you do on Trends, and what you see of it there.

import { Page } from "@playwright/test";

export const projectPicker = (page: Page) => page.getByRole("combobox", { name: "Project" });

// The dot of the story in the chart of working time, its first.
export const storyDot = (page: Page, id: string) => page.getByRole("button", { name: new RegExp(`^${id}, `) }).first();

// The box over the charts, which says whether the work got worse.
export const verdict = (page: Page) => page.locator('[data-piece="trends"] [data-part="verdict"]');

export const trendsSection = (page: Page) => page.locator('[data-piece="trends"]');

export const shownDay = (page: Page) => trendsSection(page).locator('[data-part="day"]');

export const dayButton = (page: Page, name: string) => trendsSection(page).getByRole("button", { name, exact: true });

// Log lines as cost looks leave them, of 90 stories of the project and then 30
// whose agents took more tokens, 21 of them of one epic, all closed days before today wherever the test
// runs. The last one, sh-119, took minutesOfLast working minutes.
export function worseStoryLines(project: string, minutesOfLast = 40): string {
  const first = Date.now() - 200 * 60 * 60 * 1000;
  return Array.from({ length: 120 }, (_, i) => {
    const closedAt = new Date(first + i * 60 * 1000).toISOString().replace(/\.\d+Z$/, "Z");
    const green = {
      role: "green", runs: 1, workingMinutes: 1, purposes: [],
      models: { opus: { freshInputTokens: 0, writtenInputTokens: 0, cachedInputTokens: i < 90 ? 8e6 : 13e6, outputTokens: 0 } },
    };
    const cost = {
      project, bead: `sh-${i}`, title: `Story ${i}`, type: "task", closedAt, rule: 2,
      deliveryMinutes: 60, workingMinutes: i === 119 ? minutesOfLast : 40, models: {}, roles: [green],
      parent: i >= 99 ? { id: "sh-500", title: "Rename the parts" } : undefined,
    };
    return `${JSON.stringify({ seq: i + 1, at: closedAt, session: "", action: "bead.cost", data: cost })}\n`;
  }).join("");
}
