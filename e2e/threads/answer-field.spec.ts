// Browser tests of the typed-answer field as a text area: it starts one line
// high and 20 characters wide, widens as the owner types, wraps and grows
// taller past the widest it may be, fills the free space without scrolling
// sideways, stops at eight lines and scrolls, and takes Shift+Enter as a new
// line. These alone prove the field's sizing and wrapping. That the field is
// a textarea and which message Enter, Shift+Enter and Use give are elm-test
// rows (CardViewTest.elm, ControlsTest.elm, AnswerTest.elm); using a typed
// answer on a real page, with the new line kept in the used answer's chip, is
// e2e/threads/type-answer.spec.ts; the stylesheet's fallback without field-sizing is a go
// test (internal/server/styleguide_test.go). The test of a phone's width alone
// proves that a card and its answer field take it, with park and Use below the
// field, and the size of the text there: 16 pixels or more in the answer field
// and in a text input added to a card, upright and sideways, below which a
// phone zooms in on the field; 14 pixels in the answer field with a mouse; and
// a card's opened detail at 13 pixels under the question's 16, its size
// adjustment, like the html element's, 100%. The widening test's step
// "a key on a full board shows almost as fast as on a small one", alone
// proves that a key typed into a shown card on a board of 364 cards (12
// shown) reaches the next frame in at most twice the median time it takes on
// a board of 2 cards, both pages on a CPU slowed 4 times and typed into by
// turns, in at least one of up to 3 measurements. A measurement over that is
// repeated on fresh pages, up to 3 in all; each such one is named in the run's
// output with both medians. The step after it, "a new ask on a full board does
// not stall typing", alone proves that on that board, with the owner typing on
// a CPU slowed 4 times, at least one of up to 3 new asks is drawn with no task
// over 50 ms from the poll response that brings it until it is shown, and that
// each ask posted is shown within 3 seconds. A try that runs such a task is
// repeated with another new ask on a fresh page, up to 3 tries in all; each
// such try is named in the run's output with its task times. What a poll's
// reply carries is tested in internal/server/board_since_test.go.

import { test, expect, APIRequestContext, Page, Locator, Browser } from "@playwright/test";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { buildBoardF } from "../board-f";
import { Server, startServer } from "../helpers/docket";
import { box, fontSize, openAtWidth, openOnPhone, sidewaysBy } from "../helpers/screen";
import { session } from "../helpers/session";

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
      kind: "story",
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

