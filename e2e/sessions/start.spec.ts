// That a session you start from the page runs in one Rex tab and is shown once
// it reports in, through a refusal, a lost reply, a reload and a restart, with
// your cursor and text left yours.
// The cases: the Elm and Go tests of sessions.

import { test, expect } from "@playwright/test";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { loseReply, outOfReach } from "../helpers/connection";
import { restartServer, Server, startServer } from "../helpers/docket";
import { rexCalls, rexStandIn } from "../helpers/rex";
import { frames, sectionLinks, startForm } from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { keptChanges, putChanges } from "../state/you";
import { detailToggle, stacksUnder, thread, underProject, whileOn, whileOpen } from "../threads/you";
import { projectInWork, sessionNames } from "../work/you";
import { firstPromptOn, restOf } from "./you";

const prompt = "/workflow:majordomo fix the flaky test";

let tmp: string;
let workspace: string;
let rexDir: string;
let flags: string[];
let log: string;
let server: Server;

test.beforeEach(async () => {
  tmp = mkdtempSync(join(tmpdir(), "docket-start-"));
  workspace = join(tmp, "workspace");
  mkdirSync(join(workspace, "docket"), { recursive: true });
  // What the stand-in rex records is all the test sees of rex: no test runs rex
  // or claude.
  rexDir = join(tmp, "rex");
  const rex = rexStandIn(rexDir);
  // The stand-in direnv, which only a project with an .envrc has run.
  const direnv = resolve("internal/server/testdata/direnv");
  flags = ["-rex", rex, "-workspace", workspace, "-direnv", direnv];
  // Outside the server's own directory, which stop removes, so that a restarted
  // server reads it.
  log = join(tmp, "log.jsonl");
  server = await startServer(flags, log);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

async function restart() {
  const { url } = server;
  server.stop();
  await expect
    .poll(
      () =>
        fetch(`${url}/app.js`).then(
          () => "up",
          () => "down",
        ),
      { message: "the first server should free its port" },
    )
    .toBe("down");
  server = await restartServer(url, flags, log);
}

test("you start a session, and see it once it reports in", { tag: "@long" }, async ({
  page,
}) => {
  const opener = page.getByRole("button", { name: /^Start a session/ });
  const form = startForm(page);
  const project = form.getByRole("radio", { name: "docket", exact: true });
  const auto = form.getByRole("radio", { name: "auto", exact: true });
  const bypass = form.getByRole("radio", { name: "bypassPermissions", exact: true });
  const model = form.getByRole("combobox", { name: "Model", exact: true });
  const firstPrompt = form.getByRole("textbox", { name: "First prompt" });
  const submit = form.getByRole("button", { name: "Start", exact: true });
  const label = sessionNames(projectInWork(page, "docket"));
  const stack = stacksUnder(underProject(page, join(workspace, "docket")));
  // The file claude writes while it runs, which the stand-in does not.
  const running = () =>
    writeSessionFile(server.sessions, {
      pid: process.pid,
      sessionId: "s-claude-1",
      name: "Fix the flaky test",
      cwd: join(workspace, "docket"),
    });
  const claude = (id: string) => session(server.url, id, join(workspace, "docket"));
  let tabLabel = "";
  let reachAgain: () => Promise<void>;
  // The mode of the machine docket runs on, which the test cannot set.
  const { mode } = (await (await fetch(`${server.url}/api/projects`)).json()) as { mode: string };
  expect(["auto", "bypassPermissions"], "GET /api/projects should give the mode of this machine").toContain(mode);
  const chosen = form.getByRole("radio", { name: mode, exact: true });

  const expectFrozen = async () => {
    for (const control of [project, auto, bypass, model, firstPrompt, submit]) {
      await expect(control).toBeDisabled();
    }
    await expect(model).toHaveValue("opus");
    await expect(project).toBeChecked();
    await expect(chosen).toBeChecked();
    await expect(firstPrompt).toHaveValue(prompt);
    await expect(form).toContainText("Not sent yet");
  };

  await test.step("you open the form, and your cursor is in its first field", async () => {
    await page.goto(`${server.url}/`);

    await opener.click();

    await expect(project).toBeFocused();
    await expect(chosen).toBeChecked();
  });

  await test.step("you press Start, rex cannot open the tab, and the form says why with your text still yours to edit", async () => {
    writeFileSync(join(rexDir, "fail-window"), "Error: no server is running\n");
    await project.check();
    await firstPrompt.fill(prompt);
    await expect(model).toHaveValue("sonnet");
    await model.selectOption("Opus");

    await submit.click();

    await expect(form).toContainText("rex could not open the tab: Error: no server is running");
    await expect(firstPrompt).toHaveValue(prompt);
    for (const control of [project, auto, bypass, firstPrompt, submit]) {
      await expect(control).toBeEnabled();
    }
    await expect(form).not.toContainText("Not sent yet");
    await expect(model).toHaveValue("opus");
    rmSync(join(rexDir, "fail-window"));
    rmSync(join(rexDir, "calls"));
  });

  await test.step("you press Start, the reply is lost, and the form stays open and frozen", async () => {
    // The first attempt reaches docket and loses its reply; every later one
    // fails until docket is reached again.
    reachAgain = await outOfReach(page, "**/api/sessions/start");
    await loseReply(page, "**/api/sessions/start");

    await submit.click();

    await expectFrozen();
    await expect
      .poll(() => rexCalls(rexDir).length, { message: "the server should have got the start" })
      .toBe(3);
  });

  await test.step("you press Escape, the waiting form hides, and the button shows it again", async () => {
    await page.keyboard.press("Escape");

    await expect(form).toHaveCount(0);
    await expect(opener).toContainText("Not sent yet");

    await opener.click();

    await expectFrozen();
    await expect(opener).not.toContainText("Not sent yet");
  });

  await test.step("you open the frozen form over a thread, it takes your cursor, and the thread's keys leave the thread alone", async () => {
    const asked = thread(page, "Which port?");
    await session(server.url, "s-asking", "/work/shop").asks([
      { question: "Which port?", options: ["8080", "9090"], why: "Both are free." },
    ]);
    await expect(asked).toHaveCount(1);
    await page.keyboard.press("Escape");
    await expect(form).toHaveCount(0);
    await page.keyboard.press("j");
    await page.keyboard.press("j");
    await expect(whileOn(asked)).toHaveCount(1);

    await opener.click();

    await expect(form).toBeFocused();

    await page.keyboard.press("a");
    await page.keyboard.press("Escape");

    // The form is gone once the page has drawn what both keys did.
    await expect(form).toHaveCount(0);
    await expect(whileOpen(asked)).toHaveCount(1);
    await opener.click();
  });

  await test.step("you reload, and the waiting form stays hidden until you press the button", async () => {
    // The mark is drawn before the start is stored.
    await expect
      .poll(() => keptChanges(page), { message: "the start should be stored before the reload" })
      .toEqual([{ id: expect.any(String), start: { project: "docket", mode, model: "opus", prompt } }]);

    await page.reload();

    await expect(opener).toContainText("Not sent yet");
    await expect(form).toHaveCount(0);

    await opener.click();

    await expectFrozen();
  });

  await test.step("docket can be reached again, the form closes, and one Rex tab is open", async () => {
    await reachAgain();

    // The wait before the next attempt may have grown to several seconds.
    await expect(form).toHaveCount(0, { timeout: 15_000 });
    await expect(opener).not.toContainText("Not sent yet");
    await expect
      .poll(() => keptChanges(page), { message: "the confirmed start should leave storage" })
      .toEqual([]);
    const calls = rexCalls(rexDir);
    tabLabel = calls[2]?.[4] ?? "";
    expect(tabLabel, "the tab's name should be docket's tab label").toMatch(/^[a-z]+-[a-z]+-[0-9a-f]{4}$/);
    const sessionID = calls[2]?.[(calls[2]?.indexOf("--session-id") ?? -1) + 1] ?? "";
    expect(sessionID.slice(0, 4), "the session's id should begin with the four digits").toBe(
      tabLabel.slice(-4),
    );
    expect(calls, "rex should be asked for one tab in session docket").toEqual([
      ["ls", "--json"],
      ["window", "ls", "-s", "docket", "--json"],
      [
        "window",
        "new",
        "-s",
        "docket",
        tabLabel,
        "-c",
        join(workspace, "docket"),
        "--focus=false",
        "--json",
        "--env",
        "DOCKET_START_ON=1",
        "--env",
        `DOCKET_FIRST_PROMPT=${prompt}`,
        "--env",
        `DOCKET_TAB=${tabLabel}`,
        "--env",
        `DOCKET_URL=${server.url}/`,
        "--",
        "claude",
        "--permission-mode",
        mode,
        "--settings",
        '{"permissions":{"denyInsteadOfPrompting":true}}',
        "--session-id",
        sessionID,
        "--model",
        "opus",
        "-n",
        tabLabel,
      ],
    ]);
  });

  await test.step("your session reports in, and you see it under its project and its ask under started by docket", async () => {
    await claude("s-claude-1").reportsIn(tabLabel);

    running();
    await page.goto(`${server.url}/work`);

    await expect(label).toHaveText("Fix the flaky test");

    await claude("s-claude-1").asks(
      [{ question: "Which retry?", options: ["none", "one"], why: "A retry hides the flake." }],
      { source: "story-2", briefing: "the flaky test" },
    );
    await page.goto(`${server.url}/`);

    await expect(stack).toContainText("started by docket");
    await expect(stack).toContainText(prompt);
  });

  await test.step("docket restarts, and you still see the session", async () => {
    await restart();
    // The stopped server's sessions folder went with it.
    running();
    await page.reload();

    await expect(stack).toContainText("started by docket");
    await expect(stack).toContainText(prompt);
    await page.goto(`${server.url}/work`);
    await expect(label).toHaveText("Fix the flaky test");
    await page.goto(`${server.url}/`);
  });

  await test.step("you type into the emptied prompt and stay on that start, and Escape and the button bring the next", async () => {
    const first = { id: "other-tab:s1", start: { project: "docket", mode: "auto", prompt: "first text" } };
    const second = {
      id: "other-tab:s2",
      start: { project: "docket", mode: "bypassPermissions", prompt: "second long text here" },
    };
    // The page stored neither with a model, and holds a refused one on Sonnet.
    const secondHeld = [
      { ...second, start: { ...second.start, model: "sonnet" }, refused: expect.any(String) },
    ];
    const expectFirstHolding = async (text: string) => {
      await expect(firstPrompt).toHaveValue(text);
      await expect(project).toBeChecked();
      await expect(auto).toBeChecked();
      expect(await keptChanges(page), "the second refused start should stay stored").toEqual(secondHeld);
    };
    writeFileSync(join(rexDir, "fail-window"), "Error: no server is running\n");
    await putChanges(page, [first, second]);
    await page.reload();
    // Both are refused: the form takes the first back and storage keeps the second.
    await expect
      .poll(() => keptChanges(page), { message: "both starts should be refused" })
      .toEqual(secondHeld);
    await expectFirstHolding(first.start.prompt);

    await firstPrompt.click();
    await page.keyboard.press("End");
    for (let i = 0; i < first.start.prompt.length + 5; i++) {
      await page.keyboard.press("Backspace");
    }
    await page.keyboard.type("new prompt");

    await expectFirstHolding("new prompt");

    await page.keyboard.press("Control+a");
    await page.keyboard.press("Delete");
    await page.keyboard.type("another prompt");

    await expectFirstHolding("another prompt");

    await page.keyboard.press("Control+a");
    await page.keyboard.press("Delete");
    await page.keyboard.press("Escape");
    await expect(form).toHaveCount(0);
    await opener.click();

    await expect(firstPrompt).toHaveValue(second.start.prompt);
    await expect(project).toBeChecked();
    await expect(bypass).toBeChecked();
    await expect(form).toContainText("rex could not open the tab: Error: no server is running");
    await expect
      .poll(() => keptChanges(page), { message: "the start given back should leave storage" })
      .toEqual([]);
  });

  await test.step("you reload with a refused start stored, and the form opens on it without taking your cursor", async () => {
    const held = {
      id: "other-tab:s3",
      start: { project: "docket", mode: "auto", prompt: "held text" },
      // As of an .envrc that did not load, whose lines the form keeps.
      refused: "rex said no\nand again",
    };
    await putChanges(page, [held]);

    await page.reload();

    await expect(firstPrompt).toHaveValue(held.start.prompt);
    await expect(firstPrompt).toBeEnabled();
    await expect(form).toHaveText(/rex said no\nand again/, { useInnerText: true });
    await expect(auto).toBeChecked();
    await expect(project).toBeVisible();
    await expect(project).toBeChecked();
    await expect
      .poll(() => keptChanges(page), { message: "the start shown should leave storage" })
      .toEqual([]);
    // The page focuses in the frame after it asks; let any such frame pass.
    await frames(page, 2);
    expect(
      await page.evaluate(() => document.activeElement?.tagName),
      "no field should be focused when the form opens by itself",
    ).toBe("BODY");
  });

  await test.step("you see a long first prompt break its long words on a phone, folded and open", async () => {
    rmSync(join(rexDir, "fail-window"));
    await page.goto(`${server.url}/`);
    await opener.click();
    await project.check();
    await auto.check();
    await firstPrompt.fill(`${"x".repeat(300)}\n\n${"y".repeat(300)}`);
    await submit.click();
    await expect(form).toHaveCount(0);
    const tab =
      rexCalls(rexDir)
        .filter((call) => call[0] === "window" && call[1] === "new")
        .at(-1)?.[4] ?? "";
    await claude("s-claude-2").reportsIn(tab);
    await claude("s-claude-2").asks(
      [{ question: "Which width?", options: ["390", "360"], recommendation: "360", why: "It is the narrower one." }],
      { source: "story-3", briefing: "the long prompt" },
    );
    const long = firstPromptOn(page, "xxx");
    // Whether the page, or a part of the prompt, reaches past its room.
    const overflow = () =>
      long.evaluate((el) => {
        const room = document.documentElement.clientWidth;
        const parts = [el, ...el.querySelectorAll("*")].filter(
          (part) => part.getClientRects().length > 0,
        );
        return {
          page: document.documentElement.scrollWidth > room,
          pastTheWindow: parts.some((part) => part.getBoundingClientRect().right > room + 0.5),
          cut: parts.some((part) => part.clientWidth > 0 && part.scrollWidth > part.clientWidth),
        };
      });
    const fits = { page: false, pastTheWindow: false, cut: false };

    for (const width of [390, 360]) {
      await page.setViewportSize({ width, height: 800 });
      await expect(detailToggle(long), "the long prompt should be folded").toBeVisible();
      await expect(restOf(long)).toBeHidden();
      expect(await overflow(), `a folded prompt at ${width}`).toEqual(fits);

      await detailToggle(long).click();

      await expect(restOf(long)).toBeVisible();
      expect(await overflow(), `an open prompt at ${width}`).toEqual(fits);

      await detailToggle(long).click();
    }
  });
});

test("you start a session from a first prompt docket keeps ready", async ({ page }) => {
  mkdirSync(join(workspace, "shop"));
  const form = startForm(page);
  const preset = form.getByRole("combobox", { name: "Preset", exact: true });
  const project = form.getByRole("radio", { name: "docket", exact: true });
  const firstPrompt = form.getByRole("textbox", { name: "First prompt" });
  const ready =
    "/bjornstack:story-definition Review the open reports with the review-reports skill and define their stories with story-definition. Prepare them to be scheduled by docket.";

  await page.goto(`${server.url}/`);
  await page.getByRole("button", { name: /^Start a session/ }).click();
  await expect(project).toBeVisible();

  await expect(preset).toHaveValue("");

  await preset.selectOption("Review reports");

  await expect(firstPrompt).toHaveValue(ready);
  await expect(project).toBeChecked();
  await expect(preset).toHaveValue("");

  await form.getByRole("radio", { name: "auto", exact: true }).check();
  const sent = page.waitForRequest("**/api/sessions/start");
  await form.getByRole("button", { name: "Start", exact: true }).click();

  const start = (await sent).postDataJSON();
  expect(start, "the start that is sent").toEqual({ project: "docket", mode: "auto", model: "sonnet", prompt: ready });
  await expect(form).toHaveCount(0);
});

// Longer than the 10 s the page waits for a reply and the second more before it
// sends the start again, so that the try comes while the project loads.
const slowLoad = "echo load >>loads\nsleep 13\n";

test("you start a session in a project that is slow to load, and one tab opens once it has loaded", { tag: "@long" }, async ({
  page,
}) => {
  const project = join(workspace, "docket");
  for (const file of [".envrc", ".envrc.allowed"]) {
    writeFileSync(join(project, file), slowLoad);
  }
  const sent: (string | undefined)[] = [];
  page.on("request", (request) => {
    if (request.url().endsWith("/api/sessions/start")) {
      sent.push(request.headers()["docket-change"]);
    }
  });
  const form = startForm(page);
  const tabs = () => rexCalls(rexDir).filter((call) => call.includes("claude")).length;
  await page.goto(`${server.url}/`);
  await page.getByRole("button", { name: /^Start a session/ }).click();
  await form.getByRole("radio", { name: "docket", exact: true }).check();
  await form.getByRole("textbox", { name: "First prompt" }).fill(prompt);

  await form.getByRole("button", { name: "Start", exact: true }).click();

  await expect(form).toContainText("Not sent yet");
  expect(tabs(), "no tab should open before the load is done").toBe(0);
  await expect.poll(tabs, { timeout: 20_000, message: "the tab should open" }).toBe(1);
  await expect.poll(() => keptChanges(page), { message: "the start should be taken" }).toEqual([]);
  expect(sent.length, "the page should have sent the start again").toBeGreaterThan(1);
  expect(new Set(sent).size, "every try should carry the same change id").toBe(1);
  expect(readFileSync(join(project, "loads"), "utf8"), "the project should load once").toBe("load\n");
});

test("you start a session without direnv, to fix an .envrc that stops your starts", async ({ page }) => {
  const project = join(workspace, "docket");
  for (const file of [".envrc", ".envrc.allowed"]) {
    writeFileSync(join(project, file), "exit 1\n");
  }
  const form = startForm(page);
  const withoutDirenv = form.getByRole("checkbox", { name: "Start without direnv", exact: true });
  const submit = form.getByRole("button", { name: "Start", exact: true });
  const tabs = () => rexCalls(rexDir).filter((call) => call.includes("claude"));
  await page.goto(`${server.url}/`);
  await page.getByRole("button", { name: /^Start a session/ }).click();
  await form.getByRole("radio", { name: "docket", exact: true }).check();
  await form.getByRole("textbox", { name: "First prompt" }).fill(prompt);
  await expect(withoutDirenv).toHaveCount(0);

  await form.getByRole("button", { name: "Advanced" }).click();
  await withoutDirenv.check();
  await submit.click();

  await expect(form).toHaveCount(0);
  const opened = tabs();
  expect(opened, "one tab should open").toHaveLength(1);
  const command = opened[0].slice(opened[0].indexOf("--") + 1);
  expect(command[0], "the tab should run claude directly").toBe("claude");
});

test("you press Shift+N, and the start form opens with the cursor in it", async ({ page }) => {
  const form = startForm(page);
  await page.goto(`${server.url}/`);
  // A clicked section link keeps the browser's focus, and no field has the cursor.
  const threads = sectionLinks(page).first();
  await threads.click();
  await expect(threads).toBeFocused();
  await expect(form).toHaveCount(0);

  await page.keyboard.press("Shift+N");

  await expect(form).toBeVisible();
  await expect(form.getByRole("radio", { name: "docket", exact: true })).toBeFocused();
});
