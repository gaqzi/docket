// Browser tests of the card states on the board: each card is drawn with the
// style guide's card piece, so its answer state shows in the system's colours
// in both schemes, the board's parked card matches the guide's, the report
// button stays on top of what scrolls under it, and a stack's count is a large
// figure over its label. They alone prove those computed colours, that
// stacking and that size and layout. The mapping from a card's status to its
// state, the typed chip, a typed text left unused, the position numbers and
// what the count reads are elm-test rows (MainTest.elm, PieceTest.elm); using
// a typed answer on a real page is type-answer.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeEach(async ({ request }) => {
  server = await startServer();
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      kind: "story",
      briefing: "the server story",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "Use 8080",
          why: "It is free on every machine.",
        },
        {
          question: "Which title?",
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        },
        {
          question: "Keep the flag?",
          options: ["yes", "no"],
          recommendation: "yes",
          why: "Nobody uses it.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
});

async function pressedBackground(page: Page) {
  await page.goto(`${server.url}/`);
  await page
    .locator("#card-c1")
    .getByRole("button", { name: "8080 (suggested)" })
    .click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
  await page.locator("#card-c2").getByRole("button", { name: "park", exact: true }).click();
  await expect(page.locator("#card-c2")).toContainText("parked");
}

const schemes = [
  { scheme: "dark", ground: "rgb(63, 63, 63)", picked: "rgb(140, 208, 211)", parked: "rgb(159, 159, 143)" },
  { scheme: "light", ground: "rgb(238, 238, 238)", picked: "rgb(17, 17, 17)", parked: "rgb(107, 107, 102)" },
] as const;

test("each card shows its state in the system's colours", async ({ page }) => {
  await pressedBackground(page);

  await test.step("the stack's count is a large figure over its label", async () => {
    const count = page.locator('[data-piece="stack"] [data-part="count"]');
    const figure = count.locator('[data-part="figure"]');
    const label = count.locator('[data-part="label"]');
    await expect(figure).toHaveText("1/3");

    const fontSize = (of: ReturnType<Page["locator"]>) =>
      of.evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
    const question = await fontSize(page.locator("#card-c3 .question"));
    expect(
      await fontSize(figure),
      "the figure should be at least twice a card question's size",
    ).toBeGreaterThanOrEqual(2 * question);

    const figureBox = (await figure.boundingBox())!;
    const labelBox = (await label.boundingBox())!;
    expect(labelBox.y, "the label should sit below the figure").toBeGreaterThanOrEqual(
      figureBox.y + figureBox.height - 1,
    );
  });

  for (const { scheme, ground, picked, parked } of schemes) {
    await page.emulateMedia({ colorScheme: scheme });

    await expect(page.locator("body"), `the board ground in ${scheme}`).toHaveCSS(
      "background-color",
      ground,
    );

    const c1 = page.locator("#card-c1");
    await expect(
      c1.getByRole("button", { name: "8080 (suggested) ✓" }),
      `c1's picked option in ${scheme}`,
    ).toHaveCSS("background-color", picked);
    await expect(c1.locator(".answered-label")).toHaveText("Answered");

    const c2 = page.locator("#card-c2");
    await expect(
      c2.locator('[data-part="tag"]'),
      `c2's parked tag in ${scheme}`,
    ).toHaveText("parked");
    await expect(c2.locator('[data-part="tag"]')).toHaveCSS("color", parked);

    const c3 = page.locator("#card-c3");
    await expect(c3).not.toContainText("Answered");
    await expect(c3).not.toContainText("parked");
  }
});

test("the board's parked card looks as the guide's does", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await pressedBackground(page);
  // Parking c2 moved focus on to c3, so c2 shows its plain parked look.
  const look = (card: ReturnType<Page["locator"]>) =>
    card.evaluate((el) => {
      const style = (e: Element) => getComputedStyle(e);
      return {
        color: style(el).color,
        background: style(el).backgroundColor,
        tagBorder: style(el.querySelector('[data-part="tag"]')!).borderTopColor,
      };
    });
  const board = await look(page.locator("#card-c2"));

  await page.goto(`${server.url}/_internal/style-guide/`);
  const guide = await look(
    page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: /^parked$/ }) })
      .locator('[data-piece="card"]'),
  );

  expect(board, "c2's text colour, background and tag border colour").toEqual(guide);
});

test("the report button stays on top of dimmed options and chips", async ({
  page,
}) => {
  await page.setViewportSize({ width: 160, height: 250 });
  await page.goto(`${server.url}/`);
  await page
    .locator("#card-c1")
    .getByRole("button", { name: "8080 (suggested)" })
    .click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
  const c3 = page.locator("#card-c3");
  await c3.getByRole("textbox").fill("no, drop it");
  await c3.getByRole("button", { name: "Use", exact: true }).click();
  await expect(c3.locator(".chip-name")).toBeVisible();

  for (const target of [".option-dimmed", ".chip-name"]) {
    const topmost = await page.evaluate((selector) => {
      const button = document.getElementById("report-button")!;
      const element = document.querySelector(selector)!;
      window.scrollBy(0, element.getBoundingClientRect().top - button.getBoundingClientRect().top);
      const b = button.getBoundingClientRect();
      const e = element.getBoundingClientRect();
      const left = Math.max(b.left, e.left);
      const right = Math.min(b.right, e.right);
      const top = Math.max(b.top, e.top);
      const bottom = Math.min(b.bottom, e.bottom);
      if (left >= right || top >= bottom) {
        return { overlap: false, isButton: false };
      }
      const hit = document.elementFromPoint((left + right) / 2, (top + bottom) / 2);
      return { overlap: true, isButton: !!hit && button.contains(hit) };
    }, target);

    expect(topmost.overlap, `${target} should be scrolled under the report button's box`).toBe(true);
    expect(topmost.isButton, `the report button should be the topmost element over ${target}`).toBe(true);
  }
});
