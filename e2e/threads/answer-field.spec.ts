// That the answer field grows with what you type and fits its thread, in a
// window and on a phone, that it stays under the bar while you scroll through
// the thread you type in, and that typing in it stays fast on a full docket.
// The cases: the Elm and Go tests of threads.

import { test, expect, APIRequestContext, Page, Locator, Browser } from "@playwright/test";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { fillDocket } from "../helpers/full-docket";
import {
  barBottom, box, fontSize, frames, openAtWidth, openOnPhone, restingY, sidewaysBy, uncovered,
} from "../helpers/screen";
import { session } from "../helpers/session";
import {
  detail, detailText, detailToggle, fields, fileLink, hints, openDetails, parkButton, questionLine,
  seenWithAndWithoutDetails, textColumn, thread, type, useButton, whileOn, whileOpen, whileTypeAnswered,
  whileTypingIn,
} from "./you";

let server: Server;
const servers: Server[] = [];

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// The thread most tests type in, and its field.
const port = (page: Page) => thread(page, "Which port?");
const portField = (page: Page) => fields(port(page));

// The question of a thread shown on the full docket, one of fillDocket's asks.
const fullDocketQuestion = "Which port for service 0-25?";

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

async function startWithPort() {
  server = await startServer();
  servers.push(server);
  await session(server.url, "s1", "/work/shop").asks([
    {
      question: "Which port?",
      options: ["8080", "9090"],
      why: "It is the simplest.",
      details: [{ title: "Why 8080", body: "Nothing else holds it." }],
    },
  ]);
}

// Opens the docket, moves to the thread and puts the cursor in its field.
async function focused(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(port(page)).toHaveCount(1);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(whileOn(port(page))).toHaveCount(1);
  await expect(portField(page), "the answer field should be a textarea").toHaveCount(1);
  await portField(page).focus();
}

