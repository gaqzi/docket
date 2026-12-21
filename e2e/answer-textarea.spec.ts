// Browser tests of the typed-answer field as a text area: it starts one line
// high at the one-line field's width, widens as the owner types, wraps and
// grows taller past the widest it may be, stops at eight lines and scrolls,
// and takes Shift+Enter as a new line and Enter as use. That the field is a
// textarea and which message Enter and Shift+Enter give are Elm unit tests
// of Piece.card; these are the paths through a real page.

import { test, expect, Page, Locator } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const field = (page: Page, id: string) => card(page, id).locator("textarea");

type Box = { width: number; height: number; scrollHeight: number; clientHeight: number; lineHeight: number };

async function measure(l: Locator): Promise<Box> {
  return l.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return {
      width: r.width,
      height: r.height,
      scrollHeight: el.scrollHeight,
      clientHeight: el.clientHeight,
      lineHeight: parseFloat(getComputedStyle(el).lineHeight) || parseFloat(getComputedStyle(el).fontSize) * 1.2,
    };
  });
}

async function focused(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(field(page, "c1"), "the answer field should be a textarea").toHaveCount(1);
  await field(page, "c1").focus();
}

// What the actions row leaves for the field: its content width less the width
// and margins of every other shown item and the gaps between all the items.
async function rowFreeSpace(page: Page): Promise<{ free: number; items: number }> {
  return field(page, "c1").evaluate((el) => {
    const row = el.parentElement!;
    const cs = getComputedStyle(row);
    const content = row.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
    const shown = Array.from(row.children).filter((c) => getComputedStyle(c).display !== "none");
    let others = 0;
    for (const c of shown) {
      if (c === el) continue;
      const m = getComputedStyle(c);
      others += c.getBoundingClientRect().width + parseFloat(m.marginLeft) + parseFloat(m.marginRight);
    }
    const gap = parseFloat(cs.columnGap) || 0;
    return { free: content - others - gap * (shown.length - 1), items: shown.length };
  });
}

test("the empty field is one line high and 20 characters wide, with or without its placeholder", async ({ page }) => {
  await focused(page);
  await expect(field(page, "c1")).toHaveAttribute("placeholder", /.+/);
  const withPlaceholder = await measure(field(page, "c1"));
  await field(page, "c1").evaluate((el) => el.removeAttribute("placeholder"));
  const without = await measure(field(page, "c1"));
  const twenty = await field(page, "c1").evaluate((el) => {
    const cs = getComputedStyle(el);
    const probe = document.createElement("span");
    probe.style.font = cs.font;
    probe.style.letterSpacing = cs.letterSpacing;
    probe.style.position = "absolute";
    probe.style.whiteSpace = "pre";
    probe.textContent = "0".repeat(20);
    document.body.appendChild(probe);
    const text = probe.getBoundingClientRect().width;
    probe.remove();
    const edges = ["paddingLeft", "paddingRight", "borderLeftWidth", "borderRightWidth"] as const;
    return text + edges.reduce((n, k) => n + parseFloat(cs[k]), 0);
  });

  expect(withPlaceholder.height, "one line high").toBeLessThan(withPlaceholder.lineHeight * 2);
  expect(without.height, "one line high").toBeLessThan(without.lineHeight * 2);
  expect(withPlaceholder.width, "20 characters wide with placeholder").toBeCloseTo(twenty, 0);
  expect(without.width, "20 characters wide without placeholder").toBeCloseTo(twenty, 0);
});

