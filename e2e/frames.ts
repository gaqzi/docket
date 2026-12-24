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

// The scroll position once it has held for that many frames. A settle before an
// assertion keeps 30; one that only sets a step up may take fewer.
export const restingY = (page: Page, hold = 30) =>
  page.evaluate(
    (hold) =>
      new Promise<number>((done) => {
        let last = window.scrollY;
        let held = 0;
        const next = () => {
          held = window.scrollY === last ? held + 1 : 0;
          last = window.scrollY;
          if (held === hold) done(last);
          else requestAnimationFrame(next);
        };
        requestAnimationFrame(next);
      }),
    hold,
  );
