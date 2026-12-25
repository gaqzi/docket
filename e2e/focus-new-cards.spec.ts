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
// The step "an answered card is redrawn while the owner types in another"
// alone proves that when c9 is answered through the API, c9 shows the answer
// it was given and c4's field still holds what the owner typed.
// The step after it, "another source's card is withdrawn while the owner
// types", alone proves that when s1 withdraws c3, of a source ahead of c4's in
// the same stack, c3 goes, c4's field keeps the focus and its words and takes
// more, and c4's card, stack and lane and c5's card are not rebuilt.
// The step after that, "the card that opened the field's source group is
// withdrawn while the owner types", alone proves that when c10 has joined c5's
// group and s1 withdraws c5, c5 goes and c10's field keeps the focus and its
// words and takes more.
// The steps after it have the owner typing in c3's field, which s3 of
// /work/shop posted after what is ahead of it, and each takes a server and a
// page load of its own, but for the last. Each alone proves that the field has
// not lost the focus at any moment, which its blur listener tells, since the
// focus at the end would not. The four "two neighbours ahead go in one board
// update" steps say so for two cards of one source, two sources, two lanes and
// two stacks, where the field also keeps its words and cursor, takes a letter
// there and c3 stays open. The one for two stacks runs after the other three
// and the next two steps: one says so when the waiting flag goes with the
// source behind it, the other when the owner's own Send takes the two cards
// ahead. The last, "a stack that went comes back", goes on from the page the two
// stacks left and says so when one of them returns, which is shown below c3.
// Two more, each with a server and a page load of its own, say the same for
// what docket's own stacks add ahead of c3: "a heading line that goes ahead",
// when s3's stack loses its land label and "Close tab" in one board update, and
// "a removed stack ahead goes", when the lines "Removed s1" and "Removed s2"
// of two stacks ahead go in one.
// The keyed lists are what move or keep the field, and no Elm test can see that.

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

// Withdraws the session's cards.
async function withdraw(request: APIRequestContext, session: string, ...cards: string[]) {
  const withdrawn = await request.post(`${server.url}/api/sessions/${session}/withdraw`, { data: { cards } });
  expect(withdrawn.status(), `${session} withdrawing ${cards.join(" and ")} should succeed`).toBe(200);
}

async function setState(request: APIRequestContext, session: string, state: object) {
  const set = await request.post(`${server.url}/api/sessions/${session}/state`, { data: state });
  expect(set.status(), `setting ${session}'s state should succeed`).toBe(200);
}

type Ahead = [session: string, project: string, source: string];

// Starts a new server, posts the cards ahead and then s3's c3, and loads the
// page. What beforeC3 does comes between the two.
async function loadWithC3After(
  page: Page,
  request: APIRequestContext,
  ahead: Ahead[],
  beforeC3: () => Promise<void> = async () => {},
) {
  server = await startServer();
  servers.push(server);
  for (const [session, project, source] of ahead) await post(request, session, project, source, "Which port?");
  await beforeC3();
  await post(request, "s3", "/work/shop", "deploy", "Which host?");
  await page.goto(`${server.url}/`);
  await expect(page.locator("#card-c3")).toContainText("Which host?");
}

const field3 = (page: Page) => page.locator("#card-c3 textarea");

// Types in c3's field, leaves the cursor after "the old" and counts the field's blurs from then on.
async function typeInC3(page: Page) {
  await field3(page).click();
  await page.keyboard.type("the old host");
  for (let i = 0; i < " host".length; i++) await page.keyboard.press("ArrowLeft");
  await expect(field3(page)).toHaveValue("the old host");
  await field3(page).evaluate((field) => {
    (window as any).__blurs = 0;
    field.addEventListener("blur", () => (window as any).__blurs++);
  });
}

async function expectNeverBlurred(page: Page) {
  const blurs = await page.evaluate(() => (window as any).__blurs);
  expect(blurs, "c3's field should not have lost the focus at any moment").toBe(0);
  await expect(field3(page), "c3's field should have the focus").toBeFocused();
}