test("the field widens as the owner types and stays one line beside park and Use", async ({ page }) => {
  await focused(page);
  const empty = await measure(field(page, "c1"));

  await page.keyboard.type("port 8080 unless the proxy already holds it");

  const typed = await measure(field(page, "c1"));
  expect(typed.width, "the typed field should be wider than the empty one").toBeGreaterThan(empty.width + 20);
  expect(typed.height, "still one line high").toBeLessThan(typed.lineHeight * 2);
  const parkTop = (await card(page, "c1").getByRole("button", { name: "park", exact: true }).boundingBox())!.y;
  const useTop = (await card(page, "c1").getByRole("button", { name: "Use", exact: true }).boundingBox())!.y;
  const fieldBox = (await field(page, "c1").boundingBox())!;
  expect(Math.abs(parkTop - fieldBox.y), "park on the field's line").toBeLessThan(fieldBox.height);
  expect(Math.abs(useTop - fieldBox.y), "Use on the field's line").toBeLessThan(fieldBox.height);
});

test.describe("on a narrow screen", () => {
  test.use({ viewport: { width: 1000, height: 800 } });

  test("past the widest it may grow, the field wraps, fills the free space beside park, Use and the hints, and grows taller without scrolling", async ({ page }) => {
    await focused(page);
    const empty = await measure(field(page, "c1"));

    await page.keyboard.type(
      "port 8080 unless the proxy already holds it, in which case take 9090 and tell me which one you picked so I can update the firewall rules",
    );

    const box = await measure(field(page, "c1"));
    const space = await rowFreeSpace(page);
    expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
    expect(box.scrollHeight, "all the text shows without scrolling").toBeLessThanOrEqual(box.clientHeight);
    expect(box.width, "the field is as wide as the free space beside park, Use, hints and gaps").toBeCloseTo(space.free, 0);
    const park = (await card(page, "c1").getByRole("button", { name: "park", exact: true }).boundingBox())!;
    const use = (await card(page, "c1").getByRole("button", { name: "Use", exact: true }).boundingBox())!;
    const fieldBox = (await field(page, "c1").boundingBox())!;
    for (const [name, b] of [["park", park], ["Use", use]] as const) {
      expect(b.y, `${name} starts within the field's vertical band`).toBeLessThan(fieldBox.y + fieldBox.height);
      expect(b.y + b.height, `${name} ends within the field's vertical band`).toBeGreaterThan(fieldBox.y);
    }
  });

  test("with the hints shown after Escape, the hints keep one line each and the field takes the rest beside park and Use", async ({ page }) => {
    await focused(page);
    await page.keyboard.type(
      "port 8080 unless the proxy already holds it, in which case take 9090 and tell me which one you picked so I can update the firewall rules",
    );

    await page.keyboard.press("Escape");

    await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
    await expect(field(page, "c1"), "the typed text stays in the field").toHaveValue(/which one you picked/);
    const hints = card(page, "c1").locator('[data-part="hint"]');
    await expect(hints.first(), "the Focused hints are shown").toBeVisible();
    const wraps = await hints.evaluateAll((els) =>
      els.map((el) => {
        const h = el as HTMLElement;
        const shown = h.getBoundingClientRect().width;
        const old = h.style.width;
        h.style.width = "max-content";
        const full = h.getBoundingClientRect().width;
        h.style.width = old;
        return { text: h.textContent, shown, full };
      }),
    );
    for (const w of wraps) {
      expect(w.shown, `hint "${w.text}" is at its full single-line width`).toBeCloseTo(w.full, 0);
    }
    const box = await measure(field(page, "c1"));
    const space = await rowFreeSpace(page);
    expect(box.width, "the field is as wide as the free space beside park, Use and the hints").toBeCloseTo(space.free, 0);
    const park = (await card(page, "c1").getByRole("button", { name: "park", exact: true }).boundingBox())!;
    const use = (await card(page, "c1").getByRole("button", { name: "Use", exact: true }).boundingBox())!;
    const fieldBox = (await field(page, "c1").boundingBox())!;
    for (const [name, b] of [["park", park], ["Use", use]] as const) {
      expect(b.y, `${name} starts within the field's vertical band`).toBeLessThan(fieldBox.y + fieldBox.height);
      expect(b.y + b.height, `${name} ends within the field's vertical band`).toBeGreaterThan(fieldBox.y);
    }
  });
});

