// The bar fixed at the top of the page, for the specs that place things under it.

import { expect, Page } from "@playwright/test";

export const bar = (page: Page) => page.locator('[data-piece="bar"]');

// Where the room under the bar starts, in the window's pixels.
export async function barBottom(page: Page): Promise<number> {
  await expect(bar(page)).toBeVisible();
  return bar(page).evaluate((el) => el.getBoundingClientRect().bottom);
}
