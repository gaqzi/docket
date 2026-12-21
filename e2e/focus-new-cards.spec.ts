// Browser test of typing while new cards arrive: the answer field the owner
// types in keeps the focus and its words, whichever way the new card lands,
// below it in its stack, as a new stack in its lane, in a new lane, or in a
// lane coming back for a project that posted before. The four landings are
// the four rows of one outline. Each row also says where the new card landed
// and that the elements of the card being typed in were kept, not rebuilt: the
// keys on lanes, stacks and cards are what keep them, and no Elm test can read
// a key. The card ids are the ones the server gives in
// post order, so the story's c9, c1, c2 and c3 are c1, c2, c3 and c4 here.
// Lanes may come in any order, so no row says where a lane stands among lanes.
// The last step of the earlier-session test, "an answered card is redrawn while
// the owner types in another", alone proves that when c3 is answered through
// the API, c3 shows the answer it was given and c2's field still holds what
// the owner typed.

import { test, expect, APIRequestContext, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

async function post(
  request: APIRequestContext,
  session: string,
  project: string,
  source: string,
  question: string,
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session,
      project,
      source,
      briefing: "the next step",
      asks: [{ question, options: ["yes", "no"], recommendation: "yes", why: "It is the simplest." }],
    },
  });
  expect(posted.status(), `POST /api/asks for ${session} should succeed`).toBe(200);
}

const stackOf = (page: Page, card: string) =>
  page.locator('[data-piece="stack"]').filter({ has: page.locator(`#card-${card}`) });
const boardOf = (page: Page, card: string) =>
  page.locator('[data-piece="board"]').filter({ has: page.locator(`#card-${card}`) });

async function precedes(page: Page, first: string, second: string): Promise<boolean> {
  return page.evaluate(
    ([a, b]) =>
      !!(document.getElementById(a)!.compareDocumentPosition(document.getElementById(b)!) & Node.DOCUMENT_POSITION_FOLLOWING),
    [first, second],
  );
}

const rows: {
  poster: string;
  project: string;
  source: string;
  before?: (page: Page) => Promise<void>;
  lands: (page: Page) => Promise<void>;
}[] = [
  {
    poster: "s1",
    project: "/work/shop",
    source: "build",
    lands: async (page: Page) => {
      await expect(
        stackOf(page, "c3").locator('[data-part="source"]').filter({ hasText: "build" }).locator("#card-c4"),
        "c4 should be in a new build source group at the end of c3's stack",
      ).toHaveCount(1);
      expect(await precedes(page, "card-c3", "card-c4"), "c4 should sit below c3, in a new build group at the stack's end").toBe(true);
    },
  },
  {
    poster: "s2",
    project: "/work/shop",
    source: "lint",
    lands: async (page: Page) => {
      await expect(boardOf(page, "c3").locator("#card-c4"), "c4 should be in c3's lane").toHaveCount(1);
      await expect(stackOf(page, "c3").locator("#card-c4"), "c4 should be in a stack of its own").toHaveCount(0);
      await expect(stackOf(page, "c4").locator("#card-c3"), "c3 should not be in c4's stack").toHaveCount(0);
    },
  },
  {
    poster: "s3",
    project: "/work/till",
    source: "copy",
    lands: async (page: Page) => {
      await expect(boardOf(page, "c3").locator("#card-c4"), "c4 should not be in c3's lane").toHaveCount(0);
      await expect(
        boardOf(page, "c4").locator('[data-part="project"]'),
        "c4's lane should be the till lane",
      ).toHaveText("/work/till");
    },
  },
  {
    poster: "s9",
    project: "/work/cafe",
    source: "theme",
    before: async (page: Page) => {
      await expect(
        page.locator('[data-piece="board"]').filter({ has: page.locator('[data-part="project"]', { hasText: "/work/cafe" }) }),
        "no lane headed /work/cafe should be shown before c4, so that c4's lane is one coming back",
      ).toHaveCount(0);
    },
    lands: async (page: Page) => {
      await expect(boardOf(page, "c3").locator("#card-c4"), "c4 should not be in c3's lane").toHaveCount(0);
      await expect(
        boardOf(page, "c4").locator('[data-part="project"]'),
        "c4's lane should be the cafe lane",
      ).toHaveText("/work/cafe");
    },
  },
];

