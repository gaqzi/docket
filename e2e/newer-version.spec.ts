// Browser test of the offer to reload a page when docket restarts with other
// page files. It alone proves that an open page learns of the newer build from
// the real server, offers the reload without making it and without redrawing or
// blurring the field the owner types in, holds the offer in a bar along the
// window's bottom edge with Reload off every Send button, the connection line
// above the bar and the page's end above the line, both below the bar fixed at
// the top, moves the owner to a card clear of that bar and the line, and that pressing Reload loads the new page files and keeps
// a pick that could not be sent.

import { test, expect, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { Server, startServer } from "./server";
import { barBottom } from "./bar";

const root = resolve(__dirname, "..");
const offer = "A newer version is ready. Reload (text you have typed but not sent is lost)";

let dir: string;
let server: Server | undefined;

test.beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "docket-newer-"));
});

test.afterEach(() => {
  server?.stop();
  rmSync(dir, { recursive: true, force: true });
});

// A docket binary that differs from global-setup's only in its style.css, which
// has one more rule. The overlay swaps the file that go:embed reads.
function buildRestyled(): string {
  const original = join(root, "web", "style.css");
  const style = join(dir, "style.css");
  writeFileSync(style, `${readFileSync(original, "utf8")}\nh1 { letter-spacing: 7px !important; }\n`);
  const overlay = join(dir, "overlay.json");
  writeFileSync(overlay, JSON.stringify({ Replace: { [original]: style } }));
  const binary = join(dir, "docket");
  execFileSync("go", ["build", "-overlay", overlay, "-o", binary, "./cmd/docket"], { cwd: root });
  return binary;
}

// Long enough for the page to draw and to make the scroll a move asks for.
const frames = (page: Page) =>
  page.evaluate(async () => {
    for (let i = 0; i < 10; i++) await new Promise(requestAnimationFrame);
  });

// The bar lies over the window's whole width at its bottom edge, wherever the
// page is scrolled to.
async function expectBarOnBottomEdge(page: Page, width: number, height: number) {
  const box = (await page.locator('[data-piece="reload"]').boundingBox())!;
  expect(
    { left: Math.round(box.x), right: Math.round(box.x + box.width), bottom: Math.round(box.y + box.height) },
    `the bar should span a ${width}px window at its bottom edge`,
  ).toEqual({ left: 0, right: width, bottom: height });
}

// At the top of the page and at its end, at this window size.
async function expectBarClearOfThePage(page: Page, width: number, height: number) {
  await page.setViewportSize({ width, height });
  await page.evaluate(() => window.scrollTo(0, 0));
  await frames(page);
  await expectBarOnBottomEdge(page, width, height);
  const bar = page.locator('[data-piece="reload"]');
  const sends = page.locator('[data-piece="send"] button');
  await expect(sends).toHaveCount(2);
  const reload = (await bar.getByRole("button", { name: "Reload", exact: true }).boundingBox())!;
  const sendBoxes = await Promise.all((await sends.all()).map(async (send) => (await send.boundingBox())!));
  expect(
    sendBoxes.filter((send) => send.x < reload.x + reload.width && reload.x < send.x + send.width),
    `Reload, at x ${reload.x} to ${reload.x + reload.width}, should share no horizontal span with a Send button`,
  ).toEqual([]);
  const line = (await page.locator(".sync-line").boundingBox())!;
  await expect(
    page.locator(".sync-line").getByRole("button", { name: "Reload", exact: true }),
  ).toBeVisible();
  const under = await barBottom(page);
  expect(line.y, "the connection line should be below the top bar").toBeGreaterThanOrEqual(under);
  expect((await bar.boundingBox())!.y, "the reload bar should be below the top bar").toBeGreaterThanOrEqual(under);
  expect(line.y + line.height, "the connection line should sit above the bar").toBeLessThanOrEqual(
    (await bar.boundingBox())!.y,
  );

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await frames(page);
  expect(await page.evaluate(() => window.scrollY), "the page should have scrolled").toBeGreaterThan(0);
  await expectBarOnBottomEdge(page, width, height);
  const lowest = await page
    .locator('.card, [data-piece="send"] button')
    .evaluateAll((all) => Math.max(...all.map((el) => el.getBoundingClientRect().bottom)));
  expect(lowest, "at the page's end every card and Send button should be above the connection line").toBeLessThanOrEqual(
    (await page.locator(".sync-line").boundingBox())!.y,
  );
}

