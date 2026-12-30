// That what comes and goes while the page is open leaves you typing and keeps
// what is shown in place, and that a modal tells you when the thread you type in
// is withdrawn. The cases: the Elm and Go tests of threads.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";
import { keyList, reportForm } from "../helpers/screen";
import { session } from "../helpers/session";
import {
  answerElsewhere, fields, landingLabel, mark, markOf, markWithAround, marksWithAround, modal, notSentLine, pick,
  pickedOption, precedes, projectName, projectsLeftToRight, projectWith, removedLines, sendElsewhere,
  sourceIn, sourcesTopToBottom, sourceWith, stack, stacksTopToBottom, stackWith, thread, threadIn, threadsOnOrTypedIn,
  threadsTopToBottom, typedText, underProject, waitingFlags, whileOn, whileOpen, whilePickAnswered,
} from "./you";

let server: Server;
const servers: Server[] = [];

async function start() {
  server = await startServer();
  servers.push(server);
}

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

// Asks one yes or no question of a session, and returns the thread's id.
async function ask(id: string, project: string, source: string, question: string, briefing = "the next step") {
  const [asked] = await session(server.url, id, project).asks(
    [{ question, options: ["yes", "no"], why: "It is the simplest." }],
    { source, briefing },
  );
  return asked;
}

const fieldOf = (page: Page, question: string) => fields(thread(page, question));

// The question of the thread you type in while the others come and go.
const typedIn = "Which host?";

type Ahead = [session: string, project: string, source: string, question: string];

// Starts a new docket, asks what is ahead and then what s3 asks, and loads the
// page. Returns the ids of the threads ahead.
async function loadWithHostAfter(page: Page, ahead: Ahead[]) {
  await start();
  const ids: string[] = [];
  for (const [id, project, source, question] of ahead) ids.push(await ask(id, project, source, question));
  await ask("s3", "/work/shop", "deploy", typedIn);
  await page.goto(`${server.url}/`);
  await expect(thread(page, typedIn)).toContainText(typedIn);
  return ids;
}

// Types in s3's field, leaves the cursor after "the old" and counts the field's blurs from then on.
async function typeInHost(page: Page) {
  const field = fieldOf(page, typedIn);
  await field.click();
  await page.keyboard.type("the old host");
  for (let i = 0; i < " host".length; i++) await page.keyboard.press("ArrowLeft");
  await expect(field).toHaveValue("the old host");
  await field.evaluate((field) => {
    (window as any).__blurs = 0;
    field.addEventListener("blur", () => (window as any).__blurs++);
  });
}

// The blur count tells that the field has not lost the focus at any moment,
// which the focus at the end would not.
async function expectNeverBlurred(page: Page) {
  const blurs = await page.evaluate(() => (window as any).__blurs);
  expect(blurs, `the field of "${typedIn}" should not have lost the focus at any moment`).toBe(0);
  await expect(fieldOf(page, typedIn), `the field of "${typedIn}" should have the focus`).toBeFocused();
}

// Holds the page's requests for an update while the changes are made, so that
// one update brings them all.
async function inOneUpdate(page: Page, changes: () => Promise<void>) {
  const updateRequests = /\/api\/snapshot/;
  let release = () => {};
  const held = new Promise<void>((done) => (release = done));
  await page.route(updateRequests, async (route) => {
    await held;
    await route.continue();
  });
  await changes();
  release();
  await page.clock.runFor(1500);
  await page.unroute(updateRequests);
}

const newQuestion = "Which branch?";

// A session asks while the page is open, and the thread is shown. Returns its id.
async function arrives(page: Page, id: string, project: string, source: string, question: string) {
  const asked = await ask(id, project, source, question);
  await page.clock.runFor(1500);
  await expect(thread(page, question)).toContainText(question);
  return asked;
}

