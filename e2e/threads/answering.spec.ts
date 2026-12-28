// That the answers you give and send reach the session that asked, and that a
// button you click keeps no focus for Enter to press again.
// The cases: the Elm and Go tests of threads.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { session } from "../helpers/session";
import {
  answeredLabel, briefing, countFigure, countLabel, option, park, parkedTag, pick, send, source, sourceLine,
  stack, thread, type, typedAnswer, withFocus,
} from "./you";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
});

test("the session gets every answer you gave, and the other threads stay", async ({ page }) => {
  const asking = session(server.url, "s1", "/work/shop");
  await asking.asks(
    [
      {
        question: "Which port?",
        options: ["8080", "9090"],
        recommendation: "Use 8080",
        why: "It is free on every machine.",
      },
      { question: "Which host?", options: ["localhost", "any"] },
    ],
    { source: "story-1", briefing: "The server story waits on c1; the docs carry on.\nCall: kept the default log path." },
  );
  await asking.asks(
    [
      { question: "Keep the old flag?", options: ["yes", "no"] },
      { question: "Rename the package?", options: ["yes", "no"] },
    ],
    { source: "story-2", briefing: "the README" },
  );

  const sent: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/api/cards/")) sent.push(r.url());
  });
  await page.goto(`${server.url}/`);

  const port = thread(page, "Which port?");
  await expect(port).toContainText("Use 8080");
  await expect(port).toContainText("It is free on every machine.");
  await expect(option(port, "8080 (suggested)")).toBeVisible();
  await expect(option(port, "9090")).toBeVisible();
  const story1 = source(page, "story-1");
  const story2 = source(page, "story-2");
  await expect(briefing(story1)).toHaveCount(1);
  await expect(sourceLine(story1)).toHaveText("story-1 · The server story waits on c1; the docs carry on.");
  await expect(briefing(story1)).toContainText("Call: kept the default log path.");
  await expect(story1).not.toContainText("the README");
  await expect(sourceLine(story2)).toHaveText("story-2 · the README");

  await test.step("you pick an option, and the stack counts it as answered", async () => {
    await pick(port, "8080 (suggested)");

    await expect(countFigure(stack(page, "s1"))).toHaveText("1/4");
    await expect(countLabel(stack(page, "s1"))).toHaveText("answered");
  });
  await expect(answeredLabel(port)).toHaveText("Answered");
  await expect(option(port, "8080 (suggested) ✓")).toBeVisible();

  const flag = thread(page, "Keep the old flag?");
  await test.step("you press Enter after your pick, and it is not sent again", async () => {
    await expect(withFocus(port)).toHaveCount(0);

    await page.keyboard.press("Enter");
    // The typed answer comes after any request that Enter would have sent, so
    // once it has landed, a second pick would show in the requests.
    await type(flag, "no, drop it");
    await page.keyboard.press("Enter");

    await expect(answeredLabel(flag)).toHaveText("Answered");
    expect(sent, "c1 and c3 should be answered once each").toEqual([
      `${server.url}/api/cards/c1/answer`,
      `${server.url}/api/cards/c3/answer`,
    ]);
  });
  await expect(typedAnswer(flag)).toHaveText("Typed no, drop it ✓");

  const rename = thread(page, "Rename the package?");
  await park(rename);
  await expect(parkedTag(rename)).toHaveText("parked");

  await test.step("you press Enter after parking a thread, and it is not parked again", async () => {
    await expect(withFocus(rename)).toHaveCount(0);

    await page.keyboard.press("Enter");
    // The send comes after any request that Enter would have sent, so once
    // it has landed, a second park would show in the requests.
    await send(page, 2);

    await expect(port).toHaveCount(0);
    expect(sent, "c4 should be parked once").toEqual([
      `${server.url}/api/cards/c1/answer`,
      `${server.url}/api/cards/c3/answer`,
      `${server.url}/api/cards/c4/later`,
    ]);
  });

  await expect(flag).toHaveCount(0);
  await expect(thread(page, "Which host?")).toBeVisible();
  await expect(rename).toBeVisible();

  expect((await asking.takes())?.text, "the session should get both answers").toBe("c1: a\nc3: no, drop it\n");
  expect(await asking.takes(), "nothing more should wait for the session").toBeUndefined();
});