test("an open page offers to reload a newer build, and pressing it keeps the unsent pick", async ({
  page,
  request,
}) => {
  const restyled = buildRestyled();
  const log = join(dir, "log.jsonl");
  server = await startServer([], log);
  const { url } = server;
  const posted = await request.post(`${url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      // c2 to c4 make the page long enough for a move to scroll it.
      asks: ["Which port?", "Which host?", "Which path?", "Which mode?"].map((question) => ({
        question,
        options: ["8080", "9090"],
        recommendation: "8080",
        why: "It is the simplest.",
      })),
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  // A second project, whose lane stands beside the first on a wide window.
  const beside = await request.post(`${url}/api/asks`, {
    data: {
      session: "s2",
      project: "/work/other",
      source: "story-2",
      kind: "story",
      briefing: "the next step",
      asks: [{ question: "Which user?", options: ["8080", "9090"], recommendation: "8080", why: "It is the simplest." }],
    },
  });
  expect(beside.status(), "POST /api/asks for a second project should succeed").toBe(200);
  // The pick cannot be sent, so only the page holds it.
  await page.route("**/api/cards/c1/answer", (route) => route.abort());
  await page.goto(`${url}/`);
  const card = page.locator("#card-c1");
  const unsent = card.locator('[data-part="unsent"]');
  const heading = page.locator('[data-piece="bar"] h1');
  const bar = page.locator('[data-piece="reload"]');
  const reload = bar.getByRole("button", { name: "Reload", exact: true });
  await card.getByRole("button", { name: "8080 (suggested)" }).click();
  await expect(unsent).toHaveText("Not sent yet");
  // The mark is drawn before the pick is stored.
  await expect
    .poll(() => page.evaluate(() => localStorage.getItem("docket.unsent")), {
      message: "the pick should be stored before the restart",
    })
    .toContain('"c1"');
  await expect(heading).not.toHaveCSS("letter-spacing", "7px");
  // Gone after any load of the page.
  await page.evaluate(() => Object.assign(window, { sameLoad: true }));
  const sameLoad = () => page.evaluate(() => "sameLoad" in window);
  // The owner is typing in another card, the cursor before the last character.
  const field = page.locator("#answer-c2");
  await field.click();
  await page.keyboard.type("8081");
  await page.keyboard.press("ArrowLeft");
  // Holds the element itself, to tell it from a redrawn one, and counts blurs,
  // which a later refocus would hide.
  const typedIn = await field.evaluateHandle((el: HTMLTextAreaElement) => {
    const held = { el, blurs: 0 };
    el.addEventListener("blur", () => held.blurs++);
    return held;
  });

  await test.step("a newer build is offered, not loaded, and the typed-in field is left alone", async () => {
    server.stop();
    await expect
      .poll(
        () =>
          fetch(`${url}/app.js`).then(
            () => "up",
            () => "down",
          ),
        { message: "the first server should free its port" },
      )
      .toBe("down");
    server = await startServer(["-port", new URL(url).port], log, {}, undefined, restyled);
    expect(await (await request.get(`${url}/style.css`)).text(), "the overlay should reach go:embed").toContain(
      "letter-spacing: 7px",
    );

    await expect(bar).toHaveText(offer, { useInnerText: true });
    await expect(bar.getByRole("button")).toHaveText(["Reload"]);
    expect(await sameLoad(), "nothing reloads by itself").toBe(true);
    await expect(heading).not.toHaveCSS("letter-spacing", "7px");

    await frames(page);
    expect(
      await typedIn.evaluate(({ el, blurs }) => ({
        sameElement: document.getElementById("answer-c2") === el,
        focused: document.activeElement === el,
        blurs,
        value: el.value,
        cursor: [el.selectionStart, el.selectionEnd],
      })),
      "the offer should leave the field the owner types in as it was",
    ).toEqual({ sameElement: true, focused: true, blurs: 0, value: "8081", cursor: [3, 3] });
  });

  await test.step("on a wide window with two projects the bar holds the bottom edge, clear of Send", async () => {
    await expectBarClearOfThePage(page, 1280, 600);
  });

  await test.step("on a phone the bar holds the bottom edge, clear of Send", async () => {
    await expectBarClearOfThePage(page, 390, 600);
  });

  await test.step("the card moved to by key ends above the connection line", async () => {
    // Still a phone, with the card the key moves to below the fold.
    await page.evaluate(() => window.scrollTo(0, 0));
    const next = page.locator("#card-c3");
    const bottomOfNext = async () => {
      const box = (await next.boundingBox())!;
      return box.y + box.height;
    };
    const lineTop = async () => (await page.locator(".sync-line").boundingBox())!.y;
    expect(await bottomOfNext(), "the move should have to scroll").toBeGreaterThan(600);

    // Out of the field, which would take the key as text.
    await page.keyboard.press("Escape");
    await expect(field).not.toBeFocused();

    await page.keyboard.press("j");

    await expect(next).toHaveAttribute("data-place", "focused");
    await frames(page);
    expect(await bottomOfNext(), "the card moved to by key should end above the connection line").toBeLessThanOrEqual(
      await lineTop(),
    );
    expect((await next.boundingBox())!.y, "it should start below the top bar").toBeGreaterThanOrEqual(
      await barBottom(page),
    );
  });

  await test.step("pressing Reload loads the new page files and keeps the unsent pick", async () => {
    await reload.click();

    await expect(heading).toHaveCSS("letter-spacing", "7px");
    expect(await sameLoad(), "the page should have loaded anew").toBe(false);
    await expect(card).toHaveAttribute("data-state", "answered, picked");
    await expect(unsent).toHaveText("Not sent yet");
    await expect(bar).toHaveCount(0);
  });
});