const longAnswer =
  "port 8080 unless the proxy already holds it, in which case take 9090 and tell me which one you picked so I can update the firewall rules on both hosts before the old service is retired next week, and please also note it in the runbook so the next person who sets up the proxy knows which port to expect";

// The field's content box and the width of 100 "0" characters in its font.
async function contentAndHundred(l: Locator): Promise<{ content: number; hundred: number }> {
  return l.evaluate((el) => {
    const cs = getComputedStyle(el);
    const probe = document.createElement("span");
    probe.style.font = cs.font;
    probe.style.letterSpacing = cs.letterSpacing;
    probe.style.position = "absolute";
    probe.style.whiteSpace = "pre";
    probe.textContent = "0".repeat(100);
    document.body.appendChild(probe);
    const hundred = probe.getBoundingClientRect().width;
    probe.remove();
    const edges = ["paddingLeft", "paddingRight", "borderLeftWidth", "borderRightWidth"] as const;
    return { content: el.getBoundingClientRect().width - edges.reduce((n, k) => n + parseFloat(cs[k]), 0), hundred };
  });
}

async function scrollsSideways(page: Page): Promise<{ field: boolean; page: boolean }> {
  const f = await field(page, "c1").evaluate((el) => el.scrollWidth !== el.clientWidth);
  const p = await page.evaluate(() => document.documentElement.scrollWidth !== document.documentElement.clientWidth);
  return { field: f, page: p };
}

async function parkAndUseOnFieldsLine(page: Page) {
  const fieldBox = (await field(page, "c1").boundingBox())!;
  for (const name of ["park", "Use"]) {
    const b = (await card(page, "c1").getByRole("button", { name, exact: true }).boundingBox())!;
    expect(b.y, `${name} starts within the field's vertical band`).toBeLessThan(fieldBox.y + fieldBox.height);
    expect(b.y + b.height, `${name} ends within the field's vertical band`).toBeGreaterThan(fieldBox.y);
  }
}

test.describe("in a wide window", () => {
  test.use({ viewport: { width: 1600, height: 900 } });

  test("the field stops at 100 characters and wraps, without scrolling sideways", async ({ page }) => {
    await focused(page);
    const empty = await measure(field(page, "c1"));

    await page.keyboard.type(longAnswer);

    const w = await contentAndHundred(field(page, "c1"));
    const box = await measure(field(page, "c1"));
    expect(Math.abs(w.content - w.hundred), `content box ${w.content} should be 100ch (${w.hundred}) within 1px`).toBeLessThanOrEqual(1);
    expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
    expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
  });

  for (const [count, wraps] of [[100, false], [101, true]] as const) {
    test(`${count} characters with no space are ${wraps ? "more than one line" : "one line"} high`, async ({ page }) => {
      await focused(page);
      const empty = await measure(field(page, "c1"));

      await page.keyboard.type("0".repeat(count));

      const box = await measure(field(page, "c1"));
      expect(box.height > empty.height * 1.5, `${count} characters wrap: ${wraps}`).toBe(wraps);
      expect((await scrollsSideways(page)).field, "the field does not scroll sideways").toBe(false);
    });
  }
});

test.describe("in a 900 pixel window", () => {
  test.use({ viewport: { width: 900, height: 800 } });

  test("the field stops at the free space beside park and Use", async ({ page }) => {
    await focused(page);

    await page.keyboard.type(longAnswer);

    const box = await measure(field(page, "c1"));
    const space = await rowFreeSpace(page);
    const w = await contentAndHundred(field(page, "c1"));
    expect(box.width, "the field is as wide as the free space beside park and Use").toBeCloseTo(space.free, 0);
    expect(w.content, "the content box is less than 100ch wide").toBeLessThan(w.hundred);
    await parkAndUseOnFieldsLine(page);
    expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
  });

  test("a word longer than a line breaks instead of scrolling", async ({ page }) => {
    await focused(page);
    const empty = await measure(field(page, "c1"));

    await page.keyboard.type(
      "https://example.com/a/very/long/path/that/keeps/going/without/any/space/in/it/at/all/so/it/cannot/wrap/at/a/word/boundary/anywhere",
    );

    const box = await measure(field(page, "c1"));
    expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
    expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
  });
});

