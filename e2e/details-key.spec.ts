// Browser tests of opening the focused card's details with Shift+D: all of them
// open, or all close when all are open. Which message Shift+D gives for a model,
// the partial-open rule and the ignored contexts are Elm unit tests; these
// are the paths through a real page, and the replay of a report.

import { test, expect, Page } from "@playwright/test";
import { cpSync, readFileSync, writeFileSync } from "node:fs";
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

test("Shift+D opens all the focused card's details and Shift+D again closes them", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+D");

  await expect(openDetails(page, "c1")).toHaveCount(2);
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+D");

  await expect(openDetails(page, "c1")).toHaveCount(0);
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("Shift+D does nothing with no focus or on a card without details", async ({
  page,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");

  await page.keyboard.press("Shift+D");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("Shift+D");
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("Shift+D");

  await expect(openDetails(page, "c1")).toHaveCount(2);
  await expect(
    page.locator("details[open]"),
    "only the focused card with details should have opened any",
  ).toHaveCount(2);
});

test("details opened with Shift+D are replayed by a report", async ({
  page,
  browser,
  request,
}) => {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("Shift+D");
  await expect(openDetails(page, "c1")).toHaveCount(2);

  await page.keyboard.press("~");
  await expect(page.locator("#report-box")).toBeVisible();
  await page.keyboard.type("details open");
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText("Filed r1");

  const answered = await request.post(`${server.url}/api/cards/c1/answer`, {
    headers: { "Docket-Page": "reader" },
    data: { answer: "Today" },
  });
  expect(answered.status(), "answering c1 after filing should succeed").toBe(200);

  const logLines = readFileSync(join(server.dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((l) => l !== "");
  const last = JSON.parse(
    logLines.find((l) => JSON.parse(l).action === "report.filed")!,
  );
  expect(
    logLines.length,
    "the log should hold lines after the report line, for the cut to drop",
  ).toBeGreaterThan(last.seq);
  const kept = JSON.parse(
    readFileSync(join(server.dir, "reports", "r1", "page.json"), "utf8"),
  );
  expect(kept.messages, "the key press is kept").toContainEqual({
    type: "DetailsKeyed",
    card: "c1",
  });
  expect(kept.model.open).toEqual([
    { card: "c1", title: "Today" },
    { card: "c1", title: "Tomorrow" },
  ]);

  const folder = join(server.dir, "reports", "r1");
  const seq = Number(readFileSync(join(folder, "seq"), "utf8"));
  const replay = join(server.dir, "replay");
  cpSync(folder, join(replay, "reports", "r1"), { recursive: true });
  const copiedLog = join(replay, "log.jsonl");
  writeFileSync(copiedLog, logLines.slice(0, seq).join("\n") + "\n");
  const second = await startServer([], copiedLog);
  servers.push(second);
  const agent = await (await browser.newContext()).newPage();
  await agent.goto(`${second.url}/?report=r1`);

  await expect(place(agent, "c1")).toContainText("Which port?");
  await expect(openDetails(agent, "c1")).toHaveCount(2);
});
