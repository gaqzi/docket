// What you see and do on Work. This is the one place that knows its markup.

import type { Locator, Page } from "@playwright/test";

// A project's part of Work, by its name, and the line you press to fold it.
export const projectInWork = (page: Page, name: string) =>
  page.locator('#work [data-piece="work-project"]', {
    has: page.locator('[data-part="header"] [data-part="name"]', { hasText: new RegExp(`^${name}$`) }),
  });
export const projectHeader = (project: Locator) => project.locator('[data-part="header"]');

// A project only while it is folded, and only while it is unfolded.
export const whileFolded = (project: Locator) => project.and(project.page().locator('[data-state="folded"]'));
export const whileUnfolded = (project: Locator) => project.and(project.page().locator('[data-state="unfolded"]'));

// The line of a session in a project's part, by what it reads.
export const sessionLine = (project: Locator, name: string) =>
  project.locator('[data-piece="work-session"]', { hasText: name });

const lineId = (project: string, session: string) => `work-line/${project}/${session}`;

// The line of a session by the project's name and the session's id, and the row
// of that line.
export const lineOf = (page: Page, project: string, session: string) =>
  page.locator(`[data-piece="work-session"][id="${lineId(project, session)}"]`);
export const sessionRow = (line: Locator) => line.locator(".session-line");

// From here on the page finds no line of that session when it looks it up by
// its id.
export const loseLineById = (page: Page, project: string, session: string) =>
  page.evaluate((gone) => {
    const find = document.getElementById.bind(document);
    document.getElementById = (id) => (id === gone ? null : find(id));
  }, lineId(project, session));