// Holds the page's board requests while the changes are made, so that one update brings them all.
async function inOneUpdate(page: Page, changes: () => Promise<void>) {
  const boardRequests = /\/api\/board/;
  let release = () => {};
  const held = new Promise<void>((done) => (release = done));
  await page.route(boardRequests, async (route) => {
    await held;
    await route.continue();
  });
  await changes();
  release();
  await page.clock.runFor(1500);
  await page.unroute(boardRequests);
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

  await test.step("another source's card is withdrawn while the owner types", async () => {
    const field = page.locator("#card-c4 textarea");
    await field.fill("80");
    await page.evaluate(() => ((document.getElementById("card-c5") as any).__kept = 3));

    const withdrawn = await request.post(`${server.url}/api/sessions/s1/withdraw`, { data: { cards: ["c3"] } });
    expect(withdrawn.status(), "s1 withdrawing c3 should succeed").toBe(200);
    await page.clock.runFor(1500);

    await expect(page.locator("#card-c3"), "c3 should be gone from the page").toHaveCount(0);
    await expect(field, "c4's field should keep the focus").toBeFocused();
    await expect(field, "c4's field should keep its words").toHaveValue("80");
    await page.keyboard.type("80");
    await expect(field, "typing more should append to c4's field").toHaveValue("8080");
    const kept = await page.evaluate(() => {
      const typedIn = document.getElementById("card-c4")!;
      return [
        typedIn,
        typedIn.closest('[data-piece="stack"]')!,
        typedIn.closest('[data-piece="board"]')!,
        document.getElementById("card-c5")!,
      ].map((element) => (element as any).__kept);
    });
    expect(kept, "c4's card, stack and lane and c5's card should be the elements they were before c3 went").toEqual([
      0, 1, 2, 3,
    ]);
  });

  await test.step("the card that opened the field's source group is withdrawn while the owner types", async () => {
    await arrives(page, request, "s1", "/work/shop", "build", "c10");
    await expect(
      page.locator('[data-part="source"]').filter({ has: page.locator("#card-c5") }).locator("#card-c10"),
      "c10 should have joined the source group c5 opened",
    ).toHaveCount(1);
    const field = page.locator("#card-c10 textarea");
    await field.click();
    await page.keyboard.type("main");
    await expect(field).toHaveValue("main");

    const withdrawn = await request.post(`${server.url}/api/sessions/s1/withdraw`, { data: { cards: ["c5"] } });
    expect(withdrawn.status(), "s1 withdrawing c5 should succeed").toBe(200);
    await page.clock.runFor(1500);

    await expect(page.locator("#card-c5"), "c5 should be gone from the page").toHaveCount(0);
    await expect(field, "c10's field should keep the focus").toBeFocused();
    await expect(field, "c10's field should keep its words").toHaveValue("main");
    await page.keyboard.type("line");
    await expect(field, "typing more should append to c10's field").toHaveValue("mainline");
  });

  async function twoNeighboursGo(ahead: string, c1: Ahead, c2: Ahead) {
    await test.step(`two neighbours ahead go in one board update: two ${ahead}`, async () => {
      await loadWithC3After(page, request, [c1, c2]);
      expect(await precedes(page, "card-c1", "card-c3"), "c1 should be ahead of c3").toBe(true);
      expect(await precedes(page, "card-c2", "card-c3"), "c2 should be ahead of c3").toBe(true);
      await typeInC3(page);

      await inOneUpdate(page, async () => {
        await withdraw(request, c1[0], "c1");
        await withdraw(request, c2[0], "c2");
      });

      await expect(page.locator("#card-c1"), "c1 should be gone from the page").toHaveCount(0);
      await expect(page.locator("#card-c2"), "c2 should be gone from the page").toHaveCount(0);
      await expectNeverBlurred(page);
      await page.keyboard.type("a");
      await expect(field3(page), "a letter should land at the cursor").toHaveValue("the olda host");
      await expect(page.locator("#card-c3"), "c3 should still be open").toHaveAttribute("data-state", "open");
    });
  }

  await twoNeighboursGo("cards of c3's source", ["s3", "/work/shop", "deploy"], ["s3", "/work/shop", "deploy"]);
  await twoNeighboursGo("sources of c3's stack", ["s3", "/work/shop", "build"], ["s3", "/work/shop", "lint"]);
  await twoNeighboursGo("lanes", ["s1", "/work/cafe", "build"], ["s2", "/work/till", "build"]);

  await test.step("the waiting flag goes together with a source", async () => {
    // A card withdrawn before the load takes the id c2, so that c3 is c3 here too.
    await loadWithC3After(page, request, [["s3", "/work/shop", "build"]], async () => {
      await post(request, "s9", "/work/shop", "spare", "Which title?");
      await withdraw(request, "s9", "c2");
    });
    await setState(request, "s3", { status: "waiting", waitingFor: "permission prompt", project: "/work/shop" });
    await page.clock.runFor(1500);
    await expect(page.locator('[data-part="waiting"]'), "s3 should be flagged as waiting").toHaveCount(1);
    await typeInC3(page);

    await inOneUpdate(page, async () => {
      await setState(request, "s3", { status: "busy", project: "/work/shop" });
      await withdraw(request, "s3", "c1");
    });

    await expect(page.locator('[data-part="waiting"]'), "the flag should be gone").toHaveCount(0);
    await expect(page.locator("#card-c1"), "c1 should be gone from the page").toHaveCount(0);
    await expectNeverBlurred(page);
  });

  await test.step("the owner's own Send lands while they type", async () => {
    await loadWithC3After(page, request, [
      ["s3", "/work/shop", "deploy"],
      ["s3", "/work/shop", "deploy"],
    ]);
    const sends = /\/send$/;
    let confirm = () => {};
    const held = new Promise<void>((done) => (confirm = done));
    await page.route(sends, async (route) => {
      await held;
      await route.continue();
    });
    await page.keyboard.press("j");
    await expect(page.locator("#card-c1")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("a");
    await expect(page.locator("#card-c2")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("a");
    await expect(page.locator("#card-c3")).toHaveAttribute("data-place", "focused");
    await page.keyboard.press("Shift+S");
    await typeInC3(page);
    await expect(page.locator("#card-c1"), "c1 should be on the page until the send is confirmed").toHaveCount(1);

    confirm();
    await page.clock.runFor(1500);

    await expect(page.locator("#card-c1"), "c1 should be gone from the page").toHaveCount(0);
    await expect(page.locator("#card-c2"), "c2 should be gone from the page").toHaveCount(0);
    await expectNeverBlurred(page);
    await page.unroute(sends);
  });

  await twoNeighboursGo("stacks of c3's lane", ["s1", "/work/shop", "build"], ["s2", "/work/shop", "build"]);

  // Goes on from the page the two stacks left: c1 and c2 are gone and the owner is typing in c3's field.
  await test.step("a stack that went comes back", async () => {
    await post(request, "s1", "/work/shop", "build", newQuestion);
    await page.clock.runFor(1500);

    await expect(page.locator("#card-c4"), "c4 should be shown").toContainText(newQuestion);
    expect(await precedes(page, "card-c3", "card-c4"), "c4 should be shown below c3").toBe(true);
    await expectNeverBlurred(page);
  });

  await test.step("a heading line that goes ahead", async () => {
    // The board is served whole, with s3 as a session docket started, so that
    // no rex and no claude is run.
    let landed = true;
    await page.route(/\/api\/board/, async (route) => {
      const url = new URL(route.request().url());
      url.search = "";
      const headers = route.request().headers();
      delete headers["if-none-match"];
      const response = await route.fetch({ url: url.toString(), headers });
      const board = await response.json();
      for (const s of board.sessions.filter((s: { session: string }) => s.session === "s3")) {
        Object.assign(s, { firstPrompt: "fix the flaky test" }, landed ? { landNote: "landed", closable: true } : {});
      }
      await route.fulfill({ response, json: board });
    });
    await loadWithC3After(page, request, [
      ["s1", "/work/shop", "build"],
      ["s2", "/work/shop", "build"],
    ]);
    const label = stackOf(page, "c3").locator('[data-part="landing"]');
    const close = stackOf(page, "c3").getByRole("button", { name: "Close tab", exact: true });
    await expect(label, "s3's stack should say it has landed").toHaveText("landed");
    await expect(close, "s3's stack should offer Close tab").toHaveCount(1);
    await typeInC3(page);

    landed = false;
    // Any change moves the board on, so that the page takes the next one.
    await post(request, "s9", "/work/cafe", "build", newQuestion);
    await page.clock.runFor(1500);

    await expect(label, "the land label should be gone").toHaveCount(0);
    await expect(close, "Close tab should be gone").toHaveCount(0);
    await expectNeverBlurred(page);
    await page.keyboard.type("a");
    await expect(field3(page), "a letter should land at the cursor").toHaveValue("the olda host");
    await page.unrouteAll({ behavior: "wait" });
  });

  await test.step("a removed stack ahead goes", async () => {
    await loadWithC3After(page, request, [
      ["s1", "/work/shop", "build"],
      ["s2", "/work/shop", "build"],
    ]);
    let deliver = () => {};
    const delivered = new Promise<void>((done) => (deliver = done));
    await page.route("**/api/sessions/*/remove", async (route) => {
      await delivered;
      await route.continue();
    });
    for (const card of ["c1", "c2"]) {
      // The stack is found by its card, which goes at Yes.
      const stack = stackOf(page, card);
      await stack.getByRole("button", { name: "Remove", exact: true }).click();
      await stack.getByRole("button", { name: "Yes", exact: true }).click();
      await expect(page.locator(`#card-${card}`)).toHaveCount(0);
    }
    const removed = page.locator('[data-part="removed"]');
    await expect(removed, "both stacks should be lines").toHaveText([/^Removed s1/, /^Removed s2/]);
    await typeInC3(page);

    await inOneUpdate(page, async () => {
      deliver();
      await expect(removed.locator('[data-part="unsent"]'), "docket should have both removes").toHaveCount(0);
      // A line stays until a board past its remove.
      await post(request, "s9", "/work/cafe", "build", newQuestion);
    });

    await expect(removed, "both lines should be gone").toHaveCount(0);
    await expectNeverBlurred(page);
    await page.keyboard.type("a");
    await expect(field3(page), "a letter should land at the cursor").toHaveValue("the olda host");
    await page.unrouteAll({ behavior: "wait" });
  });
});
