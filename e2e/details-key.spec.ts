// Browser tests of opening the focused card's details with d: all of them
// open, or all close when all are open. Which message d gives for a model,
// the partial-open rule and the ignored contexts are Elm unit tests; these
// are the paths through a real page, and the replay of a report.

import { test, expect, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "./server";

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

const plainAsk = {
  question: "Which title?",
  options: ["yes", "no"],
  recommendation: "yes",
  why: "It is the simplest.",
};

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [detailsAsk, plainAsk],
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

test("d opens all the focused card's details and d again closes them", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("d");

  await expect(openDetails(page, "c1")).toHaveCount(2);
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("d");

  await expect(openDetails(page, "c1")).toHaveCount(0);
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("d does nothing with no focus or on a card without details", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");

  await page.keyboard.press("d");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("d");
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("d");

  await expect(openDetails(page, "c1")).toHaveCount(2);
  await expect(
    page.locator("details[open]"),
    "only the focused card with details should have opened any",
  ).toHaveCount(2);
});

test("details opened with d are replayed by a report", async ({
  page,
  browser,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("d");
  await expect(openDetails(page, "c1")).toHaveCount(2);

  await page.keyboard.press("~");
  await expect(page.locator("#report-box")).toBeVisible();
  await page.keyboard.type("details open");
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText("Filed r1");

  const logLines = readFileSync(join(server.dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  const last = JSON.parse(logLines[logLines.length - 1]);
  expect(last.action, "the log should end with the report.filed line").toBe(
    "report.filed",
  );
  expect(last.data.messages, "the key press is kept").toContainEqual({
    type: "DetailsKeyed",
    card: "c1",
  });
  expect(last.data.model.open).toEqual([
    { card: "c1", title: "Today" },
    { card: "c1", title: "Tomorrow" },
  ]);

  const second = await startServer([], join(server.dir, "reports", "r1", "log.jsonl"));
  servers.push(second);
  const agent = await (await browser.newContext()).newPage();
  await agent.goto(`${second.url}/?report=r1`);

  await expect(place(agent, "c1")).toContainText("Which port?");
  await expect(openDetails(agent, "c1")).toHaveCount(2);
});
