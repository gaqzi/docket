// Browser test of typing while new cards arrive: the answer field the owner
// types in keeps the focus and its words, whichever way a new card lands,
// below it in its stack, as a new stack in its lane, in a new lane, in a lane
// coming back for a project that posted before, or as a stack coming back for
// an earlier session of the same lane. One page takes the five cards one after
// another. Each case also says where the new card landed and that the elements
// of the card being typed in were kept, not rebuilt: the keys on lanes, stacks
// and cards are what keep them, and no Elm test can read a key, so this spec
// alone proves it. Which lane, stack and source group a board's cards are
// grouped into is tested in web/tests/MainTest.elm. The card ids are the ones
// the server gives in post order: c1 and c2 are sent before the page loads,
// the owner types in c4, and c5 to c9 arrive. Lanes may come in any order, so
// no case says where a lane stands among lanes.
// The last step, "an answered card is redrawn while the owner types in
// another", alone proves that when c9 is answered through the API, c9 shows
// the answer it was given and c4's field still holds what the owner typed.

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
      kind: "story",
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

const newQuestion = "Which branch?";

async function answerAndSend(request: APIRequestContext, session: string, card: string) {
  const answered = await request.post(`${server.url}/api/cards/${card}/answer`, {
    headers: { "Docket-Page": "reader" },
    data: { answer: "yes" },
  });
  expect(answered.status(), `answering ${card} should succeed`).toBe(200);
  const sent = await request.post(`${server.url}/api/sessions/${session}/send`, {
    headers: { "Docket-Page": "reader" },
  });
  expect(sent.status(), `sending ${session}'s stack should succeed`).toBe(200);
}

// Marks c4's card, stack and lane, so that a later look tells whether they are the same elements.
const markKept = (page: Page) =>
  page.evaluate(() => {
    const card = document.getElementById("card-c4")!;
    const kept = [card, card.closest('[data-piece="stack"]')!, card.closest('[data-piece="board"]')!];
    kept.forEach((element, index) => ((element as any).__kept = index));
  });

async function arrives(
  page: Page,
  request: APIRequestContext,
  session: string,
  project: string,
  source: string,
  card: string,
) {
  await post(request, session, project, source, newQuestion);
  await page.clock.runFor(1500);
  await expect(page.locator(`#card-${card}`)).toContainText(newQuestion);
}

async function expectStillTyping(page: Page, card: string) {
  const kept = await page.evaluate(() => {
    const typedIn = document.getElementById("card-c4")!;
    return [typedIn, typedIn.closest('[data-piece="stack"]')!, typedIn.closest('[data-piece="board"]')!].map(
      (element) => (element as any).__kept,
    );
  });
  expect(kept, `c4's card, stack and lane should be the elements they were before ${card} came`).toEqual([0, 1, 2]);
  await expect(page.locator("#card-c4 textarea")).toBeFocused();
  await expect(page.locator("#card-c4 textarea")).toHaveValue("use the old host");
  await expect(page.locator(`#card-${card} textarea`)).toHaveValue("");
}

test("a card from s1 of /work/shop leaves the cursor in the field being typed in", async ({ page, request }) => {
  server = await startServer();
  servers.push(server);
  await post(request, "s9", "/work/cafe", "flags", "Keep the flag?"); // c1
  await answerAndSend(request, "s9", "c1");
  await post(request, "s0", "/work/shop", "build", "Which title?"); // c2
  await answerAndSend(request, "s0", "c2");
  await post(request, "s1", "/work/shop", "build", "Which port?"); // c3
  await post(request, "s1", "/work/shop", "deploy", "Which host?"); // c4
  await page.clock.install();
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c4")).toContainText("Which host?");
  await page.locator("#card-c4 textarea").click();
  await page.keyboard.type("use the old host");
  await expect(page.locator("#card-c4 textarea")).toHaveValue("use the old host");
  await markKept(page);

  await arrives(page, request, "s1", "/work/shop", "build", "c5");

  await expect(
    stackOf(page, "c4").locator('[data-part="source"]').filter({ hasText: "build" }).locator("#card-c5"),
    "c5 should be in a new build source group at the end of c4's stack",
  ).toHaveCount(1);
  expect(await precedes(page, "card-c4", "card-c5"), "c5 should sit below c4, in a new build group at the stack's end").toBe(true);
  await expectStillTyping(page, "c5");

  await test.step("s2 of /work/shop", async () => {
    await arrives(page, request, "s2", "/work/shop", "lint", "c6");

    await expect(boardOf(page, "c4").locator("#card-c6"), "c6 should be in c4's lane").toHaveCount(1);
    await expect(stackOf(page, "c4").locator("#card-c6"), "c6 should be in a stack of its own").toHaveCount(0);
    await expect(stackOf(page, "c6").locator("#card-c4"), "c4 should not be in c6's stack").toHaveCount(0);
    await expectStillTyping(page, "c6");
  });

  await test.step("s3 of /work/till", async () => {
    await arrives(page, request, "s3", "/work/till", "copy", "c7");

    await expect(boardOf(page, "c4").locator("#card-c7"), "c7 should not be in c4's lane").toHaveCount(0);
    await expect(boardOf(page, "c7").locator('[data-part="project"]'), "c7's lane should be the till lane").toHaveText(
      "/work/till",
    );
    await expectStillTyping(page, "c7");
  });

  await test.step("s9 of /work/cafe", async () => {
    await expect(
      page.locator('[data-piece="board"]').filter({ has: page.locator('[data-part="project"]', { hasText: "/work/cafe" }) }),
      "no lane headed /work/cafe should be shown before c8, so that c8's lane is one coming back",
    ).toHaveCount(0);

    await arrives(page, request, "s9", "/work/cafe", "theme", "c8");

    await expect(boardOf(page, "c4").locator("#card-c8"), "c8 should not be in c4's lane").toHaveCount(0);
    await expect(boardOf(page, "c8").locator('[data-part="project"]'), "c8's lane should be the cafe lane").toHaveText(
      "/work/cafe",
    );
    await expectStillTyping(page, "c8");
  });

  await test.step("an earlier session of the same lane", async () => {
    await arrives(page, request, "s0", "/work/shop", "build", "c9");

    await expect(boardOf(page, "c4").locator("#card-c9"), "c9 should be in c4's lane").toHaveCount(1);
    await expect(stackOf(page, "c4").locator("#card-c9"), "c9 should be in a stack of its own").toHaveCount(0);
    expect(await precedes(page, "card-c4", "card-c9"), "c9's stack should sit below c4's").toBe(true);
    await expectStillTyping(page, "c9");
  });

  await test.step("an answered card is redrawn while the owner types in another", async () => {
    const answered9 = await request.post(`${server.url}/api/cards/c9/answer`, {
      headers: { "Docket-Page": "reader" },
      data: { answer: "yes" },
    });
    expect(answered9.status(), "answering c9 should succeed").toBe(200);
    await page.clock.runFor(1500);

    await expect(page.locator("#card-c9"), "c9 should be answered with a pick").toHaveAttribute("data-state", "answered, picked");
    await expect(page.locator("#card-c9 .option-picked"), "c9 should show yes as its picked answer").toHaveText("yes (suggested) ✓");
    await expect(page.locator("#card-c4 textarea"), "c4's field should hold what was typed").toHaveValue("use the old host");
  });
});
