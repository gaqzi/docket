// The browser test of the start form, on a docket with a stand-in rex (-rex) and
// a project folder of its own (-workspace): the form starts a claude session in
// a Rex tab, and the session is shown once it reports in. It alone proves a
// start end to end, from the form's project list to the tab rex is asked for;
// that rex's failure comes back onto the form with its text editable; that a
// start whose reply is lost keeps the form frozen, hidden by Escape or a reload,
// kept in the browser's storage, sent again and opens one tab; and that a
// session which reports in has its line under its project on the Work tab and,
// once it asks, a stack headed "started by docket" over its first prompt, both
// also after a server restart; and that keys held or typed into the emptied
// prompt of a refused start stay on that start, its project and mode, with the
// next refused one still stored until Escape and the button bring it; and that a
// reload with a refused start still stored opens the form on it; and that at 390
// and 360 pixels wide a long first prompt, folded and opened, breaks a long word
// and leaves the page no sideways scroll. It alone also
// proves where the focus is when the form opens: on the first field, on a frozen
// form itself, where a card's key leaves the board alone and Escape still hides
// the form, and left on the page when the form opens by itself at a load; only
// a browser has a focus. The stand-in's recorded arguments are all the test
// sees of rex: no test runs rex or claude.
//
// The other refusals, rex's other failures, the validation rules, the project
// list's rules, the log lines and a resend's reply are go tests
// (internal/server); the form's view states, what a reply does to the form, the
// waits between retries and when a first prompt is folded or stays open are
// elm-test (web/tests); the mod's report-in is
// mod/hooks/launch.test.tsx.