// The elements of the thread you type in are kept, not rebuilt: the keys on
// projects, stacks and threads are what keep them and the focus, and no Elm
// test can read a key.
async function expectStillTyping(page: Page, arrived: string) {
  expect(
    await marksWithAround(thread(page, typedIn)),
    `"${typedIn}", its stack and its project should be the elements they were before "${arrived}" came`,
  ).toEqual([0, 1, 2]);
  await expect(fieldOf(page, typedIn)).toBeFocused();
  await expect(fieldOf(page, typedIn)).toHaveValue("use the old host");
  await expect(fieldOf(page, arrived)).toHaveValue("");
}

test("you keep typing while threads come and go", async ({ page }) => {
  await start();
  const flag = await ask("s9", "/work/cafe", "flags", "Keep the flag?");
  await answerElsewhere(server.url, flag, "yes");
  await sendElsewhere(server.url, "s9");
  const title = await ask("s0", "/work/shop", "build", "Which title?");
  await answerElsewhere(server.url, title, "yes");
  await sendElsewhere(server.url, "s0");
  const port = await ask("s1", "/work/shop", "build", "Which port?");
  await ask("s1", "/work/shop", "deploy", typedIn);
  await page.clock.install();
  await page.goto(`${server.url}/`);
  const host = thread(page, typedIn);
  await expect(host).toContainText(typedIn);
  await fields(host).click();
  await page.keyboard.type("use the old host");
  await expect(fields(host)).toHaveValue("use the old host");
  await markWithAround(host);

  // Each arrival also says where it landed. Where a project lands among projects
  // is the next test's.
  const branch = thread(page, newQuestion);
  const branchId = await arrives(page, "s1", "/work/shop", "build", newQuestion);

  await expect(
    threadIn(sourceIn(stackWith(host), "build"), newQuestion),
    `"${newQuestion}" should be in a new build source at the end of the stack of "${typedIn}"`,
  ).toHaveCount(1);
  expect(
    await precedes(host, branch),
    `"${newQuestion}" should sit below "${typedIn}", under build again at the stack's end`,
  ).toBe(true);
  await expectStillTyping(page, newQuestion);

  await test.step("another session of your project asks, and its stack opens apart from yours", async () => {
    const linter = "Which linter?";
    await arrives(page, "s2", "/work/shop", "lint", linter);

    await expect(threadIn(projectWith(host), linter), `"${linter}" should be in the project of "${typedIn}"`).toHaveCount(1);
    await expect(threadIn(stackWith(host), linter), `"${linter}" should be in a stack of its own`).toHaveCount(0);
    await expect(
      threadIn(stackWith(thread(page, linter)), typedIn),
      `"${typedIn}" should not be in the stack of "${linter}"`,
    ).toHaveCount(0);
    await expectStillTyping(page, linter);
  });

  await test.step("a session of a new project asks, and its thread shows under that project", async () => {
    const wording = "Which wording?";
    await arrives(page, "s3", "/work/till", "copy", wording);

    await expect(threadIn(projectWith(host), wording), `"${wording}" should not be in the project of "${typedIn}"`).toHaveCount(
      0,
    );
    await expect(
      projectName(projectWith(thread(page, wording))),
      `"${wording}" should be under /work/till`,
    ).toHaveText("/work/till");
    await expectStillTyping(page, wording);
  });

  await test.step("a session of a project that had gone asks, and the project comes back", async () => {
    const theme = "Which theme?";
    await expect(
      underProject(page, "/work/cafe"),
      `/work/cafe should not be shown before "${theme}", so that its project is one coming back`,
    ).toHaveCount(0);

    await arrives(page, "s9", "/work/cafe", "theme", theme);

    await expect(threadIn(projectWith(host), theme), `"${theme}" should not be in the project of "${typedIn}"`).toHaveCount(0);
    await expect(projectName(projectWith(thread(page, theme))), `"${theme}" should be under /work/cafe`).toHaveText(
      "/work/cafe",
    );
    await expectStillTyping(page, theme);
  });

  const folder = "Which folder?";
  let folderId = "";
  await test.step("an earlier session asks again, and its stack opens below yours", async () => {
    folderId = await arrives(page, "s0", "/work/shop", "build", folder);

    await expect(threadIn(projectWith(host), folder), `"${folder}" should be in the project of "${typedIn}"`).toHaveCount(1);
    await expect(threadIn(stackWith(host), folder), `"${folder}" should be in a stack of its own`).toHaveCount(0);
    expect(await precedes(host, thread(page, folder)), `the stack of "${folder}" should sit below that of "${typedIn}"`).toBe(
      true,
    );
    await expectStillTyping(page, folder);
  });

  await test.step("an answered thread is redrawn while you type in another", async () => {
    await answerElsewhere(server.url, folderId, "yes");
    await page.clock.runFor(1500);

    await expect(whilePickAnswered(thread(page, folder)), `"${folder}" should be answered with a pick`).toHaveCount(1);
    await expect(pickedOption(thread(page, folder)), `"${folder}" should show yes as its picked answer`).toHaveText(
      "yes (suggested) ✓",
    );
    await expect(fields(host), `the field of "${typedIn}" should hold what was typed`).toHaveValue("use the old host");
  });

  await test.step("another source's thread is withdrawn while you type", async () => {
    const field = fields(host);
    await field.fill("80");
    await mark(branch, 3);

    await session(server.url, "s1", "/work/shop").withdraws(port);
    await page.clock.runFor(1500);

    await expect(thread(page, "Which port?"), `"Which port?" should be gone from the page`).toHaveCount(0);
    await expect(field, `the field of "${typedIn}" should keep the focus`).toBeFocused();
    await expect(field, `the field of "${typedIn}" should keep its words`).toHaveValue("80");
    await page.keyboard.type("80");
    await expect(field, `typing more should append to the field of "${typedIn}"`).toHaveValue("8080");
    expect(
      [...(await marksWithAround(host)), await markOf(branch)],
      `"${typedIn}", its stack, its project and "${newQuestion}" should be the elements they were before "Which port?" went`,
    ).toEqual([0, 1, 2, 3]);
  });

  await test.step("the thread that opened your source is withdrawn while you type", async () => {
    const remote = "Which remote?";
    await arrives(page, "s1", "/work/shop", "build", remote);
    await expect(
      threadIn(sourceWith(branch), remote),
      `"${remote}" should have joined the source "${newQuestion}" opened`,
    ).toHaveCount(1);
    const field = fieldOf(page, remote);
    await field.click();
    await page.keyboard.type("main");
    await expect(field).toHaveValue("main");

    await session(server.url, "s1", "/work/shop").withdraws(branchId);
    await page.clock.runFor(1500);

    await expect(branch, `"${newQuestion}" should be gone from the page`).toHaveCount(0);
    await expect(field, `the field of "${remote}" should keep the focus`).toBeFocused();
    await expect(field, `the field of "${remote}" should keep its words`).toHaveValue("main");
    await page.keyboard.type("line");
    await expect(field, `typing more should append to the field of "${remote}"`).toHaveValue("mainline");
  });

  // From here on you type in the field of s3 of /work/shop, which asked after
  // what is ahead of it, and each step takes a docket and a page load of its
  // own, but for the one that says a stack comes back.
  const first = "Which port?";
  const second = "Which socket?";

  async function twoNeighboursGo(what: string, one: [string, string, string], two: [string, string, string]) {
    await test.step(`${what} ahead of the thread you type in go in one update`, async () => {
      const [firstId, secondId] = await loadWithHostAfter(page, [
        [...one, first],
        [...two, second],
      ]);
      const host = thread(page, typedIn);
      expect(await precedes(thread(page, first), host), `"${first}" should be ahead of "${typedIn}"`).toBe(true);
      expect(await precedes(thread(page, second), host), `"${second}" should be ahead of "${typedIn}"`).toBe(true);
      await typeInHost(page);

      await inOneUpdate(page, async () => {
        await session(server.url, one[0], one[1]).withdraws(firstId);
        await session(server.url, two[0], two[1]).withdraws(secondId);
      });

      await expect(thread(page, first), `"${first}" should be gone from the page`).toHaveCount(0);
      await expect(thread(page, second), `"${second}" should be gone from the page`).toHaveCount(0);
      await expectNeverBlurred(page);
      await page.keyboard.type("a");
      await expect(fields(host), "a letter should land at the cursor").toHaveValue("the olda host");
      await expect(whileOpen(host), `"${typedIn}" should still be open`).toHaveCount(1);
    });
  }

  await twoNeighboursGo("two threads of your source", ["s3", "/work/shop", "deploy"], ["s3", "/work/shop", "deploy"]);
  await twoNeighboursGo("two sources of your stack", ["s3", "/work/shop", "build"], ["s3", "/work/shop", "lint"]);
  await twoNeighboursGo("two projects", ["s1", "/work/cafe", "build"], ["s2", "/work/till", "build"]);

  await test.step("the waiting flag goes together with a source", async () => {
    const [ahead] = await loadWithHostAfter(page, [["s3", "/work/shop", "build", first]]);
    const asking = session(server.url, "s3", "/work/shop");
    await asking.waits("permission prompt");
    await page.clock.runFor(1500);
    await expect(waitingFlags(page), "s3 should be flagged as waiting").toHaveCount(1);
    await typeInHost(page);

    await inOneUpdate(page, async () => {
      await asking.goesBusy();
      await asking.withdraws(ahead);
    });

    await expect(waitingFlags(page), "the flag should be gone").toHaveCount(0);
    await expect(thread(page, first), `"${first}" should be gone from the page`).toHaveCount(0);
    await expectNeverBlurred(page);
  });

  await test.step("your own Send lands while you type", async () => {
    await loadWithHostAfter(page, [
      ["s3", "/work/shop", "deploy", first],
      ["s3", "/work/shop", "deploy", second],
    ]);
    const sends = /\/send$/;
    let confirm = () => {};
    const held = new Promise<void>((done) => (confirm = done));
    await page.route(sends, async (route) => {
      await held;
      await route.continue();
    });
    await page.keyboard.press("j");
    await page.keyboard.press("j");
    await expect(whileOn(thread(page, first))).toHaveCount(1);
    await page.keyboard.press("a");
    await expect(whileOn(thread(page, second))).toHaveCount(1);
    await page.keyboard.press("a");
    await expect(whileOn(thread(page, typedIn))).toHaveCount(1);
    await page.keyboard.press("Shift+S");
    await typeInHost(page);
    await expect(thread(page, first), `"${first}" should be on the page until the send is confirmed`).toHaveCount(1);

    confirm();
    await page.clock.runFor(1500);

    await expect(thread(page, first), `"${first}" should be gone from the page`).toHaveCount(0);
    await expect(thread(page, second), `"${second}" should be gone from the page`).toHaveCount(0);
    await expectNeverBlurred(page);
    await page.unroute(sends);
  });

  await twoNeighboursGo("two stacks of your project", ["s1", "/work/shop", "build"], ["s2", "/work/shop", "build"]);

  // Goes on from the page the two stacks left: what they asked is gone and you
  // are typing in s3's field.
  await test.step("a stack that went comes back", async () => {
    await ask("s1", "/work/shop", "build", newQuestion);
    await page.clock.runFor(1500);

    await expect(thread(page, newQuestion), `"${newQuestion}" should be shown`).toContainText(newQuestion);
    expect(
      await precedes(thread(page, typedIn), thread(page, newQuestion)),
      `"${newQuestion}" should be shown below "${typedIn}"`,
    ).toBe(true);
    await expectNeverBlurred(page);
  });

  await test.step("a heading line that goes ahead", async () => {
    // /api/snapshot is served whole, with s3 as a session docket started, so that
    // no rex and no claude is run.
    let landed = true;
    await page.route(/\/api\/snapshot/, async (route) => {
      const url = new URL(route.request().url());
      url.search = "";
      const headers = route.request().headers();
      delete headers["if-none-match"];
      const response = await route.fetch({ url: url.toString(), headers });
      const served = await response.json();
      for (const s of served.sessions.filter((s: { session: string }) => s.session === "s3")) {
        Object.assign(s, { firstPrompt: "fix the flaky test" }, landed ? { landNote: "landed", closable: true } : {});
      }
      await route.fulfill({ response, json: served });
    });
    await loadWithHostAfter(page, [
      ["s1", "/work/shop", "build", first],
      ["s2", "/work/shop", "build", second],
    ]);
    const label = landingLabel(stackWith(thread(page, typedIn)));
    await expect(label, "s3's stack should say it has landed").toHaveText("landed");
    await typeInHost(page);

    landed = false;
    // Any change makes /api/snapshot new, so that the page takes the next one.
    await ask("s9", "/work/cafe", "build", newQuestion);
    await page.clock.runFor(1500);

    await expect(label, "the land label should be gone").toHaveCount(0);
    await expectNeverBlurred(page);
    await page.keyboard.type("a");
    await expect(fieldOf(page, typedIn), "a letter should land at the cursor").toHaveValue("the olda host");
    await page.unrouteAll({ behavior: "wait" });
  });

  await test.step("a removed stack ahead goes", async () => {
    await loadWithHostAfter(page, [
      ["s1", "/work/shop", "build", first],
      ["s2", "/work/shop", "build", second],
    ]);
    let deliver = () => {};
    const delivered = new Promise<void>((done) => (deliver = done));
    await page.route("**/api/sessions/*/remove", async (route) => {
      await delivered;
      await route.continue();
    });
    for (const question of [first, second]) {
      // The stack is found by its thread, which goes at Yes.
      const going = stackWith(thread(page, question));
      await going.getByRole("button", { name: "Remove", exact: true }).click();
      await going.getByRole("button", { name: "Yes", exact: true }).click();
      await expect(thread(page, question)).toHaveCount(0);
    }
    const removed = removedLines(page);
    await expect(removed, "both stacks should be lines").toHaveText([/^Removed s1/, /^Removed s2/]);
    await typeInHost(page);

    await inOneUpdate(page, async () => {
      deliver();
      await expect(notSentLine(removed), "docket should have both removes").toHaveCount(0);
      // A line stays until an update past its remove.
      await ask("s9", "/work/cafe", "build", newQuestion);
    });

    await expect(removed, "both lines should be gone").toHaveCount(0);
    await expectNeverBlurred(page);
    await page.keyboard.type("a");
    await expect(fieldOf(page, typedIn), "a letter should land at the cursor").toHaveValue("the olda host");
    await page.unrouteAll({ behavior: "wait" });
  });
});

