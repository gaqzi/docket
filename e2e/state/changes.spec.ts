// Browser tests of changes on a patchy connection. The first is a pick and then
// a Send whose replies are lost: it alone proves that the page's failed request,
// its wait and its resend reach the real server, which applies the pick and the
// send once, that the card's mark and the sync line go when the resend lands,
// and that the send button's spinner is drawn while it sends. The second is a
// reload while a pick cannot be sent: it alone proves that the page keeps the
// pick in the browser's storage, shows and sends it after the reload, and takes
// it out of storage once it lands. It ends with no connection at all: only a
// browser shows that the sync line then covers nothing the owner reads or
// presses, and that a card the owner is moved to, by mouse or by key, has its
// controls clear of the line.
//
// The waits, the line's and the button's texts, refusals, Undo, the order of
// queued changes, what is written to storage and what a page does with what it
// finds there are elm-test (web/tests); a resend's reply, two tabs sending one
// stored change and the board's "undo" are go tests (internal/server).

import { test, expect, Locator, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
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
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
        },
        {
          question: "Which title?",
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
});

const inLog = (action: string) =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === action)
    .map((line) => line.data);

// The card of each card.answered line in the server's log.
const answeredInLog = () => inLog("card.answered").map((data) => data.card);

test("a pick whose reply is lost is marked, sent again and applied once", async ({
  page,
}) => {
  let attempts = 0;
  let release = () => {};
  const released = new Promise<void>((done) => (release = done));
  await page.context().route("**/api/cards/c1/answer", async (route) => {
    attempts += 1;
    if (attempts === 1) {
      await route.fetch();
      await route.abort();
      return;
    }
    // Held so that the mark and the line can be read before the pick lands.
    await released;
    await route.continue();
  });
  await page.goto(`${server.url}/`);
  const card = page.locator("#card-c1");
  const unsent = card.locator('[data-part="unsent"]');
  const sync = page.locator('[data-piece="sync"]');

  await card.getByRole("button", { name: "8080 (suggested)" }).click();

  await expect(unsent).toHaveText("Not sent yet");
  await expect.poll(() => attempts, { message: "the pick should be sent again" }).toBe(2);
  await expect(card).toHaveAttribute("data-state", "answered, picked");
  await expect(unsent).toHaveText("Not sent yet");
  await expect(sync).toHaveText("Sending 1 change…");

  release();

  await expect(unsent).toHaveCount(0);
  await expect(sync).toHaveCount(0);
  await expect(card).toHaveAttribute("data-state", "answered, picked");
  expect(answeredInLog(), "one card.answered line for c1").toEqual(["c1"]);

  await test.step("a send whose reply is lost shows sending, then sent", async () => {
    let sends = 0;
    let look = () => {};
    const looked = new Promise<void>((done) => (look = done));
    let deliver = () => {};
    const delivered = new Promise<void>((done) => (deliver = done));
    await page.context().route("**/api/sessions/s1/send", async (route) => {
      sends += 1;
      if (sends === 1) {
        // Held so that the server has not taken it while the card is read.
        await looked;
        await route.fetch();
        await route.abort();
        return;
      }
      await delivered;
      await route.continue();
    });
    const send = page.locator('[data-piece="send"]');
    const button = send.getByRole("button");

    await button.click();

    await expect(send).toHaveAttribute("data-state", "sending");
    await expect(button).toBeDisabled();
    await expect(button).toContainText("Sending 1 answer…");
    await expect(send.locator(".spinner")).toBeVisible();
    await expect(unsent).toHaveText("Sending");

    look();
    await expect.poll(() => sends, { message: "the send should be sent again" }).toBe(2);
    await expect(button).toContainText("Sending 1 answer…");

    deliver();

    await expect(card).toHaveCount(0);
    await expect(sync).toHaveCount(0);
    await expect(button).toContainText("Send 0 answers");
    expect(
      inLog("session.sent").map((data) => data.session),
      "one session.sent line for s1",
    ).toEqual(["s1"]);
  });
});

