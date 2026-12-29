// What you see and do with sessions: starting, renaming, removing and closing
// one. This is the one place that knows their markup.

import type { Locator, Page } from "@playwright/test";

// A first prompt on the threads that reads text, and the part of a folded text
// that opening it shows.
export const firstPromptOn = (page: Page, text: string) =>
  page.locator('[data-part="first-prompt"]', { hasText: text });
export const restOf = (folded: Locator) => folded.locator('[data-part="rest"]');

// What says that a change of yours is not sent yet.
export const notSent = (within: Page | Locator) => within.locator('[data-part="unsent"]');

// The box a rename is typed in, and on one stack or Work line the button that
// opens it, the box's field and Save.
export const renameBox = (within: Page | Locator) => within.locator('[data-part="rename-box"]');
export const renameButtonIn = (place: Locator) => place.locator('[data-part="rename-button"]');
export const renameField = (box: Locator) => box.locator("input");
export const renameSave = (box: Locator) => box.locator('[data-part="save"]');

// The question a press on Remove asks, its words, and what says that docket
// refused one.
export const removeQuestion = (within: Locator) => within.locator('[data-part="remove-question"]');
export const questionWords = (question: Locator) => question.locator("span").first();
export const refusals = (page: Page) => page.locator('[data-part="refused"]');

// What the line of an idle session shows: your last message, the session's, the
// words that say who one is from, such as "You:", the button that closes its
// tab, and Remove.
export const lastPromptOn = (line: Locator) => line.locator('[data-part="last-prompt"]');
export const lastResponseOn = (line: Locator) => line.locator('[data-part="last-response"]');
export const saidBy = (message: Locator) => message.locator(".said-by");
export const closeTabOn = (line: Locator) => line.locator('[data-part="close"]');
export const removeOn = (line: Locator) => line.locator('[data-part="remove"]');
