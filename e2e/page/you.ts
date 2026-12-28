// What you see and do with the key list and the keys hint. This is the one place
// that knows their markup.

import type { Page } from "@playwright/test";
import { keyList } from "../helpers/screen";

// The hint that says which key opens the key list.
export const keysHint = (page: Page) => page.locator('[data-part="keys-hint"]');

// The rows of the key list.
export const keyRows = (page: Page) => keyList(page).locator('[data-part="row"]');