// The names of the elements the sync line's box intersects, of those given: a
// heading or summary by the box of its text, a button by its own.
const coveredByLine = (page: Page, targets: Record<string, Locator>) =>
  Promise.all(
    Object.entries(targets).map(async ([name, target]) => {
      const covered = await target.evaluate((element) => {
        const range = document.createRange();
        range.selectNodeContents(element);
        const own = element.tagName === "BUTTON" ? element : range;
        const targetBox = own.getBoundingClientRect();
        const lineBox = document.querySelector('[data-piece="sync"]')!.getBoundingClientRect();
        return (
          targetBox.left < lineBox.right &&
          lineBox.left < targetBox.right &&
          targetBox.top < lineBox.bottom &&
          lineBox.top < targetBox.bottom
        );
      });
      return covered ? [name] : [];
    }),
  ).then((names) => names.flat());

// The card's options, park, answer field and Use: how many there are, and those
// a click at their centre would not hit.
const controlsHit = (card: Locator) =>
  card.evaluate((element) => {
    const controls = Array.from(
      element.querySelectorAll<HTMLElement>(".options button, .actions button, .actions textarea"),
    );
    const notHit = controls.filter((control) => {
      const box = control.getBoundingClientRect();
      const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return !control.contains(hit);
    });
    return {
      controls: controls.length,
      notHit: notHit.map((control) => control.textContent?.trim() || control.tagName.toLowerCase()),
    };
  });

// Long enough for the page to draw and to make the scroll a move asks for.
const frames = (page: Page) =>
  page.evaluate(async () => {
    for (let i = 0; i < 10; i++) await new Promise(requestAnimationFrame);
  });

// Resolves once the page's scroll position has held for 10 frames, which a
// glide under way does not.
const rest = (page: Page) =>
  page.evaluate(
    () =>
      new Promise<void>((done) => {
        let last = window.scrollY;
        let held = 0;
        const next = () => {
          held = window.scrollY === last ? held + 1 : 0;
          last = window.scrollY;
          if (held === 10) done();
          else requestAnimationFrame(next);
        };
        requestAnimationFrame(next);
      }),
  );

// The changes the page keeps in its storage for after a reload.
const unsentIn = (page: Page) =>
  page.evaluate(() =>
    JSON.parse(localStorage.getItem("docket.unsent") ?? "[]"),
  );

