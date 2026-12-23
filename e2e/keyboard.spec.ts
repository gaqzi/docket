// Browser tests of the keys through a real page. Only a browser shows that a
// keydown moves the focus between cards, that the card moved to is scrolled
// into view, that a key typed in a card's field stays text there, and that the
// field's real focus and blur lock the card in as typing and end it.
// Which card j and k give for a model (the ends of a stack, parked, sent and
// answered cards, nothing focused) and the keys ignored in fields or with a
// modifier are tested in web/tests/KeyboardTest.elm and, for ?,
// web/tests/ReporterTest.elm. Which message the field's focus and blur send
// and the place each model gives a card are tested in web/tests/MainTest.elm.
// The two outline steps alone prove that a focused card's and a typing card's
// outline shows below it, above the next card.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";
import { outlineBelow } from "./outline";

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

test("j moves to the next card, k back", async ({ page }) => {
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
