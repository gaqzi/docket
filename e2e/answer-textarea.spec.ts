// Browser tests of the typed-answer field as a text area: it starts one line
// high at the one-line field's width, widens as the owner types, wraps and
// grows taller past the widest it may be, stops at eight lines and scrolls,
// and takes Shift+Enter as a new line and Enter as use. That the field is a
// textarea and which message Enter and Shift+Enter give are Elm unit tests
// of Piece.card; these are the paths through a real page. The last step of
// the widening test, "a key on a full board shows almost as fast as on a small
// one", alone proves that a key typed into a shown card on a board of 364
// cards (12 shown) reaches the next frame in at most twice the median time it
// takes on a board of 2 cards, both pages on a CPU slowed 4 times and typed
// into by turns.

import { test, expect, APIRequestContext, Page, Locator, Browser } from "@playwright/test";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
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
          details: [{ title: "Why 8080", body: "Nothing else holds it." }],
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

test("the field widens as the owner types and stays one line beside park and Use", async ({ page, browser, request }) => {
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

  await test.step("a key on a full board shows almost as fast as on a small one", async () => {
    const bin = mkdtempSync(join(tmpdir(), "docket-bd-"));
    const project = mkdtempSync(join(tmpdir(), "docket-proj-"));
    try {
      writeFileSync(join(bin, "bd"), "#!/bin/sh\necho dk\n");
      chmodSync(join(bin, "bd"), 0o755);
      const full = await startServer([], undefined, { PATH: `${bin}:${process.env.PATH}` });
      servers.push(full);
      const shown = await buildBoardF(request, full.url, project);
      const second = await request.post(`${server.url}/api/asks`, {
        data: {
          session: "s1",
          project: "/work/shop",
          source: "story-1",
          briefing: "the next step",
          asks: [{ question: "Which host?", options: ["a", "b"], recommendation: "a", why: "It is the simplest." }],
        },
      });
      expect(second.status(), "POST /api/asks for board S's second card should succeed").toBe(200);

      const small = await timedPage(browser, server.url, "c1");
      const big = await timedPage(browser, full.url, shown);
      await expect(big.locator('[data-part="file-link"]').first(), "board F's text should be linked").toBeVisible();
      for (const p of [small, big]) {
        const cdp = await p.context().newCDPSession(p);
        await cdp.send("Emulation.setCPUThrottlingRate", { rate: 4 });
        await p.keyboard.type("warm up", { delay: 30 });
        await p.evaluate(() => ((window as any).__lat = []));
      }

      for (let i = 0; i < 200; i++) {
        await (i % 2 === 0 ? small : big).keyboard.press("x");
        await small.waitForTimeout(30);
      }

      const s = await keyTimes(small);
      const f = await keyTimes(big);
      expect([s.length, f.length], "each page should time its 100 keys").toEqual([100, 100]);
      await expect(field(small, "c1"), "board S's answer field should hold every key typed").toHaveValue("warm up" + "x".repeat(100));
      await expect(field(big, shown), "board F's answer field should hold every key typed").toHaveValue("warm up" + "x".repeat(100));
      expect(median(f), `median keydown to next frame on board F (${median(f).toFixed(1)} ms) vs board S (${median(s).toFixed(1)} ms)`).toBeLessThanOrEqual(2 * median(s));
    } finally {
      rmSync(bin, { recursive: true, force: true });
      rmSync(project, { recursive: true, force: true });
    }
  });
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

// dk-5lb.53's 800px lane replaces dk-5lb.44's 1600px scenarios (a field stops
// at 100 characters; 100 and 101 characters with no space): a field in an
// 800px lane can never reach 100ch, so it fills the lane's free space.
test.describe("in a wide window", () => {
  test.use({ viewport: { width: 1600, height: 900 } });

  test("the field fills the lane's free space and wraps, without scrolling sideways", async ({ page }) => {
    await focused(page);
    const empty = await measure(field(page, "c1"));

    await page.keyboard.type(longAnswer);

    const box = await measure(field(page, "c1"));
    const space = await rowFreeSpace(page);
    const w = await contentAndHundred(field(page, "c1"));
    expect(box.width, "the field is as wide as the free space beside park and Use").toBeCloseTo(space.free, 0);
    expect(w.content, "the content box is less than 100ch wide").toBeLessThan(w.hundred);
    expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
    await parkAndUseOnFieldsLine(page);
    expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
  });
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

// Board F, built through the API: 14 sessions of 26 cards each, 364 cards.
// Every session sends 13 answered cards and withdraws 12; sessions 0 to 11
// keep one card open, so 352 cards are sent or withdrawn and 12 are shown
// (sessions 12 and 13 withdraw their 26th card too). Each shown card carries
// 6000 characters of text: 2000 in its source's briefing, 2000 in its why and
// 2000 in one detail's body, each made of repeated bead ids and file:line
// references, since splitting them into links is the work being timed.
const linkRich = (n: number) => "see dk-5lb.65 and web/src/Main.elm:12, then dk-5lb.71 in e2e/server.ts:40. ".repeat(40).slice(0, n);
const perSession = 26;

async function buildBoardF(request: APIRequestContext, base: string, project: string): Promise<string> {
  const call = async (path: string, data: unknown) => {
    const r = await request.post(`${base}${path}`, { headers: { "Docket-Page": "builder" }, data });
    expect(r.status(), `POST ${path} should succeed`).toBe(200);
  };
  const shownIds: string[] = [];
  for (let s = 0; s < 14; s++) {
    const asks = Array.from({ length: perSession }, (_, i) => {
      const shown = s < 12 && i === perSession - 1;
      return {
        question: `Which port for service ${s}-${i}?`,
        options: ["8080", "9090"],
        recommendation: "8080",
        why: shown ? linkRich(2000) : "It is the simplest.",
        details: shown ? [{ title: "Why 8080", body: linkRich(2000) }] : [],
      };
    });
    await call("/api/asks", { session: `f${s}`, project, source: `story-${s}`, briefing: linkRich(2000), asks });
    if (s < 12) shownIds.push(`c${s * perSession + perSession}`);
  }
  await Promise.all(
    Array.from({ length: 14 }, async (_, s) => {
      const first = s * perSession + 1;
      const sent = Array.from({ length: 13 }, (_, i) => first + i);
      const withdrawn = Array.from({ length: s < 12 ? 12 : 13 }, (_, i) => first + 13 + i);
      await Promise.all(sent.map((n) => call(`/api/cards/c${n}/answer`, { answer: "8080" })));
      await call(`/api/sessions/f${s}/send`, {});
      await call(`/api/sessions/f${s}/withdraw`, { cards: withdrawn.map((n) => `c${n}`) });
    }),
  );
  return shownIds[0];
}

async function timedPage(browser: Browser, url: string, card: string): Promise<Page> {
  const page = await (await browser.newContext()).newPage();
  await page.addInitScript(() => {
    (window as any).__lat = [];
    document.addEventListener(
      "keydown",
      () => {
        const t0 = performance.now();
        requestAnimationFrame(() => setTimeout(() => (window as any).__lat.push(performance.now() - t0), 0));
      },
      true,
    );
  });
  await page.goto(`${url}/`);
  await expect(field(page, card)).toBeVisible();
  await field(page, card).click();
  return page;
}

const keyTimes = (page: Page): Promise<number[]> => page.evaluate(() => (window as any).__lat);
const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor((xs.length - 1) / 2)];
