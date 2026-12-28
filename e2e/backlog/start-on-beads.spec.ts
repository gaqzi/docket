// That a session you start on the beads you ticked gets your prompt and their
// ids, and that the button stays in view while you scroll and move by key.
// The cases: the Elm and Go tests of backlog.

import { test, expect } from "@playwright/test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { bdStandIn, projectKnown, writeProject } from "../helpers/project";
import { rexCalls, rexStandIn } from "../helpers/rex";
import { barBottom, startForm } from "../helpers/screen";
import { session } from "../helpers/session";
import { bead as row, titleOf, whileOn } from "./you";

const prompt = "/bjornstack:story-definition define these";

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
  const env = bdStandIn(tmp);
  const workspace = join(tmp, "workspace");
  alpha = join(workspace, "alpha");
  writeProject(alpha, "al", beads);
  rexDir = join(tmp, "rex");

  server = await startServer(["-rex", rexStandIn(rexDir), "-workspace", workspace], undefined, env);

  // An ask is how docket comes to know the project.
  await session(server.url, "s1", alpha).asks([{ question: "Which first?", options: ["Login", "Font"] }], {
    briefing: "the login story",
  });
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

test("you start a session on the beads you ticked", async ({
  page,
  request,
}) => {
  const work = page.getByRole("button", { name: /^Start work on selected/ });
  const tick = (id: string) => page.getByRole("checkbox", { name: `Select ${id}`, exact: true });
  const form = startForm(page);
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

  await test.step("you tick beads, and the button counts them", async () => {
    await expect(work).toHaveText("Start work on selected");
    await expect(work).toBeDisabled();
    // al-1 takes the bead focus, for j and k to move it from.
    await titleOf(row(page, "al-1")).click();
    await expect(whileOn(row(page, "al-1"))).toHaveCount(1);

    await tick("al-2").check();
    await tick("al-1").check();

    await expect(work).toHaveText("Start work on selected (2)");
    await expect(work).toBeEnabled();
  });

  await test.step("you tick with the mouse, and j and k still move you", async () => {
    // A key's jump can land after the press returns and undo a later scroll, so
    // each is waited for. From the end of the page only j's jump puts al-2 clear
    // of the button, and it leaves al-1 under it, so only k's puts al-1 clear.
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await page.keyboard.press("j");
    await expect(whileOn(row(page, "al-2"))).toHaveCount(1);
    await expectClearOfButton("al-2");
    await page.keyboard.press("k");
    await expect(whileOn(row(page, "al-1"))).toHaveCount(1);
    await expectClearOfButton("al-1");
  });

  await test.step("you scroll down, and the button stays in view", async () => {
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));

    await expect(row(page, "al-1")).not.toBeInViewport();
    await expect(work).toBeInViewport({ ratio: 1 });
    const bottom = await barBottom(page);
    expect((await buttonBox()).top, "the button should clear the bar").toBeGreaterThanOrEqual(
      bottom - 0.5,
    );
  });

  await test.step("you press j, and see the bead clear of the bar and the button", async () => {
    await page.keyboard.press("j");

    await expect(whileOn(row(page, "al-2"))).toHaveCount(1);
    await expect(row(page, "al-2")).toBeInViewport({ ratio: 1 });
    await expectClearOfButton("al-2");
  });

  await test.step("you press the button, and the form has your focus on its mode", async () => {
    await work.click();

    await expect(auto).toBeFocused();
  });

  await test.step("you press Start, a tab opens with your prompt and the ids, and your ticks are cleared", async () => {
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
