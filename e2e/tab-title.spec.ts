// Browser tests of the tab's title: it follows the board's poll as asks
// arrive and are answered, and the style guide keeps "docket". The counting
// rules (open and parked count, answered and sent do not, only a unit
// blocked on the owner is blocked) are Elm unit tests of Title.fromBoard,
// so this stays the two single scenarios and the guide.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
});

const ask = (question: string, options: string[]) => ({
  session: "s1",
  project: "/work/shop",
  source: "story-1",
  briefing: "the server story",
  asks: [{ question, options, recommendation: `Use ${options[0]}`, why: "It is free." }],
});

test("the title follows a new ask on the next poll", async ({ page, request }) => {
  const first = await request.post(`${server.url}/api/asks`, { data: ask("Which port?", ["8080", "9090"]) });
  expect(first.status(), "POST /api/asks should succeed for c1").toBe(200);
  await page.clock.install();
  await page.goto(`${server.url}/`);
  await expect(page).toHaveTitle("(1) docket");

  const second = await request.post(`${server.url}/api/asks`, { data: ask("Which host?", ["db1", "db2"]) });
  expect(second.status(), "POST /api/asks should succeed for c2").toBe(200);
  await page.clock.runFor(1500);

  await expect(page, "the title should count both asks after the next poll").toHaveTitle("(2) docket");
});

test("answering the last waiting ask clears the count", async ({ page, request }) => {
  const own = await startServer();
  try {
    const posted = await request.post(`${own.url}/api/asks`, { data: ask("Which port?", ["8080", "9090"]) });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
    await page.goto(`${own.url}/`);
    await expect(page).toHaveTitle("(1) docket");

    await page.getByRole("button", { name: "8080 (suggested)" }).click();

    await expect(page, "the title should drop the count once c1 is answered").toHaveTitle("docket");
  } finally {
    own.stop();
  }
});

test("the style guide's title is docket", async ({ page }) => {
  await page.goto(`${server.url}/_internal/style-guide/`);

  await expect(page).toHaveTitle("docket");
});
