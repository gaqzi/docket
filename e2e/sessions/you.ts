// What you see and do with sessions: starting, renaming, removing and closing
// one. This is the one place that knows their markup.

import type { Locator, Page } from "@playwright/test";

// A first prompt on the threads that reads text, and the part of a folded text
// that opening it shows.
export const firstPromptOn = (page: Page, text: string) =>
  page.locator('[data-part="first-prompt"]', { hasText: text });
export const restOf = (folded: Locator) => folded.locator('[data-part="rest"]');
