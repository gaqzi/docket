// The browser test of the link in a replaced session's mark, on a docket with a
// stand-in rex (-rex) and a project folder of its own (-workspace): a session
// docket started is landed, handed off and replaced, and its successor, whose
// stack starts below the window, reports in. It alone proves that pressing the
// successor in "replaced by s-claude-2", by click or by key, scrolls that stack
// into view, below the top bar, through a real page, and leaves the card the owner works in
// focused, and that this button is at least 44 px tall. Only a browser scrolls,
// has a focus and lays out. The stand-in's recorded
// arguments are all the test sees of rex: no test runs rex or claude.
//
// Which mark a stack shows, "ended", "replaced by" a token or a session, when it
// is a link and that the link asks for the scroll are elm-test (web/tests); the
// ended post, the replaced session's successor, the partial reply and a restart
// are go tests (internal/server, internal/board); the mod's post at session.end
// is mod/hooks/end.test.tsx.

import { test, expect } from "@playwright/test";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/screen";

const replaced = "s-claude-1";
const successor = "s-claude-2";
const working = "s-working";

// Short enough that the cards of one session push the next stack out of it.
test.use({ viewport: { width: 1280, height: 600 } });

let tmp: string;
let project: string;
let server: Server;

const logLines = () =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line));

test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-mark-"));
  const workspace = join(tmp, "workspace");
  project = join(workspace, "docket");
  mkdirSync(project, { recursive: true });
  // Through a symlink, as e2e/sessions/start.spec.ts runs the stand-in.
  const rexDir = join(tmp, "rex");
  mkdirSync(rexDir);
  const rex = join(rexDir, "rex");
  symlinkSync(resolve("internal/server/testdata/rex"), rex);
  server = await startServer(["-rex", rex, "-workspace", workspace]);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

test("following \"replaced by\" scrolls the successor's stack into view and keeps the focused card", async ({
  page,
  request,
}) => {
  const post = async (path: string, data: object, headers: Record<string, string> = {}) => {
    const posted = await request.post(`${server.url}${path}`, { headers, data });
    expect(posted.status(), `POST ${path} should succeed`).toBe(200);
    return posted.json();
  };
  const ask = (session: string, questions: string[]) =>
    post("/api/asks", {
      session,
      project,
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: questions.map((question) => ({
        question,
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      })),
    });

  // A session docket started, which reported in, was told to land and wrote its
  // hand-off, so that docket opens a successor and replaces it.
  const { token } = await post(
    "/api/sessions/start",
    { project: "docket", mode: "auto", prompt: "fix the flaky test" },
    { "Docket-Page": "setup", "Docket-Change": "setup:s1" },
  );
  await post(`/api/sessions/${replaced}/started`, { tab: token });
  await post(`/api/sessions/${replaced}/land`, {});
  const handOvers = join(dirname(server.log), "handovers");
  mkdirSync(handOvers, { recursive: true });
  writeFileSync(join(handOvers, `${replaced}.md`), "Carry on with the test.\nEND OF HANDOVER\n");
  // The server looks for the hand-off every 2 s.
  const replacedLine = () => logLines().find((line) => line.action === "session.replaced");
  await expect
    .poll(replacedLine, { message: "the session should be replaced", timeout: 10_000 })
    .toBeTruthy();
  // Posted before the successor reports in, so that these cards stand between
  // the two stacks. A session has a stack only while it has a thread, so the
  // replaced one asks too, after the card the owner will work in.
  await ask(working, ["Which port?", "Which title?", "Which name?", "Which colour?"]);
  await ask(replaced, ["Was the flag kept?"]);
  await post(`/api/sessions/${successor}/started`, { tab: replacedLine().data.tab });
  await ask(successor, ["Keep the flag?"]);

  const stackOf = (session: string) =>
    page.locator('[data-piece="stack"]').filter({
      has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
    });
  const mark = stackOf(replaced).locator('[data-part="session-mark"]');
  const link = mark.getByRole("button", { name: successor, exact: true });
  const successorTop = stackOf(successor).locator('[data-part="session"]');
  const card = page.locator("#card-c1");
  const expectOwnerStillOnCard = async () => {
    // The page focuses in the frame after it asks; let any such frame pass.
    await page.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
    );
    await expect(card).toHaveAttribute("data-place", "focused");
    await expect(stackOf(working).locator('[data-part="active-label"]')).toHaveText("active");
    await expect(stackOf(successor).locator('[data-part="active-label"]')).toHaveCount(0);
  };

  // toBeInViewport does not see that the fixed bar covers what is under it.
  const expectBelowTheBar = async () => {
    const bottom = await barBottom(page);
    expect((await successorTop.boundingBox())!.y, "the successor's stack should be below the bar").toBeGreaterThanOrEqual(bottom);
  };

  await page.goto(`${server.url}/`);
  await card.getByRole("button", { name: "yes (suggested)" }).focus();
  await expect(card).toHaveAttribute("data-place", "focused");

  await test.step("a click on the successor scrolls its stack into view", async () => {
    await expect(mark).toHaveText(`replaced by ${successor}`);
    await expect(successorTop).not.toBeInViewport();
    expect((await link.boundingBox())!.height, "the link as tall as Send").toBeGreaterThanOrEqual(44);

    await link.click();

    await expect(successorTop).toBeInViewport({ ratio: 1 });
    await expectBelowTheBar();
    await expectOwnerStillOnCard();
  });

  await test.step("Enter on the successor scrolls its stack into view", async () => {
    await page.evaluate(() => window.scrollTo(0, 0));
    await expect(successorTop).not.toBeInViewport();
    await link.focus();

    await page.keyboard.press("Enter");

    await expect(successorTop).toBeInViewport({ ratio: 1 });
    await expectBelowTheBar();
    await expectOwnerStillOnCard();
  });
});
