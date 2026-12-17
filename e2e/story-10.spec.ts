// The one browser test of story 10: a session's batch of asks is worked
// through on the page and sent once, and the claim carries every answer and
// names the rest. Validation, the "later" drop, replacing an answer, double
// send and restarts are Go and Elm unit tests, so this stays one path.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "./server";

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
    blocks: string,
    asks: {
      question: string;
      options: string[];
      recommendation: string;
      why: string;
    }[],
  ) => {
    const posted = await request.post(`${base}/api/asks`, {
      data: { session: "s1", project: "/work/shop", source, blocks, asks },
    });
    expect(posted.status(), `POST /api/asks for ${source} should succeed`).toBe(
      200,
    );
  };
  await post("story-1", "the server story; the docs carry on", [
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
  const story1 = page.locator("section", { hasText: "story-1" });
  const story2 = page.locator("section", { hasText: "story-2" });
  await expect(story1).toContainText("Blocks: the server story; the docs carry on");
  await expect(story1).not.toContainText("Blocks: the README");
  await expect(story2).toContainText("Blocks: the README");

  await c1.getByRole("button", { name: "8080 (suggested)" }).click();
  await expect(c1).toContainText("answered: 8080");

  const c3 = page.locator("#card-c3");
  await c3.getByRole("textbox").fill("no, drop it");
  await c3.getByRole("textbox").press("Enter");
  await expect(c3).toContainText("answered: no, drop it");

  const c2 = page.locator("#card-c2");
  await c2.getByRole("button", { name: "later", exact: true }).click();
  await expect(c2.locator(".status")).toHaveText("later");

  await page.getByRole("button", { name: "Send 2 answers" }).click();

  await expect(page.locator("#card-c1")).toHaveCount(0);
  await expect(page.locator("#card-c3")).toHaveCount(0);
  await expect(page.locator("#card-c2")).toContainText("Which host?");
  await expect(page.locator("#card-c4")).toContainText("Rename the package?");

  const claimed = await request.post(`${base}/api/sessions/s1/claim`);
  expect(claimed.status(), "first claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe(
    "My answers to your asks, by card id:\n\nFrom story-1:\n- c1 (Which port?): 8080\n\nFrom story-2:\n- c3 (Keep the old flag?): no, drop it\n\nNot answered yet, so assume nothing for them: c2 (Which host?); c4 (Rename the package?)\n",
  );

  const again = await request.post(`${base}/api/sessions/s1/claim`);
  expect(again.status(), "second claim should find nothing").toBe(204);
});
