// Browser test of the thread the owner is typing in being withdrawn: only a
// browser shows that the letters typed on do nothing while the dialog is open,
// that nothing behind it can be reached with Tab, that Enter and Space do not
// press its OK button, that the typed text can be selected, and that Esc and a
// tap on OK close it. When the dialog opens, its other wording, the empty
// field, the first 500 ms in which Esc is ignored and what a report keeps of it
// are tested in web/tests/Threads/LostThreadTest.elm.

import { test, expect, APIRequestContext, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;

test.beforeEach(async () => {
  server = await startServer();
});

test.afterEach(() => {
  server.stop();
});

async function post(request: APIRequestContext, ...questions: string[]) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "deploy",
      kind: "story",
      briefing: "the next step",
      asks: questions.map((question) => ({
        question,
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      })),
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

async function withdraw(request: APIRequestContext, card: string) {
  const withdrawn = await request.post(`${server.url}/api/sessions/s1/withdraw`, { data: { cards: [card] } });
  expect(withdrawn.status(), `withdrawing ${card} should succeed`).toBe(200);
}

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const dialog = (page: Page) => page.getByRole("alertdialog");
const focusedCards = (page: Page) => page.locator('[data-piece="card"][data-place="focused"], [data-piece="card"][data-place="typing"]');

async function typeIn(page: Page, id: string, words: string) {
  await card(page, id).locator("textarea").click();
  await page.keyboard.type(words);
  await expect(card(page, id).locator("textarea")).toHaveValue(words);
}

test("a dialog stops everything when the thread being typed in is withdrawn", async ({ page, request }) => {
  await post(request, "Which host?", "Which port?", "Which branch?");
  await page.goto(`${server.url}/`);
  await typeIn(page, "c1", "the old host");

  await withdraw(request, "c1");

  await expect(dialog(page)).toContainText("This thread was withdrawn while you were typing");
  await expect(dialog(page)).toContainText("Which host?");
  await expect(dialog(page)).toContainText("the old host");

  await test.step("the typed text can be selected", async () => {
    const box = (await dialog(page).locator('[data-part="typed"]').boundingBox())!;
    await page.mouse.click(box.x + 20, box.y + box.height / 2, { clickCount: 3 });
    expect((await page.evaluate(() => getSelection()!.toString())).trim()).toBe("the old host");
  });

  await test.step("keys do nothing while it is open", async () => {
    for (const key of ["j", "a", "?", "Tab", "Enter", "Space", "Tab", "Enter", "Space"]) await page.keyboard.press(key);

    await expect(dialog(page)).toBeVisible();
    await expect(focusedCards(page)).toHaveCount(0);
    await expect(card(page, "c2")).toHaveAttribute("data-state", "open");
    await expect(page.locator('[data-piece="key-list"]')).toHaveCount(0);
    await expect(page.locator("#report-box")).toHaveCount(0);
  });

  await test.step("Esc closes it and j focuses a card again", async () => {
    // Esc is ignored for the dialog's first 500 ms.
    await expect(async () => {
      await page.keyboard.press("Escape");
      await expect(dialog(page)).toHaveCount(0, { timeout: 100 });
    }).toPass({ timeout: 5000 });

    await page.keyboard.press("j");
    await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  });

  await test.step("a tap on OK closes it and j focuses a card again", async () => {
    await typeIn(page, "c2", "8080");
    await withdraw(request, "c2");
    await expect(dialog(page)).toContainText("Which port?");

    await dialog(page).getByRole("button", { name: "OK" }).click();

    await expect(dialog(page)).toHaveCount(0);
    await page.keyboard.press("j");
    await expect(card(page, "c3")).toHaveAttribute("data-place", "focused");
  });
});
