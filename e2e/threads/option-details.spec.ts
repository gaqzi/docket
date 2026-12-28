// Browser test of Shift and an option's letter: only a browser shows that the
// real Shift+C keydown draws the box with that option's details and, pressed
// again, takes it away. Which message each key gives for a model (Caps Lock,
// an option without details, answered, parked and second-source cards, no
// pick and no request) and how the boxes switch, stay and close are tested in
// web/tests/Page/KeyboardTest.elm, the box and the details elements in
// web/tests/Threads/CardViewTest.elm, and the server's refusal of a detail for
// an option the ask does not list in internal/server/asks_test.go.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;
const servers: Server[] = [];

const portAsk = {
  question: "Which port?",
  options: ["8080", "9090", "7070"],
  recommendation: "8080",
  why: "It is the simplest.",
  details: [
    { title: "Why 7070", body: "Nothing else listens there.", option: "7070" },
    { title: "Why 8080", body: "The default.", option: "8080" },
    { title: "Today", body: "We use 4747." },
  ],
};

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
      asks: [portAsk],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);
const box = (page: Page, card: string) =>
  place(page, card).locator(`#option-details-${card}`);
const boxes = (page: Page) => page.locator('[data-piece="option-details"]');

async function openOnFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("Shift+C shows only the third option's details", async ({ page }) => {
  await openOnFirstCard(page);

  await page.keyboard.press("Shift+C");

  await expect(box(page, "c1")).toBeVisible();
  await expect(box(page, "c1").locator("h3")).toHaveText("7070");
  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c1").getByText("Nothing else listens there.", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c1").getByText("Why 8080", { exact: true }),
  ).toHaveCount(0);
  await expect(
    box(page, "c1").getByText("The default.", { exact: true }),
  ).toHaveCount(0);
  await expect(box(page, "c1").getByText("Today", { exact: true })).toHaveCount(
    0,
  );
  await expect(
    boxes(page),
    "only the focused card should show a box",
  ).toHaveCount(1);

  await test.step("Shift+C again closes the box", async () => {
    await page.keyboard.press("Shift+C");

    await expect(boxes(page)).toHaveCount(0);
  });
});
