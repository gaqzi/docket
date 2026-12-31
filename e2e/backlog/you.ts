// What you see and do on the Backlog. This is the one place that knows its
// markup.

import type { APIRequestContext, Locator, Page } from "@playwright/test";
import { projectKnown } from "../helpers/project";

// Opens the Backlog on the docket at url. The page reads only every 15 s, so
// the project alpha is waited for before the page opens.
export async function openBacklog(page: Page, request: APIRequestContext, url: string) {
  await projectKnown(request, url, "alpha");
  await page.goto(`${url}/backlog`);
}

// A project's part of the Backlog, its name, the line you press to fold it, and
// the ids it lists.
const projectPart = (page: Page) => page.locator('section[data-piece="backlog-project"]');
export const projectNames = (page: Page) => projectPart(page).locator('[data-part="name"]');
export const projectLine = (page: Page) => projectPart(page).locator('button[data-part="header"]');
export const listedIds = (page: Page) => projectPart(page).locator('[data-part="id"]');

// What each listed bead says of itself, in the page's order.
export const listedBeads = (page: Page) =>
  projectPart(page)
    .locator('[data-part="bead"]')
    .evaluateAll((rows) =>
      rows.map((row) => {
        const text = (part: string) => row.querySelector(`[data-part="${part}"]`)?.textContent;
        return { id: text("id"), title: text("title"), status: text("status"), priority: text("priority") };
      }),
    );

// What a project's line says, and the ids listed under it.
export const projectShown = (page: Page) =>
  projectPart(page).evaluate((el) => {
    const line = el.querySelector('button[data-part="header"]');
    const text = (part: string) => line?.querySelector(`[data-part="${part}"]`)?.textContent;
    return {
      expanded: line?.getAttribute("aria-expanded"),
      mark: line?.firstElementChild?.textContent,
      name: text("name"),
      count: text("count"),
      beads: Array.from(el.querySelectorAll('[data-part="bead"] [data-part="id"]'), (id) => id.textContent),
    };
  });

// A listed title, by all it reads.
export const listedTitle = (page: Page, title: string) =>
  projectPart(page).locator('[data-part="title"]').getByText(title, { exact: true });

// The listed beads you are on.
export const focusedBeads = (page: Page) => projectPart(page).locator('[data-place="focused"]');

// A bead, by its id.
export const bead = (page: Page, id: string) =>
  page.locator('[data-part="bead"]').filter({
    has: page.locator('[data-part="id"]', { hasText: new RegExp(`^${id}$`) }),
  });

// A bead only while you are on it, and only while you are not.
export const whileOn = (bead: Locator) => bead.and(bead.page().locator('[data-place="focused"]'));
export const whileElsewhere = (bead: Locator) => bead.and(bead.page().locator('[data-place="none"]'));

// Where you press a bead: its title, and its id.
export const titleOf = (bead: Locator) => bead.locator('[data-part="title"]');
export const idOf = (bead: Locator, id: string) => bead.locator('[data-part="id"]').getByText(id);

// A bead's priority, the mark of a change that docket does not have yet, the
// choices a press or p brings up, and the one of them that is the bead's now.
export const priorityOf = (bead: Locator) => bead.locator('[data-part="priority"]');
export const unsentOf = (bead: Locator) => bead.locator('[data-part="unsent"]');
export const choicesOf = (bead: Locator) => bead.locator('[data-part="choices"]');
export const currentChoice = (bead: Locator) => choicesOf(bead).locator('[aria-current="true"]');

// Puts 300 px over the listed beads and 1000 px under the page.
export const addRoomAround = (page: Page) =>
  page.evaluate(() => {
    document.querySelector<HTMLElement>('[data-piece="backlog-project"]')!.style.marginTop = "300px";
    document.body.style.paddingBottom = "1000px";
  });

const scheduler = (page: Page) => page.locator('[data-piece="scheduler"]');
const switchButton = (page: Page, label: string) => scheduler(page).getByRole("button", { name: label, exact: true });

export const startButton = (page: Page) => switchButton(page, "Start the scheduler");
export const stopButton = (page: Page) => switchButton(page, "Stop the scheduler");

// Whether the scheduler reads on or off, and the mark of a press that docket
// does not have yet.
export const schedulerState = (page: Page) => scheduler(page).locator('[data-part="state"]');
export const schedulerUnsent = (page: Page) => scheduler(page).locator('[data-part="unsent"]');

// The field "Slots" under the switch, and the mark of a number that docket does
// not have yet.
const slots = (page: Page) => scheduler(page).locator('[data-part="slots"]');

export const slotsField = (page: Page) => slots(page).getByRole("spinbutton", { name: "Slots" });
export const slotsUnsent = (page: Page) => slots(page).locator('[data-part="unsent"]');
export const slotsRefused = (page: Page) => slots(page).locator('[data-part="refused"]');

// The list of what holds the backlog back: an entry's number behind it, the
// button that unfolds it, and each bead unfolded, with the bead it stands under.
const holding = (page: Page) => page.locator('section[data-piece="holding"]');

export const unfoldButton = (page: Page, behind: string) =>
  holding(page).getByRole("button", { name: behind, exact: true });

export const unfoldedRows = (page: Page) =>
  holding(page)
    .locator('[data-part="row"]')
    .evaluateAll((rows) =>
      rows.map((row) => ({
        id: row.getAttribute("data-bead"),
        under: row.parentElement?.closest("[data-bead]")?.getAttribute("data-bead"),
      })),
    );
