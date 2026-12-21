// Browser tests of answering: asks a session puts on the docket are
// answered on the page and sent, and the session claims its answers as
// text. Two main paths, each on its own server because both check the
// literal card ids c1 to c4: one ask answered, and a batch worked through
// and sent once. Validation, the "park" drop, replacing an answer, double
// send, restarts and other edge cases are Go and Elm unit tests, so each
// stays one path.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "./server";

test.describe("answer one ask", () => {
  let server: Server;
  let base: string;

  test.beforeAll(async () => {
    server = await startServer();
    base = server.url;
  });

  test.afterAll(() => {
    server?.stop();
  });

  test("an ask is answered on the page, sent, and claimed by its session", async ({
    page,
    request,
  }) => {
    const posted = await request.post(`${base}/api/asks`, {
      data: {
        session: "s1",
        project: "/work/shop",
        source: "story-1",
        briefing: "the server story",
        asks: [
          {
            question: "Which port?",
            options: ["8080", "9090"],
            recommendation: "Use 8080",
            why: "It is free on every machine.",
          },
        ],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);

    await page.goto(`${base}/`);
    await expect(page.getByText("Which port?")).toBeVisible();
    await expect(page.getByRole("button", { name: "8080 (suggested)" })).toBeVisible();
    await expect(page.getByRole("button", { name: "9090", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "8080 (suggested)" }).click();
    await expect(page.locator("#card-c1").locator(".answered-label")).toHaveText("Answered");

    await page.getByRole("button", { name: "Send 1 answer" }).click();
    await expect(page.locator("#card-c1")).toHaveCount(0);

    const claimed = await request.post(`${base}/api/sessions/s1/claim`);
    expect(claimed.status(), "first claim should return the batch").toBe(200);
    expect((await claimed.json()).text).toBe(
      "c1: a\n",
    );

    const again = await request.post(`${base}/api/sessions/s1/claim`);
    expect(again.status(), "second claim should find nothing").toBe(204);
  });
});

test.describe("answer a batch", () => {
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
        data: { session: "s1", project: "/work/shop", source, briefing, asks },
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
    await expect(briefing1).toContainText(
      "Briefing: The server story waits on c1; the docs carry on.",
    );
    await expect(briefing1).toContainText("Call: kept the default log path.");
    await expect(story1).not.toContainText("Briefing: Call: kept the default log path.");
    await expect(story1).not.toContainText("Briefing: the README");
    await expect(story2.locator('[data-part="briefing"]')).toContainText("Briefing: the README");

    await c1.getByRole("button", { name: "8080 (suggested)" }).click();
    await expect(c1.locator(".answered-label")).toHaveText("Answered");
    await expect(c1.getByRole("button", { name: "8080 (suggested) ✓" })).toBeVisible();

    const c3 = page.locator("#card-c3");
    await c3.getByRole("textbox").fill("no, drop it");
    await c3.getByRole("textbox").press("Enter");
    await expect(c3.locator(".answered-label")).toHaveText("Answered");
    await expect(c3.locator(".chip-typed")).toHaveText("Typed no, drop it ✓");

    const c4 = page.locator("#card-c4");
    await c4.getByRole("button", { name: "park", exact: true }).click();
    await expect(c4.locator('[data-part="tag"]')).toHaveText("parked");

    await page.getByRole("button", { name: "Send 2 answers" }).click();

    await expect(page.locator("#card-c1")).toHaveCount(0);
    await expect(page.locator("#card-c3")).toHaveCount(0);
    await expect(page.locator("#card-c2")).toContainText("Which host?");
    await expect(page.locator("#card-c4")).toContainText("Rename the package?");

    const claimed = await request.post(`${base}/api/sessions/s1/claim`);
    expect(claimed.status(), "first claim should return the batch").toBe(200);
    expect((await claimed.json()).text).toBe("c1: a\nc3: no, drop it\n");

    const again = await request.post(`${base}/api/sessions/s1/claim`);
    expect(again.status(), "second claim should find nothing").toBe(204);
  });
});
