// Browser test of moving between stacks by key: only a browser shows that l and
// h move the focus from one session's stack to another's through a real page.
// Which card each key gives for a model (the ends, sent cards, a session with
// two sources, nothing focused) and the keys ignored in fields or with a
// modifier are tested in web/tests/Page/KeyboardTest.elm.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const post = async (
    session: string,
    source: string,
    asks: { question: string; options: string[] }[],
  ) => {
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
  };
  await post("s1", "story-1", [
    { question: "Which port?", options: ["8080", "9090"] },
    { question: "Which title?", options: ["yes", "no"] },
  ]);
  await post("s2", "post-7", [{ question: "Ship it?", options: ["yes", "no"] }]);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

async function openOnSecondCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Ship it?");
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
}

test("l and h move between stacks", async ({ page }) => {
  await openOnSecondCard(page);

  await test.step("l", async () => {
    await page.keyboard.press("l");

    await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
    await expect(place(page, "c2")).toHaveAttribute("data-place", "none");
  });

  await test.step("h", async () => {
    await page.keyboard.press("h");

    await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
    await expect(place(page, "c3")).toHaveAttribute("data-place", "none");
  });
});
