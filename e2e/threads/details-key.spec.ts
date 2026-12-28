// Browser test of Shift+D: only a browser shows that the real keydown opens and
// closes the focused card's details elements and leaves the focus there. When
// Shift+D gives nothing and which details it opens or closes are tested in
// web/tests/Page/KeyboardTest.elm, and folding a DetailsKeyed into a page in
// web/tests/Threads/AnswerTest.elm; restoring a filed report is run by
// e2e/reports/filing.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;
const servers: Server[] = [];

const detailsAsk = {
  question: "Which port?",
  options: ["8080", "9090"],
  recommendation: "8080",
  why: "It is the simplest.",
  details: [
    { title: "Today", body: "We use 4747." },
    { title: "Tomorrow", body: "We will use 8080." },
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
      asks: [detailsAsk],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);
const openDetails = (page: Page, card: string) =>
  place(page, card).locator("details[open]");

test("Shift+D opens all the focused card's details and Shift+D again closes them", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c1")).toContainText("Which port?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+D");

  await expect(openDetails(page, "c1")).toHaveCount(2);
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+D");

  await expect(openDetails(page, "c1")).toHaveCount(0);
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});
