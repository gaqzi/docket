// Browser tests of the letters a to g picking a card's first seven options
// and of Shift with a letter showing details, on a card with eight options.
// Which message each key gives, the keys ignored in fields and the Shift
// cases that do nothing are Elm unit tests of cardKeyDecoder; these are the
// paths through a real page, the d row of the picking outline and the
// Shift D scenario of the story, with the eighth option picked by a click.

import { test, expect, Page } from "@playwright/test";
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
          options: [
            "8080",
            "9090",
            "7070",
            "6060",
            "5050",
            "4040",
            "3030",
            "2020",
          ],
          recommendation: "8080",
          why: "It is the simplest.",
          details: [
            { title: "Why 9090", body: "It is free.", option: "9090" },
            { title: "Why 6060", body: "It is round.", option: "6060" },
          ],
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page) => page.locator("#card-c1");
const option = (page: Page, name: string) =>
  card(page).getByRole("button", { name, exact: true });
const box = (page: Page) => card(page).locator("#option-details-c1");
const body = (page: Page, text: string) =>
  card(page).getByText(text, { exact: true });

async function focusCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page)).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page)).toHaveAttribute("data-place", "focused");
}

test("d picks the fourth option", async ({ page }) => {
  await focusCard(page);

  await page.keyboard.press("d");

  await expect(card(page)).toHaveAttribute("data-state", "answered, picked");
  await expect(option(page, "6060 ✓")).toBeVisible();
});

test("an eighth option has no key and no keycap, and a click picks it", async ({
  page,
}) => {
  await focusCard(page);

  await page.keyboard.press("i");

  await expect(card(page)).toHaveAttribute("data-state", "open");
  await expect(option(page, "2020").locator('[data-piece="keycap"]')).toHaveCount(0);
  await expect(option(page, "3030").locator('[data-piece="keycap"]')).toHaveText(["g"]);

  await option(page, "2020").click();

  await expect(option(page, "2020 ✓")).toBeVisible();
});

test("Shift+B shows the details of its option and not those of another", async ({
  page,
}) => {
  await focusCard(page);

  await page.keyboard.press("Shift+B");

  await expect(box(page).getByText("Why 9090", { exact: true })).toBeVisible();
  await expect(box(page).getByText("Why 6060", { exact: true })).toHaveCount(0);
});

test("Shift+D shows the details of both options and a second Shift+D closes them", async ({
  page,
}) => {
  await focusCard(page);

  await page.keyboard.press("Shift+D");

  await expect(card(page).locator("details[open]")).toHaveCount(2);
  await expect(card(page).getByText("Why 9090", { exact: true })).toBeVisible();
  await expect(card(page).getByText("Why 6060", { exact: true })).toBeVisible();

  await page.keyboard.press("Shift+D");

  await expect(card(page).locator("details[open]")).toHaveCount(0);
  await expect(card(page)).toHaveAttribute("data-state", "open");
});