test("a pick that cannot be sent is kept across a reload and lands once", { tag: "@long" }, async ({
  page,
  request,
}) => {
  let failing = true;
  await page.context().route("**/api/cards/c1/answer", (route) =>
    failing ? route.abort() : route.continue(),
  );
  await page.goto(`${server.url}/`);
  const card = page.locator("#card-c1");
  const unsent = card.locator('[data-part="unsent"]');
  await card.getByRole("button", { name: "8080 (suggested)" }).click();
  await expect(unsent).toHaveText("Not sent yet");
  // The mark is drawn before the pick is stored.
  await expect
    .poll(async () => (await unsentIn(page)).map((change: { card: string }) => change.card), {
      message: "the pick should be stored before the reload",
    })
    .toEqual(["c1"]);

  await page.reload();

  await expect(card).toHaveAttribute("data-state", "answered, picked");
  await expect(unsent).toHaveText("Not sent yet");
  expect(await unsentIn(page), "the pick is still stored").toHaveLength(1);
  expect(answeredInLog(), "nothing has reached the server").toEqual([]);

  failing = false;

  // The wait before the next attempt may have grown to several seconds.
  await expect(unsent).toHaveCount(0, { timeout: 15_000 });
  await expect(card).toHaveAttribute("data-state", "answered, picked");
  expect(answeredInLog(), "one card.answered line for c1").toEqual(["c1"]);
  await expect
    .poll(() => unsentIn(page), { message: "the pick should leave storage" })
    .toEqual([]);

  await test.step("the longest sync line covers no heading, summary or button", async () => {
    const ask = { options: ["yes", "no"], recommendation: "yes", why: "It is the simplest." };
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s2",
        project: "/work/shop",
        source: "story-2",
        kind: "story",
        briefing: "the step after",
        asks: ["Which name?", "Which colour?", "Which size?"].map((question) => ({ question, ...ask })),
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
    await expect(page.locator("#card-c5")).toBeVisible();
    // c6 to c23: the stack the next step answers down.
    const long = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s3",
        project: "/work/shop",
        source: "story-3",
        kind: "story",
        briefing: "the long stack",
        asks: Array.from({ length: 18 }, (_, i) => ({ question: `Which one, ${i + 1}?`, ...ask })),
      },
    });
    expect(long.status(), "POST /api/asks should succeed").toBe(200);
    await expect(page.locator("#card-c23")).toBeVisible();
    await page.context().route("**/api/**", (route) => route.abort());
    await page.locator("#card-c2").getByRole("button", { name: "yes (suggested)" }).click();
    const sync = page.locator('[data-piece="sync"]');
    await expect(sync).toContainText("waits to send");
    await expect(sync).toContainText("the board may be out of date", { timeout: 10_000 });

    for (const viewport of [
      { width: 390, height: 844 },
      { width: 1280, height: 720 },
    ]) {
      await page.setViewportSize(viewport);
      await page.evaluate(() => window.scrollTo(0, 0));

      expect
        .soft(
          await coveredByLine(page, {
            heading: page.locator('[data-piece="bar"] h1'),
            summary: page.locator('[data-piece="masthead"] [data-part="summary"]'),
            "Report button": page.locator("#report-button"),
          }),
          `covered at the top of the page, ${viewport.width} px wide`,
        )
        .toEqual([]);

      await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));

      expect(
        await page.evaluate(() => window.scrollY),
        `the page should scroll, ${viewport.width} px wide`,
      ).toBeGreaterThan(0);
      expect
        .soft(
          await coveredByLine(page, {
            "last Send button": page.locator('[data-piece="send"] button').last(),
          }),
          `covered at the end of the page, ${viewport.width} px wide`,
        )
        .toEqual([]);
    }
  });

  await test.step("a card the owner is moved to has its options, park, field and Use clear of the line", async () => {
    const card = (n: number) => page.locator(`#card-c${n}`);
    const yes = (n: number) => card(n).getByRole("button", { name: "yes (suggested)" });
    const moved: ({ at: string } & Awaited<ReturnType<typeof controlsHit>>)[] = [];
    const lookAt = async (n: number, at: string) => {
      await expect(card(n)).toHaveAttribute("data-place", "focused");
      await frames(page);
      await rest(page);
      moved.push({ at: `c${n}, ${at}`, ...(await controlsHit(card(n))) });
    };
    await yes(6).click();
    await expect(card(7)).toHaveAttribute("data-place", "focused");

    for (const { width, height, first } of [
      { width: 390, height: 844, first: 7 },
      { width: 1280, height: 720, first: 15 },
    ]) {
      await page.setViewportSize({ width, height });
      for (let n = first; n < first + 4; n++) {
        await yes(n).click();
        await lookAt(n + 1, `down by mouse, ${width} px wide`);
      }
      for (let n = first + 4; n < first + 8; n++) {
        await page.keyboard.press("a");
        await lookAt(n + 1, `down by key, ${width} px wide`);
      }
      expect(
        await page.evaluate(() => window.scrollY),
        `the page should have scrolled, ${width} px wide`,
      ).toBeGreaterThan(0);

      // The card above ends near the window's bottom, so moving up to it, which
      // draws its controls, has to scroll.
      const above = first + 7;
      await card(above).evaluate((element) =>
        window.scrollBy(0, element.getBoundingClientRect().bottom - (window.innerHeight - 10)),
      );
      await page.keyboard.press("k");
      await lookAt(above, `up by key, ${width} px wide`);
    }

    expect(
      moved.filter(({ controls, notHit }) => controls !== 5 || notHit.length > 0),
      "cards with a control a click at its centre would not hit",
    ).toEqual([]);
  });
});
