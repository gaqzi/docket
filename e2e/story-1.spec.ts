// The one browser test of story 1: an ask from a session reaches the page,
// the owner answers and sends it, and the session claims its answers as text.
// Edge cases live in the Go and Elm unit tests, so this stays one path.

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

test("an ask is answered on the page, sent, and claimed by its session", async ({
  page,
  request,
}) => {
  const posted = await request.post(`${base}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      blocks: "the server story",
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
  await expect(page.getByText("answered: 8080")).toBeVisible();

  await page.getByRole("button", { name: "Send 1 answer" }).click();
  await expect(page.locator("#card-c1")).toHaveCount(0);

  const claimed = await request.post(`${base}/api/sessions/s1/claim`);
  expect(claimed.status(), "first claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe(
    "My answers to your asks, by card id:\n\nFrom story-1:\n- c1 (Which port?): 8080\n",
  );

  const again = await request.post(`${base}/api/sessions/s1/claim`);
  expect(again.status(), "second claim should find nothing").toBe(204);
});
