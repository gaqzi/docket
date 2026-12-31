// What you see and do with the bar, the sections, the key list, the keys hint,
// the notifications button and the page's top. This is the one place that knows
// the markup of the bar, the sections, the key list and the keys hint.

import type { Locator, Page } from "@playwright/test";
import { entries } from "../feed/you";
import { bar, type Box, keyList, reportButton, sectionLinks, startSessionButton } from "../helpers/screen";

// The hint that says which key opens the key list.
export const keysHint = (page: Page) => page.locator('[data-part="keys-hint"]');

// The rows of the key list.
export const keyRows = (page: Page) => keyList(page).locator('[data-part="row"]');

// The links to the sections, only while their names are drawn at that size.
export const sectionsDrawn = (page: Page, size: string) =>
  bar(page).locator(`[data-piece="tabs"][data-names="${size}"]`);

// Whether box lies over any of the text of text.
export const liesOverText = (text: Locator, box: Box) =>
  text.evaluate((el, b) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    return [...range.getClientRects()].some(
      (r) =>
        r.left < b.right &&
        r.right > b.left &&
        r.top < b.bottom &&
        r.bottom > b.top,
    );
  }, box);

// What does not fit at this width, on a page not yet scrolled: a section's link
// or an entry of the Feed reaching outside the window, a section's name that
// runs out of its box, that reaches below the bar or lies under something, and
// content under the bar.
export async function longNamesFit(page: Page, width: number) {
  return page.evaluate(
    ({ barElement, sections, entries, width }) => {
      const bar = barElement!.getBoundingClientRect();
      const outside = (r: DOMRect) => r.left < -0.5 || r.right > width + 0.5;
      const unwhole = sections.filter((section) => {
        const box = section.getBoundingClientRect();
        const text = document.createRange();
        text.selectNodeContents(section);
        const atMiddle = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
        return (
          outside(box) ||
          box.bottom > bar.bottom + 0.5 ||
          !section.contains(atMiddle) ||
          [...text.getClientRects()].some((r) => r.left < box.left - 0.5 || r.right > box.right + 0.5)
        );
      });
      return {
        sideways: document.documentElement.scrollWidth > width,
        unwhole: [...unwhole, ...entries.filter((e) => outside(e.getBoundingClientRect()))].map(
          (el) => el.textContent?.slice(0, 40),
        ),
        underBar: entries[0].getBoundingClientRect().top < bar.bottom - 0.5,
      };
    },
    {
      barElement: await bar(page).elementHandle(),
      sections: await sectionLinks(page).elementHandles(),
      entries: await entries(page).elementHandles(),
      width,
    },
  );
}

// The bar's children and links to sections that are not drawn wholly inside the
// bar.
export const outsideBar = (page: Page) =>
  bar(page).evaluate((el) => {
    const around = el.getBoundingClientRect();
    return [...el.querySelectorAll(':scope > *, [data-piece="tabs"] a')]
      .filter((part) => {
        const r = part.getBoundingClientRect();
        return (
          r.width === 0 ||
          r.top < around.top - 0.5 ||
          r.bottom > around.bottom + 0.5 ||
          r.left < around.left - 0.5 ||
          r.right > around.right + 0.5
        );
      })
      .map((part) => part.textContent?.slice(0, 40));
  });

// How many rows the bar's children stand on: children whose middles are within a
// few pixels of each other share one.
export const barRows = (page: Page) =>
  bar(page).evaluate((el) => {
    const middles = [...el.children]
      .map((part) => part.getBoundingClientRect())
      .filter((r) => r.height > 0)
      .map((r) => (r.top + r.bottom) / 2)
      .sort((a, b) => a - b);
    return middles.filter((middle, i) => i === 0 || middle - middles[i - 1] > 10).length;
  });

// The boxes of Docket, the start button, Report and the links to the sections,
// each with its lines, counted by its height: a flex item is one box however its
// text wraps. The start button also gives the lines of its words, its keycap and
// its mark. A section's link also gives where its text ends, which the box does not
// show when the text runs out of it, and where the text has to end: the next
// link, or the bar's padding.
export async function barBoxes(page: Page) {
  return bar(page).evaluate(
    (el, { heading, startButton, reportButton, sections }) => {
      const of = (e: Element) => {
        const r = e.getBoundingClientRect();
        const style = getComputedStyle(e);
        const around = [
          style.paddingTop,
          style.paddingBottom,
          style.borderTopWidth,
          style.borderBottomWidth,
        ].reduce((sum, width) => sum + parseFloat(width), 0);
        const lines = Math.round((r.height - around) / parseFloat(style.lineHeight));
        return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, lines };
      };
      const barEnd = el.getBoundingClientRect().right - parseFloat(getComputedStyle(el).paddingRight);
      return {
        title: of(heading!),
        start: {
          ...of(startButton!),
          textLines: Array.from(startButton!.childNodes, (node) => {
            const text = document.createRange();
            text.selectNodeContents(node);
            return text.getClientRects().length;
          }),
        },
        report: of(reportButton!),
        links: sections.map((section, i) => {
          const text = document.createRange();
          text.selectNodeContents(section);
          const next = sections[i + 1];
          return {
            ...of(section),
            name: section.textContent,
            textRight: text.getBoundingClientRect().right,
            nextLeft: next ? next.getBoundingClientRect().left : barEnd,
            barEnd,
          };
        }),
      };
    },
    {
      heading: await bar(page).getByRole("heading", { name: "Docket" }).elementHandle(),
      startButton: await startSessionButton(page).elementHandle(),
      reportButton: await reportButton(page).elementHandle(),
      sections: await sectionLinks(page).elementHandles(),
    },
  );
}

export type SectionBox = Awaited<ReturnType<typeof barBoxes>>["links"][number];

// Once the page has scrolled up by px from where it is now, presses link from
// inside the page, in that very scroll. Returns what reads where the page then
// was, and where the top of towards then was in the window.
export async function pressOnceScrolledUp(page: Page, px: number, link: Locator, towards: Locator) {
  await page.evaluate(
    ({ px, link, towards }) => {
      const start = window.scrollY;
      const leave = () => {
        if (start - window.scrollY < px) return;
        window.removeEventListener("scroll", leave);
        Object.assign(window, {
          leftAt: window.scrollY,
          short: towards!.getBoundingClientRect().top,
        });
        (link as HTMLElement).click();
      };
      window.addEventListener("scroll", leave);
    },
    { px, link: await link.elementHandle(), towards: await towards.elementHandle() },
  );
  return () =>
    page.evaluate(() => {
      const { leftAt, short } = window as unknown as {
        leftAt: number;
        short: number;
      };
      return { leftAt, short };
    });
}

// What is at the page's top, where the line counting the stacks and the
// notifications button are and where it says why there is no button, and that
// button while notifications are off for this device and while they are on.
export const masthead = (page: Page) => page.locator('[data-piece="masthead"]');
export const notifyButton = (page: Page) => masthead(page).getByRole("button", { name: "Notify me", exact: true });
export const notifyingButton = (page: Page) =>
  masthead(page).getByRole("button", { name: "Notifying this device", exact: true });