async function sendStack(page: Page, id: string, question: string) {
  await pick(thread(page, question), "yes (suggested)");
  await stack(page, id).getByRole("button", { name: "Send 1 answer" }).click();
  await expect(thread(page, question)).toHaveCount(0);
}

async function shown(page: Page, question: string) {
  await expect(thread(page, question)).toContainText(question);
}

test("what arrives while the page is open goes after what is shown", { tag: "@long" }, async ({ page }) => {
  // The page opens with s2 of /work/till and s5 of /work/shop answered and
  // sent, and s1 of /work/shop holding two threads of two sources.
  await start();
  const step = (id: string, project: string, question: string, source: string) =>
    ask(id, project, source, question, `the ${source} step: ${question}`);
  await step("s2", "/work/till", "Which title?", "copy");
  await step("s5", "/work/shop", "Which tag?", "release");
  await step("s1", "/work/shop", "Which port?", "build");
  await step("s1", "/work/shop", "Which host?", "deploy");
  await page.goto(`${server.url}/`);
  await sendStack(page, "s2", "Which title?");
  await sendStack(page, "s5", "Which tag?");
  await page.goto(`${server.url}/`);
  await expect(thread(page, "Which port?")).toContainText("Which port?");
  await expect(thread(page, "Which title?")).toHaveCount(0);
  await expect(thread(page, "Which tag?")).toHaveCount(0);
  await page.setViewportSize({ width: 1920, height: 900 });

  // A real page, polling, lays each arrival out after what is shown, so the
  // thread you are answering does not move.
  await test.step("a project that comes back opens right of the project shown", async () => {
    await step("s2", "/work/till", "Which subtitle?", "copy");
    await shown(page, "Which subtitle?");

    expect(await projectsLeftToRight(page)).toEqual(["/work/shop", "/work/till"]);
  });

  // /api/snapshot lists s2 of /work/till first, as the first session that asked, so
  // only the shown order puts its project after /work/shop and /work/cafe.
  await test.step("a project that comes back again opens after every project shown", async () => {
    await sendStack(page, "s2", "Which subtitle?");
    await expect(underProject(page, "/work/till")).toHaveCount(0);
    await step("s4", "/work/cafe", "Keep the flag?", "flags");
    await shown(page, "Keep the flag?");

    await step("s2", "/work/till", "Which heading?", "copy");
    await shown(page, "Which heading?");

    expect(await projectsLeftToRight(page)).toEqual(["/work/shop", "/work/cafe", "/work/till"]);
  });

  await test.step("a stack opens below every stack shown in its project", async () => {
    await step("s5", "/work/shop", "Which tag now?", "release");
    await shown(page, "Which tag now?");

    expect(await stacksTopToBottom(underProject(page, "/work/shop"))).toEqual(["s1", "s5"]);
  });

  await test.step("a thread of an earlier source opens below every thread shown in its stack", async () => {
    await step("s1", "/work/shop", "Which branch?", "build");
    await shown(page, "Which branch?");

    const s1 = stack(page, "s1");
    expect(await threadsTopToBottom(s1)).toEqual(["Which port?", "Which host?", "Which branch?"]);
    expect(await sourcesTopToBottom(s1)).toEqual(["build", "deploy", "build"]);
  });
});

