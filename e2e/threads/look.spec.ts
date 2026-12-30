// What only a browser shows of how threads look: the colours, borders and sizes of
// their states in both schemes, and how projects and threads fit each window width.
// The cases: the Elm and Go tests of threads.

import { test, expect, Locator, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { Box, box, fontSize, openAtWidth, openOnPhone, sidewaysBy } from "../helpers/screen";
import { Ask, session } from "../helpers/session";
import {
  answeredLabel, briefing, countFigure, fields, firstOption, option, park, parkButton, parkedTag, pick, stack,
  thread, topicHeading, underProject, useButton, whileOn,
} from "./you";

let server: Server;
const servers: Server[] = [];

async function freshServer(env: NodeJS.ProcessEnv = {}) {
  server = await startServer([], undefined, env);
  servers.push(server);
}

test.beforeEach(() => freshServer());

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Three threads of one session: the port's, the title's and the flag's.
const askThree = () =>
  session(server.url, "s1", "/work/shop").asks(
    [
      {
        question: "Which port?",
        options: ["8080", "9090"],
        recommendation: "Use 8080",
        why: "It is free on every machine.",
      },
      { question: "Which title?", options: ["yes", "no"], recommendation: "yes", why: "It is the simplest." },
      { question: "Keep the flag?", options: ["yes", "no"], recommendation: "yes", why: "Nobody uses it." },
    ],
    { source: "story-1", kind: "story", briefing: "the server story" },
  );

// Opens the page, answers the port's thread and parks the title's.
async function answerAndPark(page: Page) {
  await page.goto(`${server.url}/`);
  const port = thread(page, "Which port?");
  await pick(port, "8080 (suggested)");
  await expect(port).toContainText("Answered");
  const title = thread(page, "Which title?");
  await park(title);
  await expect(title).toContainText("parked");
}

// quiet is the colour of a parked thread's text, of its tags and of the "Start
// here" tag; muted is that of the quiet text on the thread you are on.
const schemes = [
  { scheme: "dark", ground: "rgb(63, 63, 63)", picked: "rgb(140, 208, 211)", quiet: "rgb(159, 159, 143)", muted: "rgb(195, 191, 159)" },
  { scheme: "light", ground: "rgb(238, 238, 238)", picked: "rgb(17, 17, 17)", quiet: "rgb(107, 107, 102)", muted: "rgb(74, 74, 58)" },
] as const;

// The thread's own background and outline, and the colour of each of its texts.
function threadLook(of: Locator) {
  return of.evaluate((el) => {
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

function tagLook(of: Locator, label: string) {
  return of.locator('[data-part="tag"]', { hasText: label }).evaluate((el) => {
    const style = getComputedStyle(el);
    return { border: style.borderTopStyle, color: style.color, borderColor: style.borderTopColor };
  });
}

test("each thread shows its state in the system's colours", async ({ page }) => {
  await askThree();
  const port = thread(page, "Which port?");
  const title = thread(page, "Which title?");
  const flag = thread(page, "Keep the flag?");

  // The "Start here" tag is dashed, in the colour of the parked tag.
  await test.step("a kind tag is solid and quiet, muted on the thread you are on, and the Start here thread differs only by its tag", async () => {
    await page.goto(`${server.url}/`);
    await expect(port).toHaveAttribute("data-place", "start here");
    const solid = (colour: string) => ({ border: "solid", color: colour, borderColor: colour });
    await expect(title).toHaveAttribute("data-place", "none");
    for (const { scheme, quiet } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      expect
        .soft(await threadLook(port), `the Start here thread beside an open thread in ${scheme}`)
        .toEqual(await threadLook(title));
      expect
        .soft(await tagLook(port, "story"), `the kind tag on the Start here thread in ${scheme}`)
        .toEqual(solid(quiet));
      expect.soft(await tagLook(title, "story"), `the kind tag on "Which title?" in ${scheme}`).toEqual(solid(quiet));
      expect
        .soft(await tagLook(port, "Start here"), `the Start here tag in ${scheme}`)
        .toEqual({ border: "dashed", color: quiet, borderColor: quiet });
    }

    await firstOption(title).focus();
    await expect(title).toHaveAttribute("data-place", "focused");
    for (const { scheme, quiet, muted } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      expect
        .soft(await tagLook(title, "story"), `the kind tag on the thread you are on in ${scheme}`)
        .toEqual(solid(muted));
      expect.soft(await tagLook(flag, "story"), `the kind tag on "Keep the flag?" in ${scheme}`).toEqual(solid(quiet));
    }
  });
  await answerAndPark(page);

  await test.step("the stack's count is a large figure over its label", async () => {
    const figure = countFigure(stack(page, "s1"));
    await expect(figure).toHaveText("1/3");

    const question = await fontSize(flag.locator(".question"));
    expect(
      await fontSize(figure),
      "the figure should be at least twice the size of a thread's question",
    ).toBeGreaterThanOrEqual(2 * question);

    // Both boxes are read at once: the page may still be gliding.
    const [figureBox, labelBox] = await stack(page, "s1")
      .locator('[data-part="count"]')
      .evaluate((el) =>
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

    await expect(page.locator("body"), `the page's ground in ${scheme}`).toHaveCSS("background-color", ground);

    await expect(option(port, "8080 (suggested) ✓"), `the picked option of "Which port?" in ${scheme}`).toHaveCSS(
      "background-color",
      picked,
    );
    await expect(answeredLabel(port)).toHaveText("Answered");

    const tag = parkedTag(title);
    await expect(tag, `the parked tag of "Which title?" in ${scheme}`).toHaveText("parked");
    await expect(tag).toHaveCSS("color", quiet);
    await expect(tag, `the parked tag's border on "Which title?" in ${scheme}`).toHaveCSS("border-top-style", "dashed");

    await expect(flag).not.toContainText("Answered");
    await expect(flag).not.toContainText("parked");
  }
});

test("a parked thread looks as the style guide's does", async ({ page }) => {
  await askThree();
  await page.emulateMedia({ colorScheme: "dark" });
  await answerAndPark(page);
  // Parking "Which title?" moved focus on to the next thread, so it shows its
  // plain parked look.
  const look = async (of: Locator) => ({
    ...(await of.evaluate((el) => {
      const style = getComputedStyle(el);
      return { color: style.color, background: style.backgroundColor };
    })),
    tagBorder: await parkedTag(of).evaluate((el) => getComputedStyle(el).borderTopColor),
  });
  const onPage = await look(thread(page, "Which title?"));

  await page.goto(`${server.url}/_internal/style-guide/`);
  const guide = await look(
    page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: /^parked$/ }) })
      .locator('[data-piece="card"]'),
  );

  expect(onPage, 'the text colour, background and tag border colour of "Which title?"').toEqual(guide);
});

// Asks one question of a session, between two ports.
const askPorts = (id: string, project: string, question: string, details: Ask["details"] = []) =>
  session(server.url, id, project).asks(
    [{ question, options: ["8080", "9090"], recommendation: "8080", why: "Both are free.", details }],
    { source: "story-1" },
  );

// Opens the page in a window that wide, once the port's thread is shown.
async function open(page: Page, width: number) {
  await openAtWidth(page, server.url, width);
  await expect(thread(page, "Which port?")).toContainText("Which port?");
}

const width = (b: Box) => b.right - b.left;

function near(actual: number, expected: number, what: string) {
  expect(Math.abs(actual - expected), `${what}: want ${expected}, got ${actual}`).toBeLessThanOrEqual(1);
}

const pageWidth = (page: Page) =>
  page.evaluate(() => document.documentElement.clientWidth);

async function expectNoSidewaysScroll(page: Page) {
  expect(await sidewaysBy(page), "the page should not scroll sideways").toBe(0);
}

// The narrowest a project gets, the page's --project-min. Read it before resizing
// the window to fit it.
async function projectMin(page: Page): Promise<number> {
  const min = await page.evaluate(() =>
    parseFloat(
      getComputedStyle(document.querySelector('[data-piece="lanes"]')!).getPropertyValue(
        "--project-min",
      ),
    ),
  );
  expect(min, "--project-min should be set around the projects, between 420 and 600 pixels").toBeGreaterThan(420);
  expect(min, "--project-min should be set around the projects, between 420 and 600 pixels").toBeLessThanOrEqual(600);
  return min;
}

test("one project is the page's width up to 800", async ({ page }) => {
  await askPorts("s1", "/work/shop", "Which port?");
  await open(page, 700);

  for (const window of [700, 800, 801, 1920]) {
    await test.step(String(window), async () => {
      await page.setViewportSize({ width: window, height: 800 });

      const shop = await box(underProject(page, "/work/shop"));

      near(width(shop), window < 800 ? await pageWidth(page) : 800, "the width of /work/shop");
      near(shop.left, 0, "the left edge of /work/shop");
    });
  }
});

const withDetails = [{ title: "More", body: "Some more." }];

// The widest state of the port thread's buttons: details to open, then the
// field focused and Escape pressed, so the d and u hints show beside park and
// Use.
async function showHints(page: Page) {
  await fields(thread(page, "Which port?")).focus();
  await page.keyboard.press("Escape");
  await expect(
    thread(page, "Which port?").locator('.actions [data-part="hint"]'),
    "the d hint should show after Escape",
  ).toHaveCount(1);
}

async function twoProjects(details: Ask["details"] = []) {
  await askPorts("s1", "/work/shop", "Which port?", details);
  await askPorts("s2", "/work/till", "Which title?", details);
}

// Projects in a row share it equally, 32 pixels apart, and one that does not
// fit wraps below.
test("projects share a row up to 800 each", async ({ page }) => {
  await twoProjects();
  await open(page, 1600);

  for (const [window, each] of [
    [1600, 784],
    [1632, 800],
    [2560, 800],
  ]) {
    await test.step(String(window), async () => {
      await page.setViewportSize({ width: window, height: 800 });

      const shop = await box(underProject(page, "/work/shop"));
      const till = await box(underProject(page, "/work/till"));

      near(width(shop), each, "the width of /work/shop");
      near(width(till), each, "the width of /work/till");
      near(till.top, shop.top, "the top of /work/till");
      near(till.left, shop.right + 32, "the left edge of /work/till");
      near(shop.left, 0, "the left edge of /work/shop");
    });
  }

  await askPorts("s3", "/work/cafe", "Keep the flag?");
  await expect(underProject(page, "/work/cafe")).toBeVisible();

  for (const [window, each] of [
    [1920, (1920 - 64) / 3],
    [2560, 800],
  ]) {
    await test.step(`three at ${window}`, async () => {
      await page.setViewportSize({ width: window, height: 800 });

      const shop = await box(underProject(page, "/work/shop"));
      const till = await box(underProject(page, "/work/till"));
      const cafe = await box(underProject(page, "/work/cafe"));

      for (const [name, b] of [["shop", shop], ["till", till], ["cafe", cafe]] as const) {
        near(width(b), each, `the width of /work/${name}`);
        near(b.top, shop.top, `the top of /work/${name}`);
      }
      near(till.left, shop.right + 32, "the left edge of /work/till");
      near(cafe.left, till.right + 32, "the left edge of /work/cafe");
      near(shop.left, 0, "the left edge of /work/shop");
    });
  }

  await test.step("a wrap at 800", async () => {
    await page.setViewportSize({ width: 800, height: 800 });

    const shop = await box(underProject(page, "/work/shop"));
    const till = await box(underProject(page, "/work/till"));

    expect(till.top, "/work/till should be at or below the bottom of /work/shop").toBeGreaterThanOrEqual(
      shop.bottom - 1,
    );
    near(till.left, shop.left, "the left edge of /work/till");
    near(width(till), 800, "the width of the wrapped /work/till");
    await expectNoSidewaysScroll(page);
  });
});

test("two projects at their narrowest keep a thread's buttons on one line", async ({ page }) => {
  await twoProjects(withDetails);
  await open(page, 1600);
  const min = await projectMin(page);
  await page.setViewportSize({ width: 2 * min + 32, height: 800 });

  await showHints(page);

  const shop = await box(underProject(page, "/work/shop"));
  const till = await box(underProject(page, "/work/till"));
  near(width(shop), min, "the width of /work/shop");
  near(till.top, shop.top, "the top of /work/till");
  const port = thread(page, "Which port?");
  const field = await box(fields(port));
  const hints = port.locator('.actions [data-part="hint"]');
  for (const b of [
    await box(parkButton(port)),
    await box(useButton(port)),
    await box(hints.nth(0)),
  ]) {
    expect(b.top, "park, Use and the hints should share the field's line").toBeLessThan(field.bottom);
    expect(b.bottom, "park, Use and the hints should share the field's line").toBeGreaterThan(
      field.top,
    );
  }
  const actions = await port.locator(".actions").evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
  expect(actions.scroll, "the thread's buttons should not scroll sideways").toBe(actions.client);
  for (const l of [underProject(page, "/work/shop"), underProject(page, "/work/till")]) {
    const w = await l.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(w.scroll, "the project should not scroll sideways").toBe(w.client);
  }
  await expectNoSidewaysScroll(page);

  await test.step("a long path and session id", async () => {
    // The page shows a path under the server's HOME as "~/...", so HOME is
    // fixed outside this project to keep its long path whole.
    await freshServer({ HOME: "/home/owner" });
    await askPorts(
      "1d8474e7-b9e2-4f0c-8a8d-54cb3ad715d9",
      "/home/ba/workspace/bjornstack-app",
      "Which port?",
      withDetails,
    );
    await askPorts("s2", "/work/till", "Which title?", withDetails);
    await open(page, 1600);
    const min = await projectMin(page);
    await page.setViewportSize({ width: 2 * min + 32, height: 800 });
    await showHints(page);

    const first = underProject(page, "/home/ba/workspace/bjornstack-app");

    await expect(first).toBeVisible();
    for (const l of [first, underProject(page, "/work/till")]) {
      const w = await l.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
      expect(w.scroll, "the project should not scroll sideways").toBe(w.client);
    }
    const actions = await thread(page, "Which port?")
      .locator(".actions")
      .evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(actions.scroll, "the thread's buttons should not scroll sideways").toBe(actions.client);
    const till = await box(underProject(page, "/work/till"));
    near(till.top, (await box(first)).top, "the top of /work/till");
    await expectNoSidewaysScroll(page);
  });
});

test("a project never goes under the minimum width", async ({ page }) => {
  await twoProjects();
  await open(page, 1600);
  const min = await projectMin(page);
  await page.setViewportSize({ width: Math.ceil(2 * min + 32) - 2, height: 800 });

  const shop = await box(underProject(page, "/work/shop"));
  const till = await box(underProject(page, "/work/till"));

  expect(till.top, "/work/till should wrap below /work/shop").toBeGreaterThanOrEqual(shop.bottom - 1);
  expect(width(shop), "/work/shop should not be under the minimum").toBeGreaterThanOrEqual(min - 1);
  await expectNoSidewaysScroll(page);

  await test.step("three projects", async () => {
    await askPorts("s3", "/work/cafe", "Keep the flag?");
    await expect(underProject(page, "/work/cafe")).toBeVisible();
    await page.setViewportSize({ width: Math.ceil(3 * min + 64) - 2, height: 800 });

    const shop = await box(underProject(page, "/work/shop"));
    const till = await box(underProject(page, "/work/till"));
    const cafe = await box(underProject(page, "/work/cafe"));

    near(till.top, shop.top, "the top of /work/till");
    expect(cafe.top, "/work/cafe should wrap below /work/shop").toBeGreaterThanOrEqual(shop.bottom - 1);
    await expectNoSidewaysScroll(page);
  });
});

// The briefing over a thread's source.
const briefingOver = (page: Page, question: string) =>
  briefing(page.locator('[data-part="source"]', { has: thread(page, question) }));

test("a topic's sources stand under its heading, follow-ups under their threads, and the buttons stay on one line", async ({ page }) => {
  const s1 = session(server.url, "s1", "/work/shop");
  const underCart = { source: "story-3", topic: "the cart", briefing: "Where it stands.\n\n### Small print" };
  const [port] = await s1.asks([{ question: "Which port?", details: withDetails }], underCart);
  const [title] = await s1.asks([{ question: "Which title?" }], { source: "story-9" });
  await s1.asks([{ question: "Which log?", details: withDetails, follows: port }], underCart);
  await s1.asks([{ question: "Which flag?", follows: title }], { source: "story-9" });
  await session(server.url, "s2", "/work/till").asks([{ question: "Which host?" }]);
  await open(page, 1600);
  const min = await projectMin(page);
  await page.setViewportSize({ width: 2 * min + 32, height: 800 });

  await test.step("the briefing reads larger than a why, with its source in bold", async () => {
    const briefing = briefingOver(page, "Which port?");
    const why = await fontSize(thread(page, "Which port?").locator(".why"));

    expect(await fontSize(briefing), "the briefing's text").toBeGreaterThan(why);
    expect(await fontSize(briefing.locator(".md-heading")), "a small heading in it").toBeGreaterThan(why);
    await expect(briefing.locator('[data-part="source-name"]')).toHaveCSS("font-weight", "700");
  });

  await test.step("a thread stands indented under its briefing, also under a topic", async () => {
    for (const question of ["Which port?", "Which title?"]) {
      const over = await box(briefingOver(page, question));
      const under = await box(thread(page, question));
      expect(under.left, `${question} should be indented under its briefing`).toBeGreaterThanOrEqual(over.left + 16);
      near(under.right, over.right, `the right edge of ${question}`);
    }
  });

  await test.step("the indent", async () => {
    const heading = await box(topicHeading(page, "the cart"));
    const under = thread(page, "Which port?");
    const beside = await box(thread(page, "Which title?"));

    near(heading.left, (await box(briefingOver(page, "Which title?"))).left, "the left edge of the heading");
    expect((await box(under)).left, "the thread under the topic should be indented").toBeGreaterThanOrEqual(
      beside.left + 8,
    );
    near((await box(under)).right, beside.right, "the right edge of the thread under the topic");
  });

  await test.step("the buttons at the narrowest", async () => {
    await showHints(page);
    const port = thread(page, "Which port?");
    const field = await box(fields(port));
    expect((await box(useButton(port))).top, "Use should share the field's line").toBeLessThan(field.bottom);
    const actions = await port.locator(".actions").evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(actions.scroll, "the thread's buttons should not scroll sideways").toBe(actions.client);
    for (const question of ["Which port?", "Which title?", "Which log?", "Which flag?"]) {
      const of = thread(page, question);
      const field = await box(fields(of));
      for (const b of [await box(parkButton(of)), await box(useButton(of))]) {
        expect(b.top, `park and Use should share the field's line in ${question}`).toBeLessThan(field.bottom);
        expect(b.bottom, `park and Use should share the field's line in ${question}`).toBeGreaterThan(field.top);
      }
    }
  });

  await test.step("a follow-up's indent", async () => {
    // Under no topic, and under one, where it is indented twice.
    for (const [followUp, followed] of [
      ["Which flag?", "Which title?"],
      ["Which log?", "Which port?"],
    ]) {
      const under = await box(thread(page, followUp));
      const over = await box(thread(page, followed));
      expect(under.left, `${followUp} should be indented under ${followed}`).toBeGreaterThanOrEqual(over.left + 8);
      near(under.right, over.right, `the right edge of ${followUp}`);
    }

    const log = thread(page, "Which log?");
    await fields(log).focus();
    await page.keyboard.press("Escape");
    await expect(log.locator('.actions [data-part="hint"]'), "the d hint should show after Escape").toHaveCount(1);
    const field = await box(fields(log));
    expect((await box(useButton(log))).top, "Use should share the field's line").toBeLessThan(field.bottom);
    const actions = await log.locator(".actions").evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(actions.scroll, "the follow-up's buttons should not scroll sideways").toBe(actions.client);

    // While you type, the row's hints are at their widest.
    await fields(log).focus();
    await expect(log.locator('.actions [data-part="hint"]')).toHaveCount(2);
    const typing = await log.locator(".actions").evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    expect(typing.scroll, "the follow-up's buttons should not scroll sideways as you type").toBe(typing.client);
  });
});

test("a briefing's links and the line beside its threads stand clear of the ground", async ({ page }) => {
  const s1 = session(server.url, "s1", "/work/shop");
  const [port] = await s1.asks([{ question: "Which port?" }, { question: "Which title?" }], {
    source: "story-3",
    briefing: "Where it stands.\n\n## What waits\n\nSee [the docs](https://example.com/docs).\n\n> As agreed.\n\n---\n\n| Port | Use |\n| --- | --- |\n| 8080 | the shop |",
  });
  await s1.asks([{ question: "Which log?", follows: port }], { source: "story-9", briefing: "The log is next." });
  await openAtWidth(page, server.url, 1000);
  const over = briefingOver(page, "Which port?");
  const link = over.getByRole("link", { name: "the docs" });
  await expect(link).toBeVisible();

  await test.step("a link has the colour of the text around it, and its underline", async () => {
    for (const { scheme } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      const ink = await page.locator("body").evaluate((el) => getComputedStyle(el).color);
      await expect(link, `the link in ${scheme}`).toHaveCSS("color", ink);
      await expect(link, `the link in ${scheme}`).toHaveCSS("text-decoration-line", "underline");
    }
  });

  await test.step("a source's line repeated after a follow-up is quiet, and a whole briefing of one line is not", async () => {
    for (const { scheme, quiet } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      await expect(briefingOver(page, "Which title?"), `the repeated line in ${scheme}`).toHaveCSS("color", quiet);
      await expect(briefingOver(page, "Which log?"), `the briefing of one line in ${scheme}`).not.toHaveCSS("color", quiet);
    }
  });

  await test.step("an active briefing's links, headings and lines are in the colours of its ground", async () => {
    await page.keyboard.press("j");
    await expect(whileOn(over)).toHaveCount(1);
    for (const { scheme, muted } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      const ink = await over.evaluate((el) => getComputedStyle(el).color);
      await expect(link, `the link in ${scheme}`).toHaveCSS("color", ink);
      await expect(over.locator(".md-heading"), `the heading in ${scheme}`).toHaveCSS("color", ink);
      await expect(over.locator("blockquote"), `the quote's line in ${scheme}`).toHaveCSS("border-left-color", muted);
      for (const part of ["hr", "th >> nth=0", "td >> nth=0"])
        await expect(over.locator(part), `the line of ${part} in ${scheme}`).toHaveCSS("border-top-color", muted);
    }
  });

  await test.step("on a phone the line beside a thread is the page's quiet colour, not a follow-up's own", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    for (const { scheme, quiet } of schemes) {
      await page.emulateMedia({ colorScheme: scheme });
      for (const question of ["Which port?", "Which log?"])
        await expect(thread(page, question), `the line beside ${question} in ${scheme}`).toHaveCSS("border-left-color", quiet);
      await expect(
        page.locator('[data-part="source"]', { has: thread(page, "Which log?") }),
        `the follow-up's own line in ${scheme}`,
      ).not.toHaveCSS("border-left-color", quiet);
    }
  });
});

test("on a phone every project is the full width", async ({ page }) => {
  await twoProjects();
  await open(page, 600);

  const w = await pageWidth(page);
  const shop = await box(underProject(page, "/work/shop"));
  const till = await box(underProject(page, "/work/till"));

  near(width(shop), w, "the width of /work/shop");
  near(width(till), w, "the width of /work/till");
  expect(till.top, "/work/till should be at or below the bottom of /work/shop").toBeGreaterThanOrEqual(
    shop.bottom - 1,
  );

  await test.step("400", async () => {
    await page.setViewportSize({ width: 400, height: 800 });

    const w = await pageWidth(page);
    const shop = await box(underProject(page, "/work/shop"));
    const till = await box(underProject(page, "/work/till"));

    near(width(shop), w, "the width of /work/shop");
    near(width(till), w, "the width of /work/till");
    await expectNoSidewaysScroll(page);
  });
});

// A question long enough to wrap, and its ask.
const longQuestion = "Which port should the proxy listen on while the old one is still bound?";
const askLongQuestion = () =>
  session(server.url, "s1", "/work/shop").asks([
    { question: longQuestion, options: ["8080", "9090"], why: "Both are free; sh-12 holds the proxy." },
  ]);

test("a long path in a question does not push the page sideways", async ({
  browser,
}) => {
  const path =
    "/home/ba/workspace/docket/.claude/worktrees/feature-dk-5lb.43-phone-layout";
  const ask = (id: string, question: string) =>
    session(server.url, id, "/work/shop").asks(
      [{ question, options: ["yes", "no"], why: "It is still in use." }],
      { source: "story-2" },
    );
  const askOfPath = `Should ${path} be kept?`;
  await askLongQuestion();
  await ask("s2", askOfPath);
  const { page, context } = await openOnPhone(browser, server.url);
  await expect(thread(page, longQuestion)).toContainText(longQuestion);

  await expect(thread(page, askOfPath)).toContainText(path);

  await expectNoSidewaysScroll(page);

  await test.step("a long URL", async () => {
    const url = "https://example.com/" + "a".repeat(100);
    const askOfUrl = `Should ${url} be kept?`;

    await ask("s3", askOfUrl);

    await expect(thread(page, askOfUrl)).toContainText(url);
    await expectNoSidewaysScroll(page);
  });

  await context.close();
});

test("park and Use are below the field at 600", async ({ page }) => {
  await askLongQuestion();
  await openAtWidth(page, server.url, 600);
  const asked = thread(page, longQuestion);
  await expect(asked).toContainText(longQuestion);
  const field = fields(asked);
  const park = parkButton(asked);
  const use = useButton(asked);

  await field.focus();

  await expect(field).toBeFocused();
  const f = await box(field);
  for (const b of [await box(park), await box(use)]) {
    expect(b.top, "park and Use should be below the field").toBeGreaterThanOrEqual(
      f.bottom - 0.5,
    );
  }

  await test.step("601", async () => {
    await page.setViewportSize({ width: 601, height: 800 });

    const f = await box(field);
    for (const b of [await box(park), await box(use)]) {
      expect(b.top, "park and Use should share the field's line").toBeLessThan(
        f.bottom,
      );
      expect(b.bottom, "park and Use should share the field's line").toBeGreaterThan(
        f.top,
      );
    }
  });
});