test("the empty field is one line high and 20 characters wide", async ({ page }) => {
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

test("the field widens as the owner types", { tag: "@long" }, async ({
  page,
  browser,
  request,
}) => {
  test.setTimeout(120_000);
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

  const bin = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const project = mkdtempSync(join(tmpdir(), "docket-proj-"));
  try {
    writeFileSync(join(bin, "bd"), "#!/bin/sh\necho dk\n");
    chmodSync(join(bin, "bd"), 0o755);
    const full = await startServer([], undefined, { PATH: `${bin}:${process.env.PATH}` });
    servers.push(full);
    let shown = "";

    await test.step("a key on a full board shows almost as fast as on a small one", async () => {
      shown = await buildBoardF(request, full.url, project);
      const second = await request.post(`${server.url}/api/asks`, {
        data: {
          session: "s1",
          project: "/work/shop",
          source: "story-1",
          kind: "story",
          briefing: "the next step",
          asks: [{ question: "Which host?", options: ["a", "b"], recommendation: "a", why: "It is the simplest." }],
        },
      });
      expect(second.status(), "POST /api/asks for board S's second card should succeed").toBe(200);

      await fullBoardKeysKeepUp(browser, server.url, full.url, shown);
    });

    await test.step("a new ask on a full board does not stall typing", async () => {
      await newAskDoesNotStallTyping(browser, request, full.url, shown, project);
    });
  } finally {
    rmSync(bin, { recursive: true, force: true });
    rmSync(project, { recursive: true, force: true });
  }
});

test.describe("on a narrow screen", () => {
  test.use({ viewport: { width: 1000, height: 800 } });

  test("past the widest the field wraps and fills the free space", async ({ page }) => {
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

    await test.step("with the hints shown after Escape", async () => {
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

  test("the field fills the lane's free space without scrolling sideways", async ({ page }) => {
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

    await test.step("900", async () => {
      await page.setViewportSize({ width: 900, height: 800 });

      const box = await measure(field(page, "c1"));
      const space = await rowFreeSpace(page);
      const w = await contentAndHundred(field(page, "c1"));
      expect(box.width, "the field is as wide as the free space beside park and Use").toBeCloseTo(space.free, 0);
      expect(w.content, "the content box is less than 100ch wide").toBeLessThan(w.hundred);
      await parkAndUseOnFieldsLine(page);
      expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
    });

    await test.step("a word longer than a line", async () => {
      await field(page, "c1").fill("");
      const empty = await measure(field(page, "c1"));

      await page.keyboard.type(
        "https://example.com/a/very/long/path/that/keeps/going/without/any/space/in/it/at/all/so/it/cannot/wrap/at/a/word/boundary/anywhere",
      );

      const box = await measure(field(page, "c1"));
      expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
      expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
    });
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

test("Shift+Enter starts a new line in the field", async ({ page }) => {
  await focused(page);
  await page.keyboard.type("8080");

  await page.keyboard.press("Shift+Enter");
  await page.keyboard.type("or 9090");

  await expect(field(page, "c1")).toHaveValue("8080\nor 9090");
  await expect(card(page, "c1")).toHaveAttribute("data-state", "open");
});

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

// Measures up to 3 times and passes on the first with board F's median within
// twice board S's. Only a median over that is measured again: any other failure
// fails at once.
async function fullBoardKeysKeepUp(browser: Browser, smallUrl: string, fullUrl: string, shown: string) {
  const slow: string[] = [];
  for (let n = 1; n <= 3; n++) {
    const { small, full } = await timedKeys(browser, smallUrl, fullUrl, shown);
    if (full <= 2 * small) return;
    const over = `try ${n}: board F ${full.toFixed(1)} ms, board S ${small.toFixed(1)} ms`;
    console.log(`a key showed slowly on the full board on ${over}`);
    slow.push(over);
  }
  expect(slow, "all 3 tries had board F's median keydown to next frame over twice board S's").toEqual([]);
}

// Types into a fresh page of each board by turns, and returns each board's
// median time from keydown to the next frame.
async function timedKeys(browser: Browser, smallUrl: string, fullUrl: string, shown: string): Promise<{ small: number; full: number }> {
  const small = await timedPage(browser, smallUrl, "c1");
  const big = await timedPage(browser, fullUrl, shown);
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
  await small.context().close();
  await big.context().close();
  return { small: median(s), full: median(f) };
}

type Watch = { response?: number; shown?: number; tasks: { start: number; duration: number }[] };

// Records, in the page's own clock, when the first board reply carrying text
// arrives (from a listener added before the page's own, so the page's handling
// of the reply falls after it), when the frame that first draws text is done,
// and every long task.
function watchFor(text: string) {
  const watch: Watch = { tasks: [] };
  (window as any).__watch = watch;
  const observer = new PerformanceObserver((list) => {
    for (const e of list.getEntries()) watch.tasks.push({ start: e.startTime, duration: e.duration });
  });
  observer.observe({ type: "longtask" });
  window.XMLHttpRequest = class extends XMLHttpRequest {
    constructor() {
      super();
      this.addEventListener("load", () => {
        if (watch.response === undefined && this.responseURL.includes("/api/board") && this.responseText.includes(text)) {
          watch.response = performance.now();
        }
      });
    }
  };
  let drawn = false;
  new MutationObserver((records) => {
    if (drawn) return;
    drawn = records.some((r) =>
      r.type === "characterData"
        ? r.target.textContent!.includes(text)
        : Array.from(r.addedNodes).some((n) => n.textContent!.includes(text)),
    );
    if (drawn) requestAnimationFrame(() => setTimeout(() => (watch.shown = performance.now()), 0));
  }).observe(document, { subtree: true, childList: true, characterData: true });
}

// Tries up to 3 new asks, each from a session with no shown card on board F,
// and passes on the first that runs no long task. Only a long task is tried
// again: any other failure of a try fails at once. Each try has a fresh page,
// so that each times the first new ask that page draws: on a reused page a
// stall that only the first one runs would pass on try 2.
async function newAskDoesNotStallTyping(browser: Browser, request: APIRequestContext, url: string, shown: string, project: string) {
  const stalled: string[] = [];
  for (let n = 1; n <= 3; n++) {
    const ask = { session: `f${11 + n}`, source: `story-${11 + n}`, question: `Which host for try ${n}?` };
    const { stalls, apart } = await timedNewAsk(browser, request, url, shown, project, ask);
    if (stalls.length === 0) return;
    const stall = `try ${n}: [${stalls.join(", ")}] ms, reply to frame ${apart} ms`;
    console.log(`a new ask stalled typing on ${stall}`);
    stalled.push(stall);
  }
  expect(stalled, "all 3 tries ran tasks over 50 ms (their ms) between the reply carrying the new ask and its frame").toEqual([]);
}

// Posts the ask while the owner types on a fresh page, and returns the long
// tasks between the reply carrying it and its frame.
async function timedNewAsk(
  browser: Browser,
  request: APIRequestContext,
  url: string,
  shown: string,
  project: string,
  { session, source, question }: { session: string; source: string; question: string },
): Promise<{ stalls: number[]; apart: number }> {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.addInitScript(watchFor, question);
  await page.goto(`${url}/`);
  await expect(page.locator('[data-part="file-link"]').first(), "board F's text should be linked").toBeVisible();
  const answer = field(page, shown);
  await answer.click();
  const cdp = await context.newCDPSession(page);
  await cdp.send("Emulation.setCPUThrottlingRate", { rate: 4 });
  await page.keyboard.type("warm up", { delay: 60 });

  let typing = true;
  let keys = 0;
  const typist = (async () => {
    while (typing) {
      const next = Date.now() + 60;
      await page.keyboard.press("x");
      keys++;
      await page.waitForTimeout(Math.max(0, next - Date.now()));
    }
  })();
  try {
    await page.waitForTimeout(1000);
    const posted = await request.post(`${url}/api/asks`, {
      data: {
        session,
        project,
        source,
        kind: "story",
        briefing: "the next step",
        asks: [{ question, options: ["a", "b"], recommendation: "a", why: "It is the simplest." }],
      },
    });
    expect(posted.status(), `POST /api/asks for ${question} should succeed`).toBe(200);
    await expect(page.getByText(question, { exact: true }), `${question} should be shown within 3 seconds of its post`).toBeVisible({ timeout: 3000 });
    // Long task entries arrive after the task they report.
    await page.waitForTimeout(1000);
  } finally {
    typing = false;
    await typist;
  }

  const watch: Watch = await page.evaluate(() => (window as any).__watch);
  expect(watch.response, `the page should have received a board reply carrying ${question}`).toBeDefined();
  expect(watch.shown, `the frame drawing ${question} should be done`).toBeDefined();
  const stalls = watch.tasks
    .filter((t) => t.start + t.duration > watch.response! && t.start < watch.shown!)
    .map((t) => Math.round(t.duration));
  await expect(answer, "the field should hold every key typed").toHaveValue("warm up" + "x".repeat(keys));
  await context.close();
  return { stalls, apart: Math.round(watch.shown! - watch.response!) };
}

const phoneAnswer =
  "port 8080 unless the proxy already holds it, in which case take 9090";

const sizeAdjust = (l: Locator) =>
  l.evaluate((el) => getComputedStyle(el).getPropertyValue("text-size-adjust"));

const expectNoSidewaysScroll = async (page: Page) =>
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);

// Chromium shows neither the phone's zoom on a small field, nor the enlarging of
// text that an iPhone does by itself unless the size adjustment is 100%, nor the
// iPhone's keyboard, which sends an Enter that carries Shift with no Shift
// keydown before it when it turns Shift on by itself. The other cases of Enter
// are elm-test (web/tests/Kit/ControlsTest.elm,
// web/tests/Threads/CardViewTest.elm, web/tests/Threads/AnswerTest.elm).
test("a card and its answer field take the screen's width", async ({
  browser,
  page: mouse,
}) => {
  server = await startServer();
  servers.push(server);
  const question = "Which port should the proxy listen on while the old one is still bound?";
  await session(server.url, "s1", "/work/shop").asks([
    { question, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
  ]);
  const { page, context } = await openOnPhone(browser, server.url);
  await expect(card(page, "c1")).toContainText(question);

  await field(page, "c1").tap();
  await field(page, "c1").fill(phoneAnswer);

  await expect(field(page, "c1")).toHaveValue(phoneAnswer);
  const pad = await page.evaluate(() => {
    const px = (e: Element, p: string) =>
      parseFloat(getComputedStyle(e).getPropertyValue(p));
    const side = (e: Element) => ({
      left: px(e, "margin-left") + px(e, "padding-left"),
      right: px(e, "margin-right") + px(e, "padding-right"),
    });
    const h = side(document.documentElement);
    const b = side(document.body);
    return { left: h.left + b.left, right: h.right + b.right };
  });
  const c = await box(card(page, "c1"));
  expect(c.left, "c1 should start at the page's left padding").toBeCloseTo(
    pad.left,
    1,
  );
  expect(c.right, "c1 should end at the page's right padding").toBeCloseTo(
    390 - pad.right,
    1,
  );
  const column = await box(card(page, "c1").locator(":scope > div"));
  const f = await box(field(page, "c1"));
  expect(f.left, "the field should start at the text column").toBeCloseTo(
    column.left,
    1,
  );
  expect(f.right, "the field should end at the text column").toBeCloseTo(
    column.right,
    1,
  );
  const actions = card(page, "c1").locator(".actions button");
  const p = await box(actions.filter({ hasText: "park" }));
  const u = await box(actions.filter({ hasText: /^Use$/ }));
  for (const [name, b] of [
    ["park", p],
    ["Use", u],
  ] as const) {
    expect(b.top, `${name} should be below the field`).toBeGreaterThanOrEqual(
      f.bottom - 0.5,
    );
    expect(b.left, `${name} should be whole inside the page`).toBeGreaterThanOrEqual(
      0,
    );
    expect(b.right, `${name} should be whole inside the page`).toBeLessThanOrEqual(
      390,
    );
  }
  await expectNoSidewaysScroll(page);

  for (const width of [1280, 390]) {
    await test.step(`with a mouse at ${width}, the field's text stays 14 pixels`, async () => {
      await openAtWidth(mouse, server.url, width);
      await expect(card(mouse, "c1")).toContainText(question);

      expect(await fontSize(field(mouse, "c1")), "the answer field's font size").toBe(14);
    });
  }

  await test.step("the field's text is big enough not to zoom the phone", async () => {
    expect(
      await fontSize(field(page, "c1")),
      "the answer field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("a text input added to the card is big enough not to zoom the phone", async () => {
    await card(page, "c1").evaluate((el) => {
      const input = document.createElement("input");
      input.type = "text";
      el.append(input);
    });

    expect(
      await fontSize(card(page, "c1").locator('input[type="text"]')),
      "the added input's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("held sideways, the answer field's text is big enough not to zoom the phone", async () => {
    await page.setViewportSize({ width: 844, height: 390 });

    expect(
      await fontSize(field(page, "c1")),
      "the answer field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("Shift then Enter leaves a new line in the box", async () => {
    await field(page, "c1").fill("port 8080");
    await field(page, "c1").press("Shift");
    await field(page, "c1").press("Enter");

    await expect(field(page, "c1")).toHaveValue("port 8080\n");
    await expect(card(page, "c1")).toHaveAttribute("data-state", "open");
  });

  await test.step("Enter with the phone's own Shift answers the card", async () => {
    await field(page, "c1").fill("port 9090");
    // press("Shift+Enter") would send a Shift keydown first, as a tap does.
    await field(page, "c1").dispatchEvent("keydown", { key: "Enter", shiftKey: true });

    await expect(card(page, "c1")).toHaveAttribute(
      "data-state",
      "answered, typed",
    );
  });

  await session(server.url, "s2", "/work/shop").asks(
    [
      {
        question: "Which port should the proxy listen on?",
        details: [{ title: "Today", body: "We use 4747." }],
      },
    ],
    { source: "story-2" },
  );

  for (const [way, viewport] of [
    ["upright", { width: 390, height: 844 }],
    ["sideways", { width: 844, height: 390 }],
  ] as const) {
    await test.step(`held ${way}, a card's opened detail keeps the size the page gives it`, async () => {
      await page.setViewportSize(viewport);
      await page.reload();
      const detailed = card(page, "c2");
      const paragraph = detailed.locator("details p", { hasText: "We use 4747." });

      await detailed.locator("summary", { hasText: "Today" }).tap();

      await expect(paragraph).toBeVisible();
      expect
        .soft(
          {
            sizeAdjust: await sizeAdjust(paragraph),
            paragraphFontSize: await fontSize(paragraph),
            questionFontSize: await fontSize(detailed.locator('[data-part="question"]')),
          },
          `the detail's paragraph and the question, held ${way}`,
        )
        .toEqual({ sizeAdjust: "100%", paragraphFontSize: 13, questionFontSize: 16 });
    });
  }

  await test.step("the page's html element has the size adjustment 100%", async () => {
    expect(await sizeAdjust(page.locator("html")), "the html element's size adjustment").toBe("100%");
  });

  await context.close();
});
