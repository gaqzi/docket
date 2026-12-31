// What you do on Trends, and what you see of it there.

import { Page } from "@playwright/test";
import { dirname, join } from "node:path";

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

// The log lines of a Trends with all its parts: the shop's stories, one of
// which stands out, another project whose work got worse, and an epic of the
// shop built as one. The long title is one a phone has to wrap, and the other
// project's name sorts before the shop's, so that the shop is the one shown.
export function fullPageLines(shop: string): string {
  const other = join(dirname(shop), "annex-with-a-much-longer-name");
  const lines = (worseStoryLines(shop, 100) + worseStoryLines(other))
    .trimEnd().split("\n").map((line) => JSON.parse(line));
  const closedAt = lines[119].data.closedAt;
  const epic = {
    project: shop, bead: "sh-900", title: "Open one package for one change in the server", type: "epic", closedAt,
    rule: 2, deliveryMinutes: 60, workingMinutes: 962, models: {}, roles: [],
  };
  lines.push({ at: closedAt, session: "", action: "bead.cost", data: epic });
  return lines.map((line, i) => `${JSON.stringify({ ...line, seq: i + 1 })}\n`).join("");
}
