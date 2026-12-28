// What you see and do on the Feed. This is the one place that knows its markup.

import type { Locator, Page } from "@playwright/test";

// The entries of the Feed, and one of them by what it reads.
export const entries = (page: Page) => page.locator('[data-piece="feed-entry"]');
export const entry = (page: Page, title: string) => entries(page).filter({ hasText: title });

// The button that marks the entry of that title read.
export const markReadButton = (page: Page, title: string) =>
  page.getByRole("button", { name: `Mark read ${title}`, exact: true });

// Scrolls down 100 pixels, once, as the owner does in the frame in which the
// page next draws a change to the feed's entries: after the draw, and before
// anything the page left for a later frame.
export const scrollAsEntriesChange = (page: Page) =>
  page.evaluate(() => {
    const drawn = () =>
      [...document.querySelectorAll('[data-piece="feed-entry"]')]
        .map((entry) => entry.textContent)
        .join("\n");
    const before = drawn();
    const observer = new MutationObserver(() => {
      if (drawn() === before) return;
      observer.disconnect();
      window.scrollBy({ top: 100, behavior: "instant" });
    });
    observer.observe(document, { childList: true, subtree: true, characterData: true });
  });

// "on screen" when the element starts below the bar and inside the window, else
// where it starts.
export const startOf = (element: Locator) =>
  element.evaluate((el) => {
    const top = Math.round(el.getBoundingClientRect().top);
    const bar = Math.round(document.getElementById("bar")!.getBoundingClientRect().bottom);
    return top >= bar && top < window.innerHeight
      ? "on screen"
      : `at ${top} px, with the bar ending at ${bar} px and the window at ${window.innerHeight} px`;
  });

// What of the links to the sections and of the entries does not fit the
// window's width.
export const fit = (page: Page) =>
  page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    const sections = [...document.querySelectorAll('[data-piece="tabs"] a')];
    const entries = [...document.querySelectorAll('[data-piece="feed-entry"]')];
    const whole = [
      ...document.querySelectorAll('[data-piece="tabs"]'),
      ...sections,
      ...entries,
    ];
    const name = (el: Element) => `${el.tagName} ${el.textContent?.slice(0, 40)}`;
    const outside = whole.filter((el) => {
      const range = document.createRange();
      range.selectNodeContents(el);
      return [el.getBoundingClientRect(), ...range.getClientRects()].some(
        (rect) => rect.left < -0.5 || rect.right > width + 0.5,
      );
    });
    const cut = whole
      .flatMap((el) => [el, ...el.querySelectorAll("*")])
      .filter((el) => el.clientWidth > 0 && el.scrollWidth > el.clientWidth + 1);
    return {
      sections: sections.length,
      entries: entries.length,
      sideways: document.documentElement.scrollWidth - width,
      outside: outside.map(name),
      cut: cut.map(name),
    };
  });
