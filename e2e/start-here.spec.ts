// Browser test of the "Start here" mark: with nothing open in the first
// stack, the first open card on the page carries it, after picks and parks
// the server kept and a later session's ask. It alone proves that through a
// real page and server. Its first step alone proves that the mark's outline
// shows below the card, above the next card.
//
// That the first open card is where to start, that no card is once a card is
// focused and that none is with nothing open are the "start here" rows of
// web/tests/MainTest.elm, with the order of projects, stacks and sources. The
// real focusin that puts the owner on a card is e2e/focus.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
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
      kind: "story",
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

const tag = (page: Page, card: string) =>
  page.locator(`#card-${card} [data-part=tag]`, { hasText: "Start here" });

const firstOption = (page: Page, card: string) =>
  page.locator(`#card-${card} .options button`).first();

const park = (page: Page, card: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name: "park", exact: true });

// The picks and parks in the server's log.
const kept = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "card.answered" || line.action === "card.later")
    .map((line) => `${line.action} ${line.data.card}`);

async function pickAndReload(page: Page) {
  await page.goto(`${server.url}/`);
  await firstOption(page, "c1").click();
  await expect(page.locator("#card-c1")).toContainText("Answered");
}

test("the first open card on the page is where to start when the first stack has none", async ({
  page,
  request,
}) => {
  await test.step("the start-here outline shows below the card above the next card", async () => {
    await page.goto(`${server.url}/`);
    await expect(tag(page, "c1")).toHaveText("Start here");
    const { seen, want } = await outlineBelow(page, "c1", 2);
    expect(seen, "both rows under c1 should be its outline, not c2's ground").toEqual([want, want]);
  });
  await pickAndReload(page);
  await park(page, "c2").click();
  await expect(page.locator("#card-c2")).toContainText("parked");
  // The page shows both before it has stored them, and it drops each from
  // storage once the server has it, so the server's log is what to wait on.
  await expect
    .poll(kept, { message: "the pick and the park should be kept before the reload" })
    .toEqual(["card.answered c1", "card.later c2"]);
  await post(request, "s2", "story-2", [{ question: "Keep the logs?", options: ["yes", "no"] }]);

  await page.goto(`${server.url}/`);

  await expect(page.locator("#card-c3")).toContainText("Keep the logs?");
  await expect(tag(page, "c3")).toHaveText("Start here");
  await expect(page.locator("[data-part=tag]", { hasText: "Start here" })).toHaveCount(1);
});
