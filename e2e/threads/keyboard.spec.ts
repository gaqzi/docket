// Browser tests of the keys through a real page. Only a browser shows that a
// keydown moves the focus between cards, that the card moved to is scrolled
// into view, that a key typed in a card's field stays text there, and that the
// field's real focus and blur lock the card in as typing and end it.
// Which card j and k give for a model (the ends of a stack, parked, sent and
// answered cards, nothing focused) and the keys ignored in fields or with a
// modifier are tested in web/tests/Page/KeyboardTest.elm and, for ?,
// web/tests/Reports/ReporterTest.elm. Which message the field's focus and blur
// send and the place each model gives a card are tested in
// web/tests/Threads/FocusTest.elm. The two outline steps alone prove that a
// focused card's and a typing card's outline shows below it, above the next
// card. The steps on the bar alone prove that it stays at the window's top over
// the threads while the stacks line scrolls away, and that a thread moved to by
// j or k, or a field moved to by Shift+Tab, is left clear of it, by k also at
// 800 px, where the bar is taller. What the bar holds on each tab is tested in
// web/tests.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { outlineBelow } from "../helpers/outline";
import { bar, barBottom } from "../helpers/bar";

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
      asks: ["Which port?", "Which title?", "Keep the flag?"].map((question) => ({
        question,
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      })),
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

async function open(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Keep the flag?");
}

test("j moves to the next card, k back", async ({ page, request }) => {
  await open(page);
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await test.step("a focused card's outline shows below it above the next card", async () => {
    const { seen, want } = await outlineBelow(page, "c1", 2);
    expect(seen, "both rows under c1 should be its outline, not c2's ground").toEqual([want, want]);
  });

  await page.keyboard.press("j");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "none");

  await page.keyboard.press("k");

  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await test.step("the card j moves to is scrolled into view", async () => {
    await page.setViewportSize({ width: 1000, height: 300 });
    await expect(place(page, "c3")).not.toBeInViewport();

    await page.keyboard.press("j");
    await page.keyboard.press("j");

    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect(place(page, "c3")).toBeInViewport();
  });

  // Nine threads for the steps on the bar. c9 is taller than the window.
  const more = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-2",
      kind: "story",
      briefing: "the step after",
      asks: Array.from({ length: 6 }, (_, i) => ({
        question: `Which one, ${i + 4}?`,
        options: ["yes", "no"],
        recommendation: "yes",
        why: i === 5 ? "MMMMMMM ".repeat(500) : "It is the simplest.",
      })),
    },
  });
  expect(more.status(), "POST /api/asks should succeed").toBe(200);
  await expect(place(page, "c9")).toContainText("Which one, 9?");
  await page.setViewportSize({ width: 1000, height: 600 });

  const rect = (selector: string) =>
    page.locator(selector).evaluate((el) => {
      const r = el.getBoundingClientRect();
      return { top: r.top, bottom: r.bottom, height: r.height };
    });

  await test.step("the bar stays at the window's top while the threads scroll, over them, and the stacks line leaves the view", async () => {
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));

    await expect(bar(page)).toBeVisible();
    expect((await rect('[data-piece="bar"]')).top, "the bar's top").toBe(0);
    await expect(bar(page).locator('[data-piece="tabs"] a')).toHaveText([
      "Threads (9)",
      "Work",
      "Backlog (0 ready)",
      "Feed",
    ]);
    await expect(bar(page).locator("#report-button")).toBeInViewport();
    await expect(page.locator('[data-part="summary"]')).not.toBeInViewport();
    await expect(bar(page), "the bar's ground is solid").toHaveCSS("background-color", /^rgb\(/);
    const through = await bar(page).evaluate((el) => {
      const r = el.getBoundingClientRect();
      return [2, r.width / 2, r.width - 2].filter(
        (x) => !el.contains(document.elementFromPoint(x, r.top + r.height / 2)),
      );
    });
    expect(through, "where a thread lies over the bar").toEqual([]);
  });

  await test.step("a focused thread taller than the space left has its top at the bar's bottom", async () => {
    for (let n = 4; n <= 9; n++) await page.keyboard.press("j");

    await expect(place(page, "c9")).toHaveAttribute("data-place", "focused");
    const bottom = await barBottom(page);
    expect((await rect("#card-c9")).height, "c9 should not fit under the bar").toBeGreaterThan(600 - bottom);
    await expect
      .poll(async () => Math.abs((await rect("#card-c9")).top - bottom), {
        message: "c9's top should be at the bar's bottom",
      })
      .toBeLessThanOrEqual(1);
  });

  // With `from` focused and at the window's top, k moves to `to` above it.
  const kClearsBar = async (from: string, to: string) => {
    await page.locator(`#card-${from}`).evaluate((el) => window.scrollBy(0, Math.ceil(el.getBoundingClientRect().top)));
    expect((await rect(`#card-${to}`)).bottom, `${to} should be above the window`).toBeLessThanOrEqual(0);

    await page.keyboard.press("k");

    await expect(place(page, to)).toHaveAttribute("data-place", "focused");
    const bottom = await barBottom(page);
    await expect
      .poll(async () => (await rect(`#card-${to}`)).top, { message: `${to}'s top should clear the bar` })
      .toBeGreaterThanOrEqual(bottom - 0.5);
    await expect(place(page, to)).toBeInViewport({ ratio: 1 });
  };

  await test.step("k to a thread above the window puts it at or below the bar's bottom", () => kClearsBar("c9", "c8"));

  await test.step("at 800 px, k clears the taller bar", async () => {
    const wide = await barBottom(page);
    await page.setViewportSize({ width: 800, height: 600 });
    expect(await barBottom(page), "the bar should be taller than at 1000 px").toBeGreaterThan(wide);

    await kClearsBar("c8", "c7");

    await page.setViewportSize({ width: 1000, height: 600 });
  });

  await test.step("Shift+Tab to a field out of view leaves it clear of the bar", async () => {
    const field = page.locator("#card-c4 textarea");
    for (const from of ["above the window", "behind the bar"]) {
      await test.step(from, async () => {
        const bottom = await barBottom(page);
        // Focus the control after the field, then put the field out of view.
        await field.evaluate((el, from) => {
          const all = Array.from(
            document.querySelectorAll<HTMLElement>("a[href], button:not([disabled]), textarea, input, summary"),
          );
          all[all.indexOf(el as HTMLElement) + 1].focus({ preventScroll: true });
          const r = el.getBoundingClientRect();
          window.scrollBy(0, from === "behind the bar" ? r.top - 2 : r.bottom + 20);
        }, from);
        const hidden = await rect("#card-c4 textarea");
        expect(hidden.top, "the field should start under the bar or higher").toBeLessThan(bottom);

        await page.keyboard.press("Shift+Tab");

        await expect(field).toBeFocused();
        await expect
          .poll(async () => (await rect("#card-c4 textarea")).top, {
            message: "the field's top should clear the bar",
          })
          .toBeGreaterThanOrEqual(bottom - 0.5);
      });
    }
  });
});

