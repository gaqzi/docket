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

// The line you press to fold a project, only while the project reads as blocked.
export const whileBlocked = (header: Locator) => header.and(header.page().locator('[data-blocked="true"]'));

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

// Every project's part of Work, and the name on it.
export const projectsInWork = (page: Page) => page.locator('#work [data-piece="work-project"]');
export const projectName = (project: Locator) => project.locator('[data-part="name"]');

// The sessions in a project's part, what each reads as its name, and of one of
// them its status and how many threads wait.
export const sessionsIn = (project: Locator) => project.locator('[data-piece="work-session"]');
export const sessionNames = (project: Locator) => sessionsIn(project).locator('[data-part="label"]');
export const sessionStatus = (session: Locator) => session.locator('[data-part="status"]');
export const waitingCount = (session: Locator) => session.locator('[data-part="waiting"]');

// The units under a session, the ids listed there, and a unit by its id.
export const unitsIn = (session: Locator) => session.locator('[data-piece="unit"]');
export const unitIds = (session: Locator) => unitsIn(session).locator('[data-part="id"]');
export const unitInWork = (page: Page, id: string) =>
  page.locator('#work [data-piece="unit"]', {
    has: page.locator('[data-part="id"]', { hasText: new RegExp(`^${id}$`) }),
  });

// Where you press a unit, and what it shows once you have.
export const unitTitle = (unit: Locator) => unit.locator('[data-part="title"]');
export const unitIcon = (unit: Locator) => unit.locator('[data-part="icon"]');
export const unitButton = (unit: Locator) => unit.getByRole("button");
export const beadLink = (unit: Locator) => unit.locator('[data-part="id"] a[data-part="bead-link"]');
export const unitDetails = (unit: Locator) => unit.locator('[data-part="details"]');

// A session's part of Work, by the name it reads, all of it.
export const sessionInWork = (page: Page, name: string) =>
  page.locator('#work [data-piece="work-session"]').filter({
    has: page.locator('[data-part="label"]', { hasText: new RegExp(`^${name}$`) }),
  });

// What you press to write to a session, the box that opens, and the field and
// Cancel in the box.
export const messageButton = (session: Locator) => session.locator('[data-part="message-button"]');
export const messageBox = (session: Locator) => session.locator('[data-part="message-box"]');
export const boxField = (box: Locator) => box.locator("textarea");
export const boxCancel = (box: Locator) => box.locator('[data-part="cancel"]');

// A message under a session, and what it says: its text, whether the session
// has picked it up, that docket does not have it yet, and why docket refused it.
export const messageOn = (session: Locator) => session.locator('[data-part="message"]');
export const messageText = (message: Locator) => message.locator('[data-part="message-text"]');
export const messageState = (message: Locator) => message.locator('[data-part="message-state"]');
export const messageUnsent = (message: Locator) => message.locator('[data-part="unsent"]');
export const messageRefused = (message: Locator) => message.locator('[data-part="refused"]');

// The line drawn down the left side of a session: the session's left border.
export const lineDownTheLeft = (session: Locator) =>
  session.evaluate((el) => {
    const s = getComputedStyle(el);
    return {
      width: parseFloat(s.borderLeftWidth),
      style: s.borderLeftStyle,
      color: s.borderLeftColor,
    };
  });

// What Work reads when no session has anything on it.
export const noAgents = (page: Page) => page.locator('[data-piece="no-agents"]');