// What the actions row leaves for the field: its content width less the width
// and margins of every other shown item and the gaps between all the items.
async function rowFreeSpace(page: Page): Promise<{ free: number; items: number }> {
  return portField(page).evaluate((el) => {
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

// The stylesheet's fallback without field-sizing is a go test
// (internal/server/styleguide_test.go).
test("the empty field is one line high and 20 characters wide", async ({ page }) => {
  await startWithPort();
  await focused(page);
  await expect(portField(page)).toHaveAttribute("placeholder", /.+/);
  const withPlaceholder = await measure(portField(page));
  await portField(page).evaluate((el) => el.removeAttribute("placeholder"));
  const without = await measure(portField(page));
  const twenty = await portField(page).evaluate((el) => {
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

test("the field widens as you type, almost as fast on a full docket", { tag: "@long" }, async ({
  page,
  browser,
  request,
}) => {
  test.setTimeout(120_000);
  await startWithPort();
  await focused(page);
  const empty = await measure(portField(page));

  await page.keyboard.type("port 8080 unless the proxy already holds it");

  const typed = await measure(portField(page));
  expect(typed.width, "the typed field should be wider than the empty one").toBeGreaterThan(empty.width + 20);
  expect(typed.height, "still one line high").toBeLessThan(typed.lineHeight * 2);
  const parkTop = (await parkButton(port(page)).boundingBox())!.y;
  const useTop = (await useButton(port(page)).boundingBox())!.y;
  const fieldBox = (await portField(page).boundingBox())!;
  expect(Math.abs(parkTop - fieldBox.y), "park on the field's line").toBeLessThan(fieldBox.height);
  expect(Math.abs(useTop - fieldBox.y), "Use on the field's line").toBeLessThan(fieldBox.height);

  const bin = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const project = mkdtempSync(join(tmpdir(), "docket-proj-"));
  try {
    writeFileSync(join(bin, "bd"), "#!/bin/sh\necho dk\n");
    chmodSync(join(bin, "bd"), 0o755);
    const full = await startServer([], undefined, { PATH: `${bin}:${process.env.PATH}` });
    servers.push(full);

    await test.step("you type on a full docket, and a key shows almost as fast as on a small one", async () => {
      await fillDocket(request, full.url, project);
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
      expect(second.status(), "POST /api/asks for the small docket's second thread should succeed").toBe(200);

      await fullDocketKeysKeepUp(browser, server.url, full.url);
    });

    await test.step("a new ask on a full docket does not stall your typing", async () => {
      await newAskDoesNotStallTyping(browser, request, full.url, project);
    });
  } finally {
    rmSync(bin, { recursive: true, force: true });
    rmSync(project, { recursive: true, force: true });
  }
});

test.describe("on a narrow screen", () => {
  test.use({ viewport: { width: 1000, height: 800 } });

  test("past the widest the field wraps and fills the free space", async ({ page }) => {
    await startWithPort();
    await focused(page);
    const empty = await measure(portField(page));

    await page.keyboard.type(
      "port 8080 unless the proxy already holds it, in which case take 9090 and tell me which one you picked so I can update the firewall rules",
    );

    const box = await measure(portField(page));
    const space = await rowFreeSpace(page);
    expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
    expect(box.scrollHeight, "all the text shows without scrolling").toBeLessThanOrEqual(box.clientHeight);
    expect(box.width, "the field is as wide as the free space beside park, Use, hints and gaps").toBeCloseTo(space.free, 0);
    const park = (await parkButton(port(page)).boundingBox())!;
    const use = (await useButton(port(page)).boundingBox())!;
    const fieldBox = (await portField(page).boundingBox())!;
    for (const [name, b] of [["park", park], ["Use", use]] as const) {
      expect(b.y, `${name} starts within the field's vertical band`).toBeLessThan(fieldBox.y + fieldBox.height);
      expect(b.y + b.height, `${name} ends within the field's vertical band`).toBeGreaterThan(fieldBox.y);
    }

    await test.step("you press Escape, and the field fills the free space beside the hints", async () => {
      await page.keyboard.press("Escape");

      await expect(whileOn(port(page))).toHaveCount(1);
      await expect(portField(page), "the typed text stays in the field").toHaveValue(/which one you picked/);
      const shownHints = hints(port(page));
      await expect(shownHints.first(), "the Focused hints are shown").toBeVisible();
      const wraps = await shownHints.evaluateAll((els) =>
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
      const box = await measure(portField(page));
      const space = await rowFreeSpace(page);
      expect(box.width, "the field is as wide as the free space beside park, Use and the hints").toBeCloseTo(space.free, 0);
      const park = (await parkButton(port(page)).boundingBox())!;
      const use = (await useButton(port(page)).boundingBox())!;
      const fieldBox = (await portField(page).boundingBox())!;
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
  const f = await portField(page).evaluate((el) => el.scrollWidth !== el.clientWidth);
  const p = await page.evaluate(() => document.documentElement.scrollWidth !== document.documentElement.clientWidth);
  return { field: f, page: p };
}

async function parkAndUseOnFieldsLine(page: Page) {
  const fieldBox = (await portField(page).boundingBox())!;
  for (const name of ["park", "Use"]) {
    const b = (await port(page).getByRole("button", { name, exact: true }).boundingBox())!;
    expect(b.y, `${name} starts within the field's vertical band`).toBeLessThan(fieldBox.y + fieldBox.height);
    expect(b.y + b.height, `${name} ends within the field's vertical band`).toBeGreaterThan(fieldBox.y);
  }
}

// A project is at most 800px wide, so its field never reaches 100ch and fills
// the project's free space.
test.describe("in a wide window", () => {
  test.use({ viewport: { width: 1600, height: 900 } });

  test("the field fills its project's width, and the page does not scroll sideways", async ({ page }) => {
    await startWithPort();
    await focused(page);
    const empty = await measure(portField(page));

    await page.keyboard.type(longAnswer);

    const box = await measure(portField(page));
    const space = await rowFreeSpace(page);
    const w = await contentAndHundred(portField(page));
    expect(box.width, "the field is as wide as the free space beside park and Use").toBeCloseTo(space.free, 0);
    expect(w.content, "the content box is less than 100ch wide").toBeLessThan(w.hundred);
    expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
    await parkAndUseOnFieldsLine(page);
    expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });

    await test.step("you narrow the window to 900, and the field still fills its width", async () => {
      await page.setViewportSize({ width: 900, height: 800 });

      const box = await measure(portField(page));
      const space = await rowFreeSpace(page);
      const w = await contentAndHundred(portField(page));
      expect(box.width, "the field is as wide as the free space beside park and Use").toBeCloseTo(space.free, 0);
      expect(w.content, "the content box is less than 100ch wide").toBeLessThan(w.hundred);
      await parkAndUseOnFieldsLine(page);
      expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
    });

    await test.step("you type a word longer than a line, and it wraps", async () => {
      await portField(page).fill("");
      const empty = await measure(portField(page));

      await page.keyboard.type(
        "https://example.com/a/very/long/path/that/keeps/going/without/any/space/in/it/at/all/so/it/cannot/wrap/at/a/word/boundary/anywhere",
      );

      const box = await measure(portField(page));
      expect(box.height, "more than one line high").toBeGreaterThan(empty.height * 1.5);
      expect(await scrollsSideways(page), "neither the field nor the page scrolls sideways").toEqual({ field: false, page: false });
    });
  });
});

test("past eight lines the field stops growing and scrolls", async ({ page }) => {
  await startWithPort();
  await focused(page);
  const eight = Array.from({ length: 8 }, (_, i) => `line ${i}`);
  for (const l of eight) {
    await page.keyboard.type(l);
    await page.keyboard.press("Shift+Enter");
  }
  await page.keyboard.type("line 8");
  const atNine = await measure(portField(page));

  for (let i = 9; i < 14; i++) {
    await page.keyboard.press("Shift+Enter");
    await page.keyboard.type(`line ${i}`);
  }

  const later = await measure(portField(page));
  expect(later.height, "height stops growing past eight lines").toBeCloseTo(atNine.height, 0);
  expect(later.clientHeight, "at least eight lines high").toBeGreaterThanOrEqual(later.lineHeight * 8);
  expect(later.height, "at most eight lines high").toBeLessThanOrEqual(later.lineHeight * 8 + 24);
  expect(later.scrollHeight, "the field scrolls").toBeGreaterThan(later.clientHeight);
});

// A used answer's new line, kept in its typed answer, is in e2e/threads/answer.spec.ts.
test("Shift+Enter starts a new line in the field", async ({ page }) => {
  await startWithPort();
  await focused(page);
  await page.keyboard.type("8080");

  await page.keyboard.press("Shift+Enter");
  await page.keyboard.type("or 9090");

  await expect(portField(page)).toHaveValue("8080\nor 9090");
  await expect(whileOpen(port(page))).toHaveCount(1);
});

async function timedPage(browser: Browser, url: string, question: string): Promise<Page> {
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
  const answer = fields(thread(page, question));
  await expect(answer).toBeVisible();
  await answer.click();
  return page;
}

const keyTimes = (page: Page): Promise<number[]> => page.evaluate(() => (window as any).__lat);
const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor((xs.length - 1) / 2)];

// A key typed into a shown thread on a docket of 364 threads (12 shown) reaches
// the next frame in at most twice the median time it takes on a docket of 2,
// both pages on a CPU slowed 4 times and typed into by turns. Measures up to 3
// times, on fresh pages, and passes on the first within that. Only a median over
// it is measured again, and named in the run's output with both medians: any
// other failure fails at once.
async function fullDocketKeysKeepUp(browser: Browser, smallUrl: string, fullUrl: string) {
  const slow: string[] = [];
  for (let n = 1; n <= 3; n++) {
    const { small, full } = await timedKeys(browser, smallUrl, fullUrl);
    if (full <= 2 * small) return;
    const over = `try ${n}: the full docket ${full.toFixed(1)} ms, the small docket ${small.toFixed(1)} ms`;
    console.log(`a key showed slowly on the full docket on ${over}`);
    slow.push(over);
  }
  expect(slow, "all 3 tries had the full docket's median keydown to next frame over twice the small docket's").toEqual([]);
}

// Types into a fresh page of each docket by turns, and returns each docket's
// median time from keydown to the next frame.
async function timedKeys(browser: Browser, smallUrl: string, fullUrl: string): Promise<{ small: number; full: number }> {
  const small = await timedPage(browser, smallUrl, "Which port?");
  const big = await timedPage(browser, fullUrl, fullDocketQuestion);
  await expect(fileLink(big.locator("body")).first(), "the full docket's text should be linked").toBeVisible();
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
  await expect(portField(small), "the small docket's answer field should hold every key typed").toHaveValue("warm up" + "x".repeat(100));
  await expect(fields(thread(big, fullDocketQuestion)), "the full docket's answer field should hold every key typed").toHaveValue("warm up" + "x".repeat(100));
  await small.context().close();
  await big.context().close();
  return { small: median(s), full: median(f) };
}

type Watch = { response?: number; shown?: number; tasks: { start: number; duration: number }[] };

// Records, in the page's own clock, when the first /api/snapshot reply carrying text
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
        if (watch.response === undefined && this.responseURL.includes("/api/snapshot") && this.responseText.includes(text)) {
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

// With you typing on the full docket on a CPU slowed 4 times, a new ask is drawn
// with no task over 50 ms from the poll response that brings it until it is
// shown, and each ask posted is shown within 3 seconds. Tries up to 3 new asks,
// each from a session with no shown thread on the full docket, and passes on the
// first that runs no such task. Only such a task is tried again, and named in
// the run's output with the try's task times: any other failure of a try fails
// at once. Each try has a fresh page, so that each times the first new ask that
// page draws: on a reused page a stall that only the first one runs would pass
// on try 2. What a poll's reply carries is tested in
// internal/server/board_since_test.go.
async function newAskDoesNotStallTyping(browser: Browser, request: APIRequestContext, url: string, project: string) {
  const stalled: string[] = [];
  for (let n = 1; n <= 3; n++) {
    const ask = { session: `f${11 + n}`, source: `story-${11 + n}`, question: `Which host for try ${n}?` };
    const { stalls, apart } = await timedNewAsk(browser, request, url, project, ask);
    if (stalls.length === 0) return;
    const stall = `try ${n}: [${stalls.join(", ")}] ms, reply to frame ${apart} ms`;
    console.log(`a new ask stalled typing on ${stall}`);
    stalled.push(stall);
  }
  expect(stalled, "all 3 tries ran tasks over 50 ms (their ms) between the reply carrying the new ask and its frame").toEqual([]);
}

// Posts the ask while you type on a fresh page, and returns the long
// tasks between the reply carrying it and its frame.
async function timedNewAsk(
  browser: Browser,
  request: APIRequestContext,
  url: string,
  project: string,
  { session, source, question }: { session: string; source: string; question: string },
): Promise<{ stalls: number[]; apart: number }> {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.addInitScript(watchFor, question);
  await page.goto(`${url}/`);
  await expect(fileLink(page.locator("body")).first(), "the full docket's text should be linked").toBeVisible();
  const answer = fields(thread(page, fullDocketQuestion));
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
    // Not a locator expect: each unmet try of one snapshots the whole page on the
    // slowed main thread, which uses up the 3 seconds.
    await expect
      .poll(() => page.evaluate(() => (window as any).__watch.shown !== undefined), {
        message: `${question} should be shown within 3 seconds of its post`,
        timeout: 3000,
        intervals: [100],
      })
      .toBe(true);
    expect(await page.getByText(question, { exact: true }).isVisible(), `${question} should be shown`).toBe(true);
    // Long task entries arrive after the task they report.
    await page.waitForTimeout(1000);
  } finally {
    typing = false;
    await typist;
  }

  const watch: Watch = await page.evaluate(() => (window as any).__watch);
  expect(watch.response, `the page should have received an /api/snapshot reply carrying ${question}`).toBeDefined();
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
test("on a phone a thread and its answer field take the screen's width but for the indent", async ({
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
  const asked = thread(page, question);
  await expect(asked).toHaveCount(1);

  await fields(asked).tap();
  await fields(asked).fill(phoneAnswer);

  await expect(fields(asked)).toHaveValue(phoneAnswer);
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
  const c = await box(asked);
  expect(c.left, "the thread should be indented under its briefing, less than on a wide screen").toBeCloseTo(
    pad.left + 8,
    1,
  );
  // 8px alone hardly shows in the dark scheme, where a thread has the page's
  // own ground.
  await expect(asked, "a line should run down the thread's left side").toHaveCSS("border-left-width", "2px");
  await expect(asked, "a line should run down the thread's left side").toHaveCSS("border-left-style", "solid");
  expect(c.right, "the thread should end at the page's right padding").toBeCloseTo(
    390 - pad.right,
    1,
  );
  const column = await box(textColumn(asked));
  const f = await box(fields(asked));
  expect(f.left, "the field should start at the text column").toBeCloseTo(
    column.left,
    1,
  );
  expect(f.right, "the field should end at the text column").toBeCloseTo(
    column.right,
    1,
  );
  const p = await box(parkButton(asked));
  const u = await box(useButton(asked));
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
    await test.step(`with a mouse at ${width}, the text you type stays 14 pixels`, async () => {
      await openAtWidth(mouse, server.url, width);
      await expect(thread(mouse, question)).toHaveCount(1);

      expect(await fontSize(fields(thread(mouse, question))), "the answer field's font size").toBe(14);
    });
  }

  await test.step("the field's text is big enough not to zoom the phone", async () => {
    expect(
      await fontSize(fields(asked)),
      "the answer field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("a text input added to the thread is big enough not to zoom the phone", async () => {
    await asked.evaluate((el) => {
      const input = document.createElement("input");
      input.type = "text";
      el.append(input);
    });

    expect(
      await fontSize(asked.locator('input[type="text"]')),
      "the added input's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("held sideways, the answer field's text is big enough not to zoom the phone", async () => {
    await page.setViewportSize({ width: 844, height: 390 });

    expect(
      await fontSize(fields(asked)),
      "the answer field's font size",
    ).toBeGreaterThanOrEqual(16);
  });

  await test.step("you press Shift then Enter, and get a new line in the field", async () => {
    await fields(asked).fill("port 8080");
    await fields(asked).press("Shift");
    await fields(asked).press("Enter");

    await expect(fields(asked)).toHaveValue("port 8080\n");
    await expect(whileOpen(asked)).toHaveCount(1);
  });

  await test.step("you press Enter with the phone's own Shift, and the thread is answered", async () => {
    await fields(asked).fill("port 9090");
    // press("Shift+Enter") would send a Shift keydown first, as a tap does.
    await fields(asked).dispatchEvent("keydown", { key: "Enter", shiftKey: true });

    await expect(whileTypeAnswered(asked)).toHaveCount(1);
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
    await test.step(`held ${way}, a thread's opened detail keeps the size the page gives it`, async () => {
      await page.setViewportSize(viewport);
      await page.reload();
      const detailed = thread(page, "Which port should the proxy listen on?");
      const paragraph = detailText(detailed, "We use 4747.");

      await detailToggle(detailed).filter({ hasText: "Today" }).tap();

      await expect(paragraph).toBeVisible();
      expect
        .soft(
          {
            sizeAdjust: await sizeAdjust(paragraph),
            paragraphFontSize: await fontSize(paragraph),
            questionFontSize: await fontSize(questionLine(detailed)),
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

// A server with a thread whose one detail is long, each of its lines reaching
// across the thread, and after it a thread taller than the window.
async function startWithLongPort() {
  server = await startServer();
  servers.push(server);
  const line = "- " + "MMMMMMM ".repeat(12);
  await session(server.url, "s1", "/work/shop").asks([
    {
      question: "Which port?",
      options: ["8080", "9090"],
      why: "It is the simplest.",
      details: [{ title: "Why 8080", body: Array(100).fill(line).join("\n") }],
    },
    { question: "Which host?", options: ["localhost", "0.0.0.0"], why: "MMMMMMM ".repeat(500) },
  ]);
}

async function scrollDownTo(page: Page, y: number) {
  await page.evaluate((y) => window.scrollTo(0, y), y);
  expect(await restingY(page), "the page should stand where it was scrolled to").toBe(y);
}

// Opens the thread's detail and goes back to the page's top.
async function openPortDetail(page: Page) {
  await expect(port(page)).toHaveCount(1);
  await detailToggle(port(page)).click();
  await expect(openDetails(port(page))).toHaveCount(1);
  // Opening a long detail scrolls to it some frames later.
  await frames(page, 6);
  await restingY(page);
  await scrollDownTo(page, 0);
  const open = await box(detail(port(page)));
  expect(open.bottom - open.top, "the open detail should be long").toBeGreaterThanOrEqual(1600);
}

// The field, park and Use are whole on the screen, under the bar, the field
// right below it, and nothing of the details shows through or above them.
async function expectRowUnderBar(page: Page) {
  const under = await barBottom(page);
  const height = page.viewportSize()!.height;
  const parts = { field: portField(page), park: parkButton(port(page)), Use: useButton(port(page)) };
  const field = await box(parts.field);
  // The outline lies 2 px outside the box, and the box is measured to half a pixel.
  expect(field.top - under, "the field's outline should not be behind the bar").toBeGreaterThanOrEqual(1.5);
  expect(field.top - under, "the field should start right below the bar").toBeLessThanOrEqual(8);
  let rowBottom = 0;
  for (const [name, part] of Object.entries(parts)) {
    const b = await box(part);
    expect(b.top, `${name} should be below the bar`).toBeGreaterThanOrEqual(under - 0.5);
    expect(b.bottom, `${name} should be inside the window`).toBeLessThanOrEqual(height);
    expect(await uncovered(part), `nothing should be painted over ${name}`).toBe(true);
    rowBottom = Math.max(rowBottom, b.bottom);
  }

  const card = await box(port(page));
  const details = await box(detail(port(page)));
  expect(details.top, "the details should reach above the row").toBeLessThan(under);
  expect(details.bottom, "the details should reach below the row").toBeGreaterThan(rowBottom);
  // From the bar down, so that the strip above the field is looked at too.
  const y = Math.ceil(under);
  const seen = await seenWithAndWithoutDetails(page, {
    x: card.left, y, width: card.right - card.left, height: Math.floor(rowBottom) - y,
  });
  expect(seen.shown.equals(seen.hidden), "no text of the details should show through or above the row").toBe(true);
}

async function expectFieldGone(page: Page) {
  await expect
    .poll(async () => (await box(portField(page))).bottom - (await barBottom(page)), {
      message: "the field should be above the room under the bar",
    })
    .toBeLessThanOrEqual(0);
}

test("the field you type in stays under the bar while you scroll through its thread", { tag: "@long" }, async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 700 });
  await startWithLongPort();
  await page.goto(`${server.url}/`);
  await openPortDetail(page);
  const field = portField(page);
  await type(port(page), "8080, because");
  await expect(whileTypingIn(port(page))).toHaveCount(1);
  const stood = await box(field);

  await test.step("you scroll down, and the field stays with park and Use beside it", async () => {
    await scrollDownTo(page, 800);

    await expectRowUnderBar(page);
    const typed = await box(field);
    const park = await box(parkButton(port(page)));
    const use = await box(useButton(port(page)));
    expect(park.right, "park should be beside the field").toBeLessThanOrEqual(typed.left);
    expect(use.left, "Use should be beside the field").toBeGreaterThanOrEqual(typed.right);
    for (const button of [park, use]) {
      expect(button.top, "the button should be in the field's row").toBeLessThan(typed.bottom);
      expect(button.bottom, "the button should be in the field's row").toBeGreaterThan(typed.top);
    }
  });

  await test.step("you type on, and the page does not move", async () => {
    await page.keyboard.type(" it is free");

    await expect(field).toHaveValue("8080, because it is free");
    await frames(page, 6);
    expect(await restingY(page), "the page should not have scrolled").toBe(800);
  });

  await test.step("you scroll back to the top, and the field stands where it stood", async () => {
    await scrollDownTo(page, 0);

    expect(await box(field)).toEqual(stood);
  });

  await test.step("you scroll on to the next thread, and the field leaves with its own", async () => {
    const host = thread(page, "Which host?");
    await scrollDownTo(page, Math.round((await box(host)).top - (await barBottom(page))));

    await expectFieldGone(page);
    expect(await uncovered(questionLine(host)), "nothing should cover the next question").toBe(true);
  });

  await test.step("you leave the field with Escape, and it scrolls with its thread", async () => {
    await scrollDownTo(page, 0);
    await field.focus();
    await scrollDownTo(page, 800);

    await page.keyboard.press("Escape");

    await expect(field).not.toBeFocused();
    await expectFieldGone(page);
  });

  await test.step("you click elsewhere, and the field scrolls with its thread", async () => {
    await scrollDownTo(page, 0);
    await field.focus();
    await scrollDownTo(page, 800);

    // On the details, well below the field.
    await page.mouse.click(600, 500);

    await expect(field).not.toBeFocused();
    await expectFieldGone(page);
  });

  await test.step("you scroll with eight lines typed, and the row stays whole", async () => {
    await scrollDownTo(page, 0);
    await type(port(page), Array.from({ length: 8 }, (_, i) => `line ${i + 1}`).join("\n"));
    const grown = await box(field);
    expect(grown.bottom - grown.top, "the field should have grown to eight lines").toBeGreaterThan(8 * 18);

    await scrollDownTo(page, 800);

    await expectRowUnderBar(page);
  });

  await test.step("you scroll 390 px wide, and the field and the buttons under it stay below the bar", async () => {
    await page.setViewportSize({ width: 390, height: 700 });
    await page.reload();
    await openPortDetail(page);
    await type(port(page), "8080, because");

    await scrollDownTo(page, 800);

    await expectRowUnderBar(page);
    const typed = await box(field);
    for (const button of [parkButton(port(page)), useButton(port(page))]) {
      expect((await box(button)).top, "the button should be under the field").toBeGreaterThanOrEqual(typed.bottom);
    }
  });
});