test("keys typed in a card's field are text", async ({ page, request }) => {
  const requests: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && /\/(send|undo)$/.test(r.url())) requests.push(r.url());
  });
  await open(page);
  // With c1 answered, u would undo it and S would send it, and from c2 both
  // j and k have a card to move to.
  await page.keyboard.press("j");
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("t");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "typing");
  // c1's unsent line moves c2 up as it leaves, so read the outline after it.
  await expect(place(page, "c1").locator("[data-part=unsent]")).toHaveCount(0);
  await test.step("a typing card's outline shows below it above the next card", async () => {
    const { seen, want } = await outlineBelow(page, "c2", 1);
    expect(seen, "the row under c2 should be its outline, not c3's ground").toEqual([want]);
  });
  const field = place(page, "c2").getByRole("textbox");

  const typed = async (keys: string, value: string) => {
    await page.keyboard.type(keys);
    await expect(field).toHaveValue(value);
    await expect(place(page, "c2")).toHaveAttribute("data-place", "typing");
  };

  await test.step("j", () => typed("jk", "jk"));
  await test.step("S", () => typed("S", "jkS"));
  await test.step("u", () => typed("u", "jkSu"));
  await test.step("?", async () => {
    await typed("?", "jkSu?");
    await expect(page.locator('[data-piece="key-list"]')).toHaveCount(0);
  });

  // Enter answers c2, which comes after any request a typed key would have sent.
  await page.keyboard.press("Enter");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, typed");
  expect(requests, "no send and no undo should reach the server").toEqual([]);
  const claimed = await request.post(`${server.url}/api/sessions/s1/claim`);
  expect(claimed.status(), "s1 should have nothing sent").toBe(204);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");

  await test.step("typing locks the card in and leaving the field ends typing", async () => {
    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");

    await place(page, "c3").getByRole("textbox").focus();

    await expect(place(page, "c3")).toHaveAttribute("data-place", "typing");
    await expect(place(page, "c3").locator("[data-part=tag]", { hasText: "Typing" })).toHaveText("Typing");

    await place(page, "c3").getByRole("button", { name: "no", exact: true }).focus();

    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect(place(page, "c3").locator("[data-part=tag]", { hasText: "Typing" })).toHaveCount(0);
  });
});