test("past eight lines the field stops growing and scrolls", async ({ page }) => {
  await focused(page);
  const eight = Array.from({ length: 8 }, (_, i) => `line ${i}`);
  for (const l of eight) {
    await page.keyboard.type(l);
    await page.keyboard.press("Shift+Enter");
  }
  await page.keyboard.type("line 8");
  const atNine = await measure(field(page, "c1"));

  for (let i = 9; i < 14; i++) {
    await page.keyboard.press("Shift+Enter");
    await page.keyboard.type(`line ${i}`);
  }

  const later = await measure(field(page, "c1"));
  expect(later.height, "height stops growing past eight lines").toBeCloseTo(atNine.height, 0);
  expect(later.clientHeight, "at least eight lines high").toBeGreaterThanOrEqual(later.lineHeight * 8);
  expect(later.height, "at most eight lines high").toBeLessThanOrEqual(later.lineHeight * 8 + 24);
  expect(later.scrollHeight, "the field scrolls").toBeGreaterThan(later.clientHeight);
});

test("Shift+Enter starts a new line and Enter uses the answer", async ({ page, request }) => {
  await focused(page);
  await page.keyboard.type("8080");

  await page.keyboard.press("Shift+Enter");
  await page.keyboard.type("or 9090");
  await page.keyboard.press("Enter");

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, typed");
  await expect
    .poll(async () => {
      const board = await (await request.get(`${server.url}/api/board`)).json();
      const cards = board.sessions.flatMap((x: { cards: { id: string; answer: string }[] }) => x.cards);
      return cards.find((c: { id: string }) => c.id === "c1")?.answer;
    }, "GET /api/board should show c1 answered with 8080, a newline and or 9090")
    .toBe("8080\nor 9090");
  const chip = card(page, "c1").locator("div.chip-typed");
  await expect(chip).toHaveCSS("white-space", "pre-wrap");
  await expect(chip, "the break falls between 8080 and or 9090").toHaveText("Typed 8080\nor 9090 ✓", { useInnerText: true });
  const lines = await chip.evaluate((el) => {
    const r = document.createRange();
    r.selectNodeContents(el);
    return new Set(Array.from(r.getClientRects()).map((x) => Math.round(x.top))).size;
  });
  expect(lines, "the typed chip shows the answer on exactly two lines").toBe(2);
});

test("without field-sizing the field gets the widest width and a usable height", async ({ page }) => {
  await focused(page);

  const rule = await page.evaluate(() => {
    for (const sheet of Array.from(document.styleSheets)) {
      for (const r of Array.from(sheet.cssRules)) {
        if (r instanceof CSSSupportsRule && r.conditionText.replace(/\s+/g, " ") === "not (field-sizing: content)") {
          const inner = Array.from(r.cssRules) as CSSStyleRule[];
          const m = inner.find((x) => x.selectorText === ".card textarea");
          return m
            ? { width: m.style.width, grow: m.style.flexGrow, minHeight: m.style.minHeight, height: m.style.height }
            : null;
        }
      }
    }
    return null;
  });

  // Chromium supports field-sizing, so the fallback cannot be exercised; this
  // checks only that the rule is in the stylesheet and sizes the textarea.
  expect(rule, "style.css should have @supports not (field-sizing: content) styling .card textarea").not.toBeNull();
  expect(rule!.width, "the fallback gives the field the full width").toBe("100%");
  expect(rule!.grow, "the fallback lets the field grow to the free space").toBe("1");
  expect(rule!.minHeight + rule!.height, "the fallback gives the field a height").not.toBe("");
});
