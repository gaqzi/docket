// Browser tests of the key list the ? key shows: opening and closing it, the
// keys that leave it open, the keys typed into a field that never open it, its
// rows, and the hint beside Report that names the key. Which rows the table
// holds and what the decoders give each key are Elm unit tests; these are the
// paths through a real page, on a computer with a mouse, and one touch screen.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

const ask = (question: string, details: object[]) => ({
  question,
  options: ["8080", "9090"],
  recommendation: "8080",
  why: "It is the simplest.",
  details,
});

async function post(
  request: import("@playwright/test").APIRequestContext,
  session: string,
  asks: object[],
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: { session, project: "/work/shop", source: "story-1", briefing: "the next step", asks },
  });
  expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
}

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  await post(request, "s1", [
    ask("Which port?", [{ title: "Today", body: "We use 4747.", option: "9090" }]),
  ]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const card = (page: Page, id: string) => page.locator(`#card-${id}`);
const list = (page: Page) => page.locator('[data-piece="key-list"]');
const hint = (page: Page) => page.locator('[data-part="keys-hint"]');

async function openWithC1Focused(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("? opens the key list and ? again closes it", async ({ page }) => {
  await openWithC1Focused(page);
  await expect(list(page)).toHaveCount(0);

  await page.keyboard.press("?");

  await expect(list(page)).toBeVisible();

  await page.keyboard.press("?");

  await expect(list(page)).toHaveCount(0);
});

test("Escape closes the key list and the card stays focused", async ({ page }) => {
  await openWithC1Focused(page);
  await page.keyboard.press("?");
  await expect(list(page)).toBeVisible();

  await page.keyboard.press("Escape");

  await expect(list(page)).toHaveCount(0);
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("the Close button closes the key list", async ({ page }) => {
  await openWithC1Focused(page);
  await page.keyboard.press("?");
  await expect(list(page)).toBeVisible();

  await list(page).locator('[data-part="close"]').click();

  await expect(list(page)).toHaveCount(0);
});

test("a ? typed into the answer field is text and opens no list", async ({ page }) => {
  await openWithC1Focused(page);
  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");

  await page.keyboard.type("why?");

  await expect(card(page, "c1").locator("textarea")).toHaveValue("why?");
  await expect(list(page)).toHaveCount(0);
});

test("with the list open, t then Escape leaves the field and the list stays", async ({ page }) => {
  await openWithC1Focused(page);
  await page.keyboard.press("?");
  await expect(list(page)).toBeVisible();

  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.press("Escape");

  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(list(page)).toBeVisible();
});

test("Ctrl with ? opens nothing", async ({ page }) => {
  await openWithC1Focused(page);

  await page.keyboard.press("Control+?");

  await expect(list(page)).toHaveCount(0);
});

test("with the list open, j focuses the next card and the list stays", async ({
  page,
  request,
}) => {
  await post(request, "s1", [ask("Which title?", [])]);
  await openWithC1Focused(page);
  await expect(card(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("?");
  await expect(list(page)).toBeVisible();

  await page.keyboard.press("j");

  await expect(card(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(list(page)).toBeVisible();
});

test("with the list and the report box open, Escape closes the report box and the list stays", async ({
  page,
}) => {
  await openWithC1Focused(page);
  await page.keyboard.press("?");
  await expect(list(page)).toBeVisible();
  await page.getByRole("button", { name: "Report", exact: true }).click();
  await expect(page.locator('[data-piece="report-box"]')).toBeVisible();

  await page.keyboard.press("Escape");

  await expect(page.locator('[data-piece="report-box"]')).toHaveCount(0);
  await expect(list(page)).toBeVisible();
});

test("the list shows the page's keys then a card's, each key a keycap", async ({ page }) => {
  await openWithC1Focused(page);

  await page.keyboard.press("?");

  const groups = list(page).locator('[data-part="group"]');
  await expect(groups).toHaveCount(2);
  await expect(groups.nth(0).locator("h3")).toHaveText("On the page");
  await expect(groups.nth(1).locator("h3")).toHaveText("On a card");
  const rows = (group: number) => groups.nth(group).locator('[data-part="row"]');
  await expect(rows(0)).toHaveText([
    "j next card",
    "k previous card",
    "l next stack",
    "h previous stack",
    "u go back",
    "S-s send",
    "~ report",
    "? keys",
    "Esc close",
  ]);
  await expect(rows(1)).toHaveText([
    /^a\s*to\s*g\s+pick an option$/,
    "S-a, S-b, S-c, S-e, S-f, S-g that option's details",
    "S-d details",
    "t type an answer",
    "p park",
    "Enter use",
    "Esc leave",
  ]);
  await expect(rows(0).nth(0).locator('[data-piece="keycap"]')).toHaveText(["j"]);
  await expect(rows(1).nth(0).locator('[data-piece="keycap"]')).toHaveText(["a", "g"]);
  await expect(rows(1).nth(1).locator('[data-piece="keycap"]')).toHaveText([
    "S-a",
    "S-b",
    "S-c",
    "S-e",
    "S-f",
    "S-g",
  ]);
  await expect(list(page).locator('[data-part="row"]')).toHaveCount(16);
  await expect(
    list(page).locator('[data-part="row"]').filter({ hasNot: page.locator('[data-piece="keycap"]') }),
  ).toHaveCount(0);
});

test("the keys hint shows beside Report with a card focused or none, and not while typing", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");

  await expect(hint(page)).toBeVisible();
  await expect(hint(page).locator('[data-piece="keycap"]')).toHaveText("?");
  await expect(hint(page)).toHaveText(/^\s*\?\s*keys\s*$/);

  await page.keyboard.press("j");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "focused");
  await expect(hint(page)).toBeVisible();

  await page.keyboard.press("t");
  await expect(card(page, "c1")).toHaveAttribute("data-place", "typing");
  await expect(hint(page)).toHaveCount(0);
});

test("holding ? opens the list once and it stays open", async ({ page }) => {
  await openWithC1Focused(page);

  await page.keyboard.down("?");
  await page.keyboard.down("?");
  await page.keyboard.down("?");

  await expect(list(page)).toBeVisible();

  await page.keyboard.up("?");

  await expect(list(page)).toBeVisible();
});

test("the keys act while the list shows", async ({ page }) => {
  await openWithC1Focused(page);
  await page.keyboard.press("?");
  await expect(list(page)).toBeVisible();

  await page.keyboard.press("b");

  await expect(card(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(list(page)).toBeVisible();
});

test("a touch screen with no mouse does not show the keys hint", async ({ browser }) => {
  const context = await browser.newContext({
    hasTouch: true,
    viewport: { width: 1280, height: 800 },
  });
  const page = await context.newPage();

  await page.goto(`${server.url}/`);
  await expect(card(page, "c1")).toContainText("Which port?");

  await expect(hint(page)).not.toBeVisible();

  await context.close();
});
