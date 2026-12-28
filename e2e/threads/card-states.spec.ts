// Browser tests of the card states on the board: each card is drawn with the
// style guide's card piece, so its answer state shows in the system's colours
// in both schemes, a card's kind tag has a solid border in the quiet colour,
// or in the focused muted colour on the focused card, the "Start here" card
// differs from another open card that is not active only by its tag, dashed in
// the parked tag's colour, the board's parked card matches the guide's, the
// report button stays on top of what scrolls under it, and a stack's count is a
// large figure over its label. They alone prove those computed colours, borders
// and outlines, that stacking and that size and layout. The mapping from a card's status to its state, which tag gets
// the kind's class (KindTagTest.elm), the typed chip, a typed text left unused,
// the position numbers and what the count reads are elm-test rows
// (StackAndCardTest.elm, AnswerTest.elm, CardViewTest.elm, StackViewTest.elm);
// using a typed answer on a real page is e2e/threads/type-answer.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { frames, restingY } from "../helpers/frames";
import { Server, startServer } from "../helpers/docket";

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

// quiet is the colour of a parked card's text, of its tags and of the "Start
// here" tag; muted is that of the quiet text on the focused card.
const schemes = [
  { scheme: "dark", ground: "rgb(63, 63, 63)", picked: "rgb(140, 208, 211)", quiet: "rgb(159, 159, 143)", muted: "rgb(195, 191, 159)" },
  { scheme: "light", ground: "rgb(238, 238, 238)", picked: "rgb(17, 17, 17)", quiet: "rgb(107, 107, 102)", muted: "rgb(74, 74, 58)" },
] as const;

// The card's own background and outline, and the colour of each of its texts.
function cardLook(page: Page, card: string) {
  return page.locator(`#card-${card}`).evaluate((el) => {
    const colour = (selector: string) => getComputedStyle(el.querySelector(selector)!).color;
    const style = getComputedStyle(el);
    return {
      background: style.backgroundColor,
      color: style.color,
      outline: { style: style.outlineStyle, width: style.outlineWidth, color: style.outlineColor },
      question: colour(".question"),
      why: colour(".why"),
      suggested: colour('.why[data-part="suggestion"] > strong:first-child'),
      position: colour(".position"),
    };
  });
}

function tagLook(page: Page, card: string, label: string) {
  return page
    .locator(`#card-${card} [data-part="tag"]`, { hasText: label })
    .evaluate((el) => {
      const style = getComputedStyle(el);
      return { border: style.borderTopStyle, color: style.color, borderColor: style.borderTopColor };
    });
}

test("each card shows its state in the system's colours", async ({ page }) => {
  await test.step("a kind tag is solid and quiet, muted on the focused card, and the start here card differs only by its tag", async () => {
    await page.goto(`${server.url}/`);
    await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "start here");
    const solid = (colour: string) => ({ border: "solid", color: colour, borderColor: colour });
    await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "none");
    for (const { scheme, quiet } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      expect
        .soft(await cardLook(page, "c1"), `the start here card beside an open card in ${scheme}`)
        .toEqual(await cardLook(page, "c2"));
      expect
        .soft(await tagLook(page, "c1", "story"), `the kind tag on the start here card in ${scheme}`)
        .toEqual(solid(quiet));
      expect.soft(await tagLook(page, "c2", "story"), `the kind tag on c2 in ${scheme}`).toEqual(solid(quiet));
      expect
        .soft(await tagLook(page, "c1", "Start here"), `the start here tag in ${scheme}`)
        .toEqual({ border: "dashed", color: quiet, borderColor: quiet });
    }

    await page.locator("#card-c2 .options button").first().focus();
    await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
    for (const { scheme, quiet, muted } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      expect
        .soft(await tagLook(page, "c2", "story"), `the kind tag on the focused card in ${scheme}`)
        .toEqual(solid(muted));
      expect.soft(await tagLook(page, "c3", "story"), `the kind tag on c3 in ${scheme}`).toEqual(solid(quiet));
    }
  });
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

    // Both boxes are read at once: the page may still be gliding.
    const [figureBox, labelBox] = await count.evaluate((el) =>
      ["figure", "label"].map((part) => {
        const box = el.querySelector(`[data-part="${part}"]`)!.getBoundingClientRect();
        return { y: box.y, height: box.height };
      }),
    );
    expect(labelBox.y, "the label should sit below the figure").toBeGreaterThanOrEqual(
      figureBox.y + figureBox.height - 1,
    );
  });

  for (const { scheme, ground, picked, quiet } of schemes) {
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
    const parkedTag = c2.locator('[data-part="tag"]', { hasText: "parked" });
    await expect(parkedTag, `c2's parked tag in ${scheme}`).toHaveText("parked");
    await expect(parkedTag).toHaveCSS("color", quiet);
    await expect(parkedTag, `c2's parked tag border in ${scheme}`).toHaveCSS("border-top-style", "dashed");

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
  const look = async (card: ReturnType<Page["locator"]>) => ({
    ...(await card.evaluate((el) => {
      const style = getComputedStyle(el);
      return { color: style.color, background: style.backgroundColor };
    })),
    tagBorder: await card
      .locator('[data-part="tag"]', { hasText: "parked" })
      .evaluate((el) => getComputedStyle(el).borderTopColor),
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
  const taken = page.waitForResponse((r) => r.request().method() === "POST" && r.ok());
  await page
    .locator("#card-c1")
    .getByRole("button", { name: "8080 (suggested)" })
    .click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
  // The board showing the answer may still scroll the page, and a click on a
  // moving page can miss.
  await taken;
  await page.waitForResponse((r) => r.url().includes("/api/board"));
  await frames(page, 6);
  await restingY(page);
  const c3 = page.locator("#card-c3");
  await c3.getByRole("textbox").fill("no, drop it");
  // Leaving typing mode drops the "Typing" tag, which moves "Use" up at this
  // width, so a press that begins while the box has focus can be lost.
  await c3.getByRole("textbox").blur();
  await expect(c3.locator('[data-part="tag"]', { hasText: "Typing" })).toHaveCount(0);
  await restingY(page);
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