// Types into a thread's field, as your keys do.
async function typeIn(page: Page, question: string, words: string) {
  await fieldOf(page, question).click();
  await page.keyboard.type(words);
  await expect(fieldOf(page, question)).toHaveValue(words);
}

test("a modal tells you when the thread you type in is withdrawn", async ({ page }) => {
  await start();
  const asking = session(server.url, "s1", "/work/shop");
  const [host] = await asking.asks(
    ["Which host?", "Which port?", "Which branch?"].map((question) => ({
      question,
      options: ["yes", "no"],
      why: "It is the simplest.",
    })),
    { source: "deploy" },
  );
  await page.goto(`${server.url}/`);
  await typeIn(page, "Which host?", "the old host");

  await asking.withdraws(host);

  await expect(modal(page)).toContainText("This thread was withdrawn while you were typing");
  await expect(modal(page)).toContainText("Which host?");
  await expect(modal(page)).toContainText("the old host");

  // Only a browser shows that what you typed can be selected, that nothing
  // behind the modal is reached by the keys, Tab included, that Enter and Space
  // do not press its OK button, and that a tap on OK closes it.
  await test.step("the typed text can be selected", async () => {
    const box = (await typedText(modal(page)).boundingBox())!;
    await page.mouse.click(box.x + 20, box.y + box.height / 2, { clickCount: 3 });
    expect((await page.evaluate(() => getSelection()!.toString())).trim()).toBe("the old host");
  });

  await test.step("keys do nothing while it is open", async () => {
    for (const key of ["j", "a", "?", "Tab", "Enter", "Space", "Tab", "Enter", "Space"]) await page.keyboard.press(key);

    await expect(modal(page)).toBeVisible();
    await expect(threadsOnOrTypedIn(page)).toHaveCount(0);
    await expect(thread(page, "Which host?"), "the withdrawn thread should be gone from the page").toHaveCount(0);
    await expect(whileOpen(thread(page, "Which port?"))).toHaveCount(1);
    await expect(keyList(page)).toHaveCount(0);
    await expect(reportForm(page)).toHaveCount(0);
  });

  await test.step("a tap on OK closes it and j puts you on a thread again", async () => {
    await modal(page).getByRole("button", { name: "OK" }).click();

    await expect(modal(page)).toHaveCount(0);
    await page.keyboard.press("j");
    await page.keyboard.press("j");
    await expect(whileOn(thread(page, "Which port?"))).toHaveCount(1);
  });
});