import { test, expect, Page } from "@playwright/test";
import {
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { restartServer, Server, startServer } from "../helpers/docket";
import { rexCalls } from "../helpers/rex";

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
  // The stand-in of the go tests, through a symlink as they run it: a script
  // written here and then executed could still be open for writing.
  rexDir = join(tmp, "rex");
  mkdirSync(rexDir);
  const rex = join(rexDir, "rex");
  symlinkSync(resolve("internal/server/testdata/rex"), rex);
  flags = ["-rex", rex, "-workspace", workspace];
  // Outside the server's own directory, which stop removes, so that a restarted
  // server reads it.
  log = join(tmp, "log.jsonl");
  server = await startServer(flags, log);
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// The changes the page keeps in its storage for after a reload.
const unsentIn = (page: Page) =>
  page.evaluate(() => JSON.parse(localStorage.getItem("docket.unsent") ?? "[]"));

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

test("a session started from the page runs in one tab and is shown once it reports in", async ({
  page,
  request,
}) => {
  const opener = page.getByRole("button", { name: /^Start a session/ });
  const form = page.locator('[data-piece="start-box"]');
  const project = form.getByRole("radio", { name: "docket", exact: true });
  const auto = form.getByRole("radio", { name: "auto", exact: true });
  const bypass = form.getByRole("radio", { name: "bypassPermissions", exact: true });
  const firstPrompt = form.getByRole("textbox", { name: "First prompt" });
  const submit = form.getByRole("button", { name: "Start", exact: true });
  const line = page
    .locator('[data-piece="work-project"]', {
      has: page.locator('[data-part="name"]', { hasText: /^docket$/ }),
    })
    .locator('[data-piece="work-session"]');
  const label = line.locator('[data-part="label"]');
  const stack = page
    .locator('[data-piece="board"]', {
      has: page.locator('[data-part="project"]', { hasText: join(workspace, "docket") }),
    })
    .locator('[data-piece="stack"]');
  // The session file claude writes while it runs, which the stand-in does not.
  const running = () =>
    writeFileSync(
      join(server.sessions, `${process.pid}.json`),
      JSON.stringify({
        pid: process.pid,
        sessionId: "s-claude-1",
        name: "Fix the flaky test",
        cwd: join(workspace, "docket"),
      }),
    );
  let token = "";

  const expectFrozen = async () => {
    for (const control of [project, auto, bypass, firstPrompt, submit]) {
      await expect(control).toBeDisabled();
    }
    await expect(project).toBeChecked();
    await expect(auto).toBeChecked();
    await expect(firstPrompt).toHaveValue(prompt);
    await expect(form).toContainText("Not sent yet");
  };

  await test.step("opening the form focuses its first field", async () => {
    await page.goto(`${server.url}/`);

    await opener.click();

    await expect(project).toBeFocused();
  });

  await test.step("a tab rex cannot open is refused on the form, which keeps the text editable", async () => {
    writeFileSync(join(rexDir, "fail-window"), "Error: no server is running\n");
    await project.check();
    await auto.check();
    await firstPrompt.fill(prompt);

    await submit.click();

    await expect(form).toContainText("rex could not open the tab: Error: no server is running");
    await expect(firstPrompt).toHaveValue(prompt);
    for (const control of [project, auto, bypass, firstPrompt, submit]) {
      await expect(control).toBeEnabled();
    }
    await expect(form).not.toContainText("Not sent yet");
    rmSync(join(rexDir, "fail-window"));
    rmSync(join(rexDir, "calls"));
  });

  await test.step("a start whose reply is lost leaves the form open and frozen", async () => {
    // The first attempt reaches the server and loses its reply; every later one
    // fails until the routes are removed.
    await page.context().route("**/api/sessions/start", (route) => route.abort());
    await page.context().route(
      "**/api/sessions/start",
      async (route) => {
        await route.fetch();
        await route.abort();
      },
      { times: 1 },
    );

    await submit.click();

    await expectFrozen();
    await expect
      .poll(() => rexCalls(rexDir).length, { message: "the server should have got the start" })
      .toBe(3);
  });

  await test.step("Escape hides the waiting form, and the button shows it again", async () => {
    await page.keyboard.press("Escape");

    await expect(form).toHaveCount(0);
    await expect(opener).toContainText("Not sent yet");

    await opener.click();

    await expectFrozen();
    await expect(opener).not.toContainText("Not sent yet");
  });

  await test.step("a frozen form takes the focus, so a card's key leaves the board alone", async () => {
    const card = page.locator("#card-c1");
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s-asking",
        project: "/work/shop",
        source: "story-1",
        kind: "story",
        briefing: "the next step",
        asks: [
          {
            question: "Which port?",
            options: ["8080", "9090"],
            recommendation: "8080",
            why: "Both are free.",
          },
        ],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
    await expect(card).toContainText("Which port?");
    await page.keyboard.press("Escape");
    await expect(form).toHaveCount(0);
    await page.keyboard.press("j");
    await expect(card).toHaveAttribute("data-place", "focused");

    await opener.click();

    await expect(form).toBeFocused();

    await page.keyboard.press("a");
    await page.keyboard.press("Escape");

    // The form is gone once the page has drawn what both keys did.
    await expect(form).toHaveCount(0);
    await expect(card).toHaveAttribute("data-state", "open");
    await opener.click();
  });

  await test.step("after a reload the waiting form is hidden until the button shows it", async () => {
    // The mark is drawn before the start is stored.
    await expect
      .poll(() => unsentIn(page), { message: "the start should be stored before the reload" })
      .toEqual([{ id: expect.any(String), start: { project: "docket", mode: "auto", prompt } }]);

    await page.reload();

    await expect(opener).toContainText("Not sent yet");
    await expect(form).toHaveCount(0);

    await opener.click();

    await expectFrozen();
  });

  await test.step("the page's retry closes the form, and one tab has been opened", async () => {
    await page.context().unroute("**/api/sessions/start");

    // The wait before the next attempt may have grown to several seconds.
    await expect(form).toHaveCount(0, { timeout: 15_000 });
    await expect(opener).not.toContainText("Not sent yet");
    await expect
      .poll(() => unsentIn(page), { message: "the confirmed start should leave storage" })
      .toEqual([]);
    const calls = rexCalls(rexDir);
    token = calls[2]?.[4] ?? "";
    expect(token, "the tab's name should be docket's token").toMatch(/^dk-[0-9a-f]{8}$/);
    expect(calls, "rex should be asked for one tab in session docket").toEqual([
      ["ls", "--json"],
      ["window", "ls", "-s", "docket", "--json"],
      [
        "window",
        "new",
        "-s",
        "docket",
        token,
        "-c",
        join(workspace, "docket"),
        "--focus=false",
        "--json",
        "--env",
        "DOCKET_START_ON=1",
        "--env",
        `DOCKET_FIRST_PROMPT=${prompt}`,
        "--env",
        `DOCKET_TAB=${token}`,
        "--env",
        `DOCKET_URL=${server.url}/`,
        "--",
        "claude",
        "--permission-mode",
        "auto",
        "--settings",
        '{"permissions":{"denyInsteadOfPrompting":true}}',
        "-n",
        token,
      ],
    ]);
  });

  await test.step("a session that reports in is shown under its project, and its ask under started by docket", async () => {
    const started = await request.post(`${server.url}/api/sessions/s-claude-1/started`, {
      data: { tab: token },
    });
    expect(started.status(), "POST .../started should succeed").toBe(200);

    running();
    await page.goto(`${server.url}/work`);

    await expect(label).toHaveText("Fix the flaky test");

    const asked = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s-claude-1",
        project: join(workspace, "docket"),
        source: "story-2",
        kind: "story",
        briefing: "the flaky test",
        asks: [
          {
            question: "Which retry?",
            options: ["none", "one"],
            recommendation: "none",
            why: "A retry hides the flake.",
          },
        ],
      },
    });
    expect(asked.status(), "POST /api/asks should succeed").toBe(200);
    await page.goto(`${server.url}/`);

    await expect(stack).toContainText("started by docket");
    await expect(stack).toContainText(prompt);
  });

  await test.step("the session is still shown after a server restart", async () => {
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

  await test.step("keys typed into an emptied prompt stay on its start, and Escape and the button bring the next", async () => {
    const first = { id: "other-tab:s1", start: { project: "docket", mode: "auto", prompt: "first text" } };
    const second = {
      id: "other-tab:s2",
      start: { project: "docket", mode: "bypassPermissions", prompt: "second long text here" },
    };
    const secondHeld = [{ ...second, refused: expect.any(String) }];
    const expectFirstHolding = async (text: string) => {
      await expect(firstPrompt).toHaveValue(text);
      await expect(project).toBeChecked();
      await expect(auto).toBeChecked();
      expect(await unsentIn(page), "the second refused start should stay stored").toEqual(secondHeld);
    };
    writeFileSync(join(rexDir, "fail-window"), "Error: no server is running\n");
    await page.evaluate(
      (starts) => localStorage.setItem("docket.unsent", JSON.stringify(starts)),
      [first, second],
    );
    await page.reload();
    // Both are refused: the form takes the first back and storage keeps the second.
    await expect
      .poll(() => unsentIn(page), { message: "both starts should be refused" })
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
      .poll(() => unsentIn(page), { message: "the start given back should leave storage" })
      .toEqual([]);
  });

  await test.step("a reload with a refused start stored opens the form on it and moves no focus", async () => {
    const held = {
      id: "other-tab:s3",
      start: { project: "docket", mode: "auto", prompt: "held text" },
      refused: "rex said no",
    };
    await page.evaluate(
      (starts) => localStorage.setItem("docket.unsent", JSON.stringify(starts)),
      [held],
    );

    await page.reload();

    await expect(firstPrompt).toHaveValue(held.start.prompt);
    await expect(firstPrompt).toBeEnabled();
    await expect(form).toContainText(held.refused);
    await expect(auto).toBeChecked();
    await expect(project).toBeVisible();
    await expect(project).toBeChecked();
    await expect
      .poll(() => unsentIn(page), { message: "the start shown should leave storage" })
      .toEqual([]);
    // The page focuses in the frame after it asks; let any such frame pass.
    await page.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
    );
    expect(
      await page.evaluate(() => document.activeElement?.tagName),
      "no field should be focused when the form opens by itself",
    ).toBe("BODY");
  });

  await test.step("a long first prompt breaks its long words on a phone, folded and open", async () => {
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
    const started = await request.post(`${server.url}/api/sessions/s-claude-2/started`, {
      data: { tab },
    });
    expect(started.status(), "POST .../started should succeed").toBe(200);
    const asked = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s-claude-2",
        project: join(workspace, "docket"),
        source: "story-3",
        kind: "story",
        briefing: "the long prompt",
        asks: [
          {
            question: "Which width?",
            options: ["390", "360"],
            recommendation: "360",
            why: "It is the narrower one.",
          },
        ],
      },
    });
    expect(asked.status(), "POST /api/asks should succeed").toBe(200);
    const long = page.locator('[data-part="first-prompt"]', { hasText: "xxx" });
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
      await expect(long.locator("summary"), "the long prompt should be folded").toBeVisible();
      await expect(long.locator('[data-part="rest"]')).toBeHidden();
      expect(await overflow(), `a folded prompt at ${width}`).toEqual(fits);

      await long.locator("summary").click();

      await expect(long.locator('[data-part="rest"]')).toBeVisible();
      expect(await overflow(), `an open prompt at ${width}`).toEqual(fits);

      await long.locator("summary").click();
    }
  });
});
