// Browser tests of the card states on the board: each card is drawn with the
// style guide's card piece, so its answer state shows in the system's
// colours. Four paths: the state of c1, c2 and c3 in each colour scheme (one
// test looping the schemes), an answer typed but not used, a typed answer
// shown as a typed chip, and the parked card matching the guide's parked
// card. The mapping from a card's status to its state, the position numbers
// and the missing "answered: " text are Elm unit tests.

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

test("an answer typed but not used leaves the card open", async ({ page }) => {
  await page.goto(`${server.url}/`);
  const c3 = page.locator("#card-c3");
  await expect(c3).toBeVisible();

  await c3.getByRole("textbox").fill("retry twice");
  await c3.getByRole("textbox").press("Tab");

  await expect(c3).not.toContainText("Answered");
  await expect(c3).not.toContainText("parked");
  await expect(c3.locator(".chip-typed")).toHaveCount(0);
  await expect(c3.getByText("retry twice")).toHaveCount(0);
});

test("a typed answer shows as a typed chip", async ({ page }) => {
  await page.goto(`${server.url}/`);
  const c3 = page.locator("#card-c3");
  await expect(c3).toBeVisible();

  await c3.getByRole("textbox").fill("no, drop it");
  await c3.getByRole("textbox").press("Enter");

  await expect(c3.locator(".chip-typed")).toHaveText("Typed no, drop it ✓");
  await expect(c3.locator(".answered-label")).toHaveText("Answered");
  await expect(c3.locator(".option-picked")).toHaveCount(0);
});

test("the board's parked card looks as the guide's parked card does", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await pressedBackground(page);
  // Pressing "park" put the owner on c2; move to c1 so c2 shows its parked look.
  await page.locator("#card-c1").getByRole("textbox").focus();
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

test("the report button stays on top of dimmed options and chip names scrolled under it", async ({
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
  await c3.getByRole("textbox").press("Enter");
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
