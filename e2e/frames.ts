// Waiting out drawn frames, for the specs that look at the page after them.

import { Page } from "@playwright/test";

// Resolves once that many more frames have been drawn.
export const frames = (page: Page, count: number) =>
  page.evaluate(
    (count) =>
      new Promise<void>((done) => {
        const next = (left: number) =>
          left === 0 ? done() : requestAnimationFrame(() => next(left - 1));
        next(count);
      }),
    count,
  );
