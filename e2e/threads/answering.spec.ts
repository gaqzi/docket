// Browser test of answering: the asks a session puts on the docket are
// answered on the page and sent, and the session claims its answers as
// text. One path through the real server: a batch worked through (a pick,
// a typed answer, a parked card and one left open) and sent once. It alone
// proves that round trip through a real browser and server, with the
// stack's count after a pick. Its steps on the option click and on the park
// click also alone prove that the clicked button does not keep the browser's
// focus, so Enter sends nothing again.
//
// A card's question, recommendation, why, suggested option and Answered
// label are web/tests/Threads/StackAndCardTest.elm. A stack's count, per stack
// and with parked, sent and withdrawn cards, is StackAndCardTest.elm; the count
// of a parked card alone and of a sent card alone is
// web/tests/Threads/StackViewTest.elm. The send button's label, for one answer
// as for more, is AnswerTest.elm and StackViewTest.elm, and a briefing's place
// StackAndCardTest.elm and StackViewTest.elm. The tab's title dropping
// answered cards is web/tests/Page/TitleTest.elm and MainTest.elm. The claim's
// text, the second claim finding nothing, validation, replacing an answer,
// double send and restarts are go tests (internal/board, internal/server).

import { test, expect } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;
let base: string;

test.beforeAll(async () => {
  server = await startServer();
  base = server.url;
});

test.afterAll(() => {
  server?.stop();
});

test("the batch carries every answer and names the rest", async ({
  page,
  request,
}) => {
  const post = async (
    source: string,
    briefing: string,
    asks: {
      question: string;
      options: string[];
      recommendation: string;
      why: string;
    }[],
  ) => {
    const posted = await request.post(`${base}/api/asks`, {
      data: { session: "s1", project: "/work/shop", source, kind: "story", briefing, asks },
    });
    expect(posted.status(), `POST /api/asks for ${source} should succeed`).toBe(
      200,
    );
  };
  await post("story-1", "The server story waits on c1; the docs carry on.\nCall: kept the default log path.", [
    {
      question: "Which port?",
      options: ["8080", "9090"],
      recommendation: "Use 8080",
      why: "It is free on every machine.",
    },
    {
      question: "Which host?",
      options: ["localhost", "any"],
      recommendation: "localhost",
      why: "Nothing outside needs it.",
    },
  ]);
  await post("story-2", "the README", [
    {
      question: "Keep the old flag?",
      options: ["yes", "no"],
      recommendation: "no",
      why: "Nobody uses it.",
    },
    {
      question: "Rename the package?",
      options: ["yes", "no"],
      recommendation: "no",
      why: "Churn for no gain.",
    },
  ]);

  const picks: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/api/cards/")) picks.push(r.url());
  });
  await page.goto(`${base}/`);

  const c1 = page.locator("#card-c1");
  await expect(c1).toContainText("Which port?");
  await expect(c1).toContainText("Use 8080");
  await expect(c1).toContainText("It is free on every machine.");
  await expect(c1.getByRole("button", { name: "8080 (suggested)" })).toBeVisible();
  await expect(c1.getByRole("button", { name: "9090", exact: true })).toBeVisible();
  const story1 = page.locator('[data-part="source"]', { hasText: "story-1" });
  const story2 = page.locator('[data-part="source"]', { hasText: "story-2" });
  const briefing1 = story1.locator('[data-part="briefing"]');
  await expect(briefing1).toHaveCount(1);
  const line1 = story1.locator('[data-part="source-line"]');
  await expect(line1).toHaveText("story-1 · The server story waits on c1; the docs carry on.");
  await expect(briefing1).toContainText("Call: kept the default log path.");
  await expect(story1).not.toContainText("the README");
  await expect(story2.locator('[data-part="source-line"]')).toHaveText("story-2 · the README");

  await test.step("a stack counts its answered cards", async () => {
    await c1.getByRole("button", { name: "8080 (suggested)" }).click();

    const count = page.locator('[data-piece="stack"] [data-part="count"]');
    await expect(count.locator('[data-part="figure"]')).toHaveText("1/4");
    await expect(count.locator('[data-part="label"]')).toHaveText("answered");
  });
  await expect(c1.locator(".answered-label")).toHaveText("Answered");
  await expect(c1.getByRole("button", { name: "8080 (suggested) ✓" })).toBeVisible();

  const c3 = page.locator("#card-c3");
  await test.step("the option click leaves no focus on c1, so Enter sends nothing", async () => {
    await expect(page.locator("#card-c1:focus-within")).toHaveCount(0);

    await page.keyboard.press("Enter");
    // c3's answer comes after any request that Enter would have sent, so
    // once it has landed, a second answer to c1 would show in the requests.
    await c3.getByRole("textbox").fill("no, drop it");
    await c3.getByRole("textbox").press("Enter");

    await expect(c3.locator(".answered-label")).toHaveText("Answered");
    expect(picks, "c1 and c3 should be answered once each").toEqual([
      `${base}/api/cards/c1/answer`,
      `${base}/api/cards/c3/answer`,
    ]);
  });
  await expect(c3.locator(".chip-typed")).toHaveText("Typed no, drop it ✓");

  const c4 = page.locator("#card-c4");
  await c4.getByRole("button", { name: "park", exact: true }).click();
  await expect(c4.locator('[data-part="tag"]', { hasText: "parked" })).toHaveText("parked");

  await test.step("the park click leaves no focus on c4, so Enter sends nothing", async () => {
    await expect(page.locator("#card-c4:focus-within")).toHaveCount(0);

    await page.keyboard.press("Enter");
    // The send comes after any request that Enter would have sent, so once
    // it has landed, a second park of c4 would show in the requests.
    await page.getByRole("button", { name: "Send 2 answers" }).click();

    await expect(page.locator("#card-c1")).toHaveCount(0);
    expect(picks, "c4 should be parked once").toEqual([
      `${base}/api/cards/c1/answer`,
      `${base}/api/cards/c3/answer`,
      `${base}/api/cards/c4/later`,
    ]);
  });

  await expect(page.locator("#card-c3")).toHaveCount(0);
  await expect(page.locator("#card-c2")).toContainText("Which host?");
  await expect(page.locator("#card-c4")).toContainText("Rename the package?");

  const claimed = await request.post(`${base}/api/sessions/s1/claim`);
  expect(claimed.status(), "first claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe("c1: a\nc3: no, drop it\n");

  const again = await request.post(`${base}/api/sessions/s1/claim`);
  expect(again.status(), "second claim should find nothing").toBe(204);
});
