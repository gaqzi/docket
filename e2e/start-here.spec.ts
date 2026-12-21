// Browser tests of the "Start here" mark: the first open card on the page
// carries it until the owner is on a card. Which card is first in display
// order and when the mark goes are Elm unit tests of placeOf; these are the
// four paths through a real page. The mark-goes test's first step alone
// proves that the mark's outline shows below the card, above the next card.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";
import { outlineBelow } from "./outline";

let server: Server;
const servers: Server[] = [];

async function post(
  request: Parameters<Parameters<typeof test.beforeEach>[0]>[0]["request"],
  session: string,
  source: string,
  asks: { question: string; options: string[] }[],
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session,
      project: "/work/shop",
      source,
      briefing: "the next step",
      asks: asks.map(({ question, options }) => ({
        question,
        options,
        recommendation: options[0],
        why: "It is the simplest.",
      })),
    },
  });
  expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
}

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  await post(request, "s1", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?", options: ["yes", "no"] },
  ]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const tag = (page: Page, card: string) => page.locator(`#card-${card} [data-part=tag]`);

const firstOption = (page: Page, card: string) =>
  page.locator(`#card-${card} .options button`).first();

const park = (page: Page, card: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name: "park", exact: true });

async function pickAndReload(page: Page) {
  await page.goto(`${server.url}/`);
  await firstOption(page, "c1").click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
}

test("the first open card is where to start", async ({ page }) => {
  await pickAndReload(page);

  await page.goto(`${server.url}/`);

  await expect(page.locator("#card-c2")).toContainText("Which title?");
  await expect(tag(page, "c2")).toHaveText("Start here");
  await expect(tag(page, "c1")).toHaveCount(0);
});

test("the mark goes once the owner is on a card", async ({ page }) => {
  await page.goto(`${server.url}/`);
  await expect(tag(page, "c1")).toHaveText("Start here");
  await test.step("the start-here outline shows below the card above the next card", async () => {
    const { seen, want } = await outlineBelow(page, "c1", 2);
    expect(seen, "both rows under c1 should be its outline, not c2's ground").toEqual([want, want]);
  });

  await firstOption(page, "c1").focus();

  await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "focused");
  await expect(page.locator("[data-part=tag]", { hasText: "Start here" })).toHaveCount(0);
});

test("nothing left open shows no mark", async ({ page }) => {
  await pickAndReload(page);
  await park(page, "c2").click();
  await expect(page.locator("#card-c2")).toContainText("parked");

  await page.goto(`${server.url}/`);

  await expect(page.locator("#card-c2")).toContainText("parked");
  await expect(page.locator("[data-part=tag]", { hasText: "Start here" })).toHaveCount(0);
});

test("the first open card on the page is where to start when the first stack has none", async ({
  page,
  request,
}) => {
  await pickAndReload(page);
  await park(page, "c2").click();
  await expect(page.locator("#card-c2")).toContainText("parked");
  await post(request, "s2", "story-2", [{ question: "Keep the logs?", options: ["yes", "no"] }]);

  await page.goto(`${server.url}/`);

  await expect(page.locator("#card-c3")).toContainText("Keep the logs?");
  await expect(tag(page, "c3")).toHaveText("Start here");
  await expect(page.locator("[data-part=tag]", { hasText: "Start here" })).toHaveCount(1);
});