for (const { poster, project, source, before, lands } of rows) {
  test(`a card from ${poster} of ${project} from ${source} leaves the cursor in the field being typed in`, async ({
    page,
    request,
  }) => {
    server = await startServer();
    servers.push(server);
    await post(request, "s9", "/work/cafe", "flags", "Keep the flag?"); // c1
    const answered = await request.post(`${server.url}/api/cards/c1/answer`, {
      headers: { "Docket-Page": "reader" },
      data: { answer: "yes" },
    });
    expect(answered.status(), "answering c1 should succeed").toBe(200);
    const sent = await request.post(`${server.url}/api/sessions/s9/send`, {
      headers: { "Docket-Page": "reader" },
    });
    expect(sent.status(), "sending s9's stack should succeed").toBe(200);
    await post(request, "s1", "/work/shop", "build", "Which port?"); // c2
    await post(request, "s1", "/work/shop", "deploy", "Which host?"); // c3
    await page.clock.install();
    await page.goto(`${server.url}/`);
    await expect(page.locator("#card-c3")).toContainText("Which host?");
    await page.locator("#card-c3 textarea").click();
    await page.keyboard.type("use the old host");
    await expect(page.locator("#card-c3 textarea")).toHaveValue("use the old host");

    await page.evaluate(() => {
      const card = document.getElementById("card-c3")!;
      const kept = [card, card.closest('[data-piece="stack"]')!, card.closest('[data-piece="board"]')!];
      kept.forEach((element, index) => ((element as any).__kept = index));
    });

    await before?.(page);
    await post(request, poster, project, source, "Which branch?"); // c4
    await page.clock.runFor(1500);
    await expect(page.locator("#card-c4")).toContainText("Which branch?");

    await lands(page);
    const kept = await page.evaluate(() => {
      const card = document.getElementById("card-c3")!;
      return [card, card.closest('[data-piece="stack"]')!, card.closest('[data-piece="board"]')!].map(
        (element) => (element as any).__kept,
      );
    });
    expect(kept, "c3's card, stack and lane should be the elements they were before c4 came").toEqual([0, 1, 2]);

    await expect(page.locator("#card-c3 textarea")).toBeFocused();
    await expect(page.locator("#card-c3 textarea")).toHaveValue("use the old host");
    await expect(page.locator("#card-c4 textarea")).toHaveValue("");
  });
}

test("a card from an earlier session of the same lane leaves the cursor in the field being typed in", async ({
  page,
  request,
}) => {
  server = await startServer();
  servers.push(server);
  await post(request, "s0", "/work/shop", "build", "Which port?"); // c1
  const answered = await request.post(`${server.url}/api/cards/c1/answer`, {
    headers: { "Docket-Page": "reader" },
    data: { answer: "yes" },
  });
  expect(answered.status(), "answering c1 should succeed").toBe(200);
  const sent = await request.post(`${server.url}/api/sessions/s0/send`, {
    headers: { "Docket-Page": "reader" },
  });
  expect(sent.status(), "sending s0's stack should succeed").toBe(200);
  await post(request, "s1", "/work/shop", "deploy", "Which host?"); // c2
  await page.clock.install();
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c2")).toContainText("Which host?");
  await page.locator("#card-c2 textarea").click();
  await page.keyboard.type("use the old host");
  await expect(page.locator("#card-c2 textarea")).toHaveValue("use the old host");

  await page.evaluate(() => {
    const card = document.getElementById("card-c2")!;
    const kept = [card, card.closest('[data-piece="stack"]')!];
    kept.forEach((element, index) => ((element as any).__kept = index));
  });

  await post(request, "s0", "/work/shop", "build", "Which branch?"); // c3
  await page.clock.runFor(1500);
  await expect(page.locator("#card-c3")).toContainText("Which branch?");

  await expect(boardOf(page, "c2").locator("#card-c3"), "c3 should be in c2's lane").toHaveCount(1);
  await expect(stackOf(page, "c2").locator("#card-c3"), "c3 should be in a stack of its own").toHaveCount(0);
  expect(await precedes(page, "card-c2", "card-c3"), "c3's stack should sit below c2's").toBe(true);
  const kept = await page.evaluate(() => {
    const card = document.getElementById("card-c2")!;
    return [card, card.closest('[data-piece="stack"]')!].map((element) => (element as any).__kept);
  });
  expect(kept, "c2's card and stack should be the elements they were before c3 came").toEqual([0, 1]);

  await expect(page.locator("#card-c2 textarea")).toBeFocused();
  await expect(page.locator("#card-c2 textarea")).toHaveValue("use the old host");
  await expect(page.locator("#card-c3 textarea")).toHaveValue("");

  await test.step("an answered card is redrawn while the owner types in another", async () => {
    const answered3 = await request.post(`${server.url}/api/cards/c3/answer`, {
      headers: { "Docket-Page": "reader" },
      data: { answer: "yes" },
    });
    expect(answered3.status(), "answering c3 should succeed").toBe(200);

    await expect(page.locator("#card-c3"), "c3 should be answered with a pick").toHaveAttribute("data-state", "answered, picked");
    await expect(page.locator("#card-c3 .option-picked"), "c3 should show yes as its picked answer").toHaveText("yes (suggested) ✓");
    await expect(page.locator("#card-c2 textarea"), "c2's field should hold what was typed").toHaveValue("use the old host");
  });
});
