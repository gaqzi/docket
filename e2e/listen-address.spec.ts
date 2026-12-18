// Browser tests of the -listen address: docket started with -listen is
// reached on that address. One main path. Which addresses are chosen by
// default, the flag's errors and the start-up lines are Go unit tests, so
// this stays one path.

import { test, expect } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
let base: string;

test.beforeAll(async () => {
  server = await startServer(["-listen", "127.0.0.1"]);
  base = server.url;
});

test.afterAll(() => {
  server?.stop();
});

test("the page is reached on the address given with -listen", async ({
  page,
  request,
}) => {
  const posted = await request.post(`${base}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["4747", "5000"],
          recommendation: "4747",
          why: "It is the default.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);

  await page.goto(`${base}/`);

  await expect(page.locator("#card-c1")).toContainText("Which port?");
});
