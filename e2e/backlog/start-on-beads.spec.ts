// The browser test of starting a session on ticked beads, on a docket with a
// stand-in bd on PATH and a stand-in rex (-rex) in a workspace of its own
// (-workspace): it alone proves the wiring from the backlog's checkboxes,
// through the start form, to the tab rex is asked for, and back to the cleared
// ticks. It also proves what only a browser can: the start button stays in view
// under the bar however far the backlog is scrolled, a bead scrolled into view
// clears both, j and k work after a tick by mouse, and the form opened from a
// selection focuses its mode.
//
// The start's dropped connection is e2e/sessions/start.spec.ts's. The other cases
// of a selection are elm-test (web/tests) and go test (internal/server).

import { test, expect, Page } from "@playwright/test";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { barBottom } from "../helpers/screen";
import { rexCalls } from "../helpers/rex";
import { projectKnown } from "../helpers/project";

const prompt = "/bjornstack:story-definition define these";

const standIn = `#!/bin/sh
case "$*" in
"config get issue_prefix") cat .fixture/prefix ;;
"list --json --limit 0") cat .fixture/list.json ;;
"ready --json --limit 0") echo '[]' ;;
*) echo "unexpected bd call: $*" >&2; exit 2 ;;
esac
`;

const bead = (number: number, title: string, priority: number) => ({
  id: `al-${number}`,
  title,
  status: "open",
  priority,
  issue_type: "task",
});

// Enough beads under al-1 and al-2 to scroll well past a short window.
const beads = [
  bead(2, "Pick a font", 2),
  bead(1, "Fix the login", 1),
  ...Array.from({ length: 28 }, (_, i) => bead(i + 3, "A chore", 3)),
];

let tmp: string;
let alpha: string;
let rexDir: string;
let server: Server;

test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-selection-"));
  const bin = join(tmp, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "bd"), standIn);
  chmodSync(join(bin, "bd"), 0o755);
  const workspace = join(tmp, "workspace");
  alpha = join(workspace, "alpha");
  const fixture = join(alpha, ".fixture");
  mkdirSync(fixture, { recursive: true });
  writeFileSync(join(fixture, "prefix"), "al\n");
  writeFileSync(join(fixture, "list.json"), JSON.stringify(beads));
  rexDir = join(tmp, "rex");
  mkdirSync(rexDir);
  const rex = join(rexDir, "rex");
  symlinkSync(resolve("internal/server/testdata/rex"), rex);

  server = await startServer(["-rex", rex, "-workspace", workspace], undefined, {
    PATH: `${bin}:${process.env.PATH}`,
  });

  // An ask is how docket comes to know the project.
  const posted = await fetch(`${server.url}/api/asks`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      session: "s1",
      project: alpha,
      source: "story-1",
      kind: "story",
      briefing: "the login story",
      asks: [
        {
          question: "Which first?",
          options: ["Login", "Font"],
          recommendation: "Login",
          why: "It is quick.",
        },
      ],
    }),
  });
  expect(posted.status, "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

const row = (page: Page, id: string) =>
  page.locator('[data-part="bead"]').filter({
    has: page.locator('[data-part="id"]', { hasText: new RegExp(`^${id}$`) }),
  });

test("ticked beads start a session with the owner's prompt and their ids", async ({
  page,
  request,
}) => {
  const work = page.getByRole("button", { name: /^Start work on selected/ });
  const tick = (id: string) => page.getByRole("checkbox", { name: `Select ${id}`, exact: true });
  const form = page.locator('[data-piece="start-box"]');
  const auto = form.getByRole("radio", { name: "auto", exact: true });
  const firstPrompt = form.getByRole("textbox", { name: "First prompt" });

  const buttonBox = () =>
    work.evaluate((el) => {
      const { top, bottom } = el.getBoundingClientRect();
      return { top, bottom };
    });

  const expectClearOfButton = (id: string) =>
    expect
      .poll(
        async () => {
          const top = await row(page, id).evaluate((el) => el.getBoundingClientRect().top);
          const under = Math.max(await barBottom(page), (await buttonBox()).bottom);
          return top - under;
        },
        { message: `${id} should clear the bar and the button` },
      )
      .toBeGreaterThanOrEqual(-0.5);

  // The page reads only every 15 s.
  await projectKnown(request, server.url, "alpha");
  await page.setViewportSize({ width: 1000, height: 400 });
  await page.goto(`${server.url}/backlog`);

  await test.step("ticking beads enables the button and counts them", async () => {
    await expect(work).toHaveText("Start work on selected");
    await expect(work).toBeDisabled();
    // al-1 takes the bead focus, for j and k to move it from.
    await row(page, "al-1").locator('[data-part="title"]').click();
    await expect(row(page, "al-1")).toHaveAttribute("data-place", "focused");

    await tick("al-2").check();
    await tick("al-1").check();

    await expect(work).toHaveText("Start work on selected (2)");
    await expect(work).toBeEnabled();
  });

  await test.step("after ticking with the mouse, j and k still move the bead focus", async () => {
    // A key's jump can land after the press returns and undo a later scroll, so
    // each is waited for. From the end of the page only j's jump puts al-2 clear
    // of the button, and it leaves al-1 under it, so only k's puts al-1 clear.
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await page.keyboard.press("j");
    await expect(row(page, "al-2")).toHaveAttribute("data-place", "focused");
    await expectClearOfButton("al-2");
    await page.keyboard.press("k");
    await expect(row(page, "al-1")).toHaveAttribute("data-place", "focused");
    await expectClearOfButton("al-1");
  });

  await test.step("the button stays in view after scrolling", async () => {
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));

    await expect(row(page, "al-1")).not.toBeInViewport();
    await expect(work).toBeInViewport({ ratio: 1 });
    const bottom = await barBottom(page);
    expect((await buttonBox()).top, "the button should clear the bar").toBeGreaterThanOrEqual(
      bottom - 0.5,
    );
  });

  await test.step("a bead scrolled into view by j clears the bar and the button", async () => {
    await page.keyboard.press("j");

    await expect(row(page, "al-2")).toHaveAttribute("data-place", "focused");
    await expect(row(page, "al-2")).toBeInViewport({ ratio: 1 });
    await expectClearOfButton("al-2");
  });

  await test.step("the form opened from a selection focuses its mode", async () => {
    await work.click();

    await expect(auto).toBeFocused();
  });

  await test.step("the confirmed start opens a tab with the prompt and the ids, and clears the ticks", async () => {
    await firstPrompt.fill(prompt);
    await auto.check();

    await form.getByRole("button", { name: "Start", exact: true }).click();

    await expect(form).toHaveCount(0);
    const tabs = rexCalls(rexDir)
      .filter(([noun, verb]) => noun === "window" && verb === "new")
      .map((call) => ({
        directory: call[call.indexOf("-c") + 1],
        mode: call[call.indexOf("--permission-mode") + 1],
        env: call.filter((arg) => arg.startsWith("DOCKET_FIRST_PROMPT=")),
      }));
    expect(tabs, "rex should be asked for one tab in alpha").toEqual([
      {
        directory: alpha,
        mode: "auto",
        env: [`DOCKET_FIRST_PROMPT=${prompt}\n\nBeads: al-1, al-2`],
      },
    ]);
    await expect(tick("al-1")).not.toBeChecked();
    await expect(tick("al-2")).not.toBeChecked();
    await expect(work).toHaveText("Start work on selected");
    await expect(work).toBeDisabled();
  });
});
