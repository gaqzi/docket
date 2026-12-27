// The check that gathering each part's rules into its own file changes nothing
// on the page (dk-wlxd), run by hand and by no test, and deleted when the
// gathering is done.
//
// It builds docket from the commit BASE and from each side, a commit of
// STYLE_DIFF_COMMITS, takes the stylesheet each serves, and opens this tree's
// docket on a generated board. In each state, at each setting, it puts one
// stylesheet after another in place in the same page, so that the markup, the
// clock and the ids are the same for all, and compares every computed style of
// every element and then a picture with the base's.
//
// Pictured: what the window shows, with what the state brought up in it; the
// whole page in the guide, Work, Backlog and Feed; the board's whole length in
// the state "cards", with nothing forced or disabled.
//
// Playwright runs it through a config outside the tree. From the repo root,
// with web/app.js built:
//
//   cat >/tmp/style-diff.config.js <<EOF
//   module.exports = {
//     testDir: "$PWD/e2e", testMatch: "style-diff.ts", fullyParallel: true,
//     globalSetup: "$PWD/e2e/global-setup.ts", outputDir: "/tmp/style-diff-results",
//     timeout: 0, workers: 10, reporter: "list",
//   };
//   EOF
//   rm -rf /tmp/style-diff-out
//   STYLE_DIFF_OUT=/tmp/style-diff-out STYLE_DIFF_COMMITS="HEAD~1 HEAD" \
//     nix develop --command node_modules/.bin/playwright test -c /tmp/style-diff.config.js
//
// STYLE_DIFF_PRESSED="359 601 1600" takes the forced and disabled controls at
// those widths only.
//
// STYLE_DIFF_OUT gets one JSON file for each test: what it compared for each
// side, and which selectors of the stylesheet some element matched.

import { test, expect, APIRequestContext, BrowserContext, CDPSession, Page } from "@playwright/test";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";
import { Server, startServer } from "./server";
import { buildBoardF } from "./board-f";

const BASE = "8ffdcac0f25b87142de8004568792a1a2dbc2a29";
const root = resolve(__dirname, "..");
const out = process.env.STYLE_DIFF_OUT ?? "/tmp/style-diff-out";

// Each side of every width the stylesheet asks about, and one wide enough for
// two lanes.
// Raster shortcuts off, so that the same styles give the same pixels.
test.use({ launchOptions: { args: ["--disable-gpu", "--disable-features=Vulkan", "--disable-partial-raster", "--disable-skia-runtime-opts", "--disable-gpu-rasterization", "--disable-checker-imaging"] } });

const widths = [359, 360, 374, 375, 420, 421, 450, 451, 480, 481, 600, 601, 800, 801, 849, 850, 1159, 1160, 1600];
const schemes = ["light", "dark"] as const;
// "forced" has every control focused, ringed and hovered at once, "disabled"
// has every button and field disabled.
const variants = ["plain", "forced", "disabled"] as const;
// STYLE_DIFF_PRESSED names the widths at which forced and disabled are taken,
// every width when unset.
const pressedWidths = (process.env.STYLE_DIFF_PRESSED ?? "").split(/\s+/).filter(Boolean).map(Number);



// The base's stylesheet, and that of each side under check.
let before: string;
let after: { commit: string; css: string }[];

// STYLE_DIFF_COMMITS lists the sides: commits, or files of CSS. HEAD when unset.
const commits = (process.env.STYLE_DIFF_COMMITS ?? "HEAD").split(/\s+/).filter(Boolean);

// The stylesheet a docket built from commit serves.
async function servedBy(commit: string, scratch: string): Promise<string> {
  const tree = join(scratch, "tree");
  rmSync(tree, { recursive: true, force: true });
  mkdirSync(tree);
  execFileSync("tar", ["-x", "-C", tree], { input: execFileSync("git", ["archive", commit], { cwd: root, maxBuffer: 1 << 28 }) });
  writeFileSync(join(tree, "web", "app.js"), readFileSync(join(root, "web", "app.js")));
  const binary = join(scratch, "docket");
  execFileSync("go", ["build", "-buildvcs=false", "-o", binary, "./cmd/docket"], { cwd: tree });
  const server = await startServer([], undefined, {}, 30_000, binary);
  try {
    return await (await fetch(`${server.url}/style.css`)).text();
  } finally {
    server.stop();
  }
}

test.beforeAll(async () => {
  mkdirSync(out, { recursive: true });
  const all = join(out, "styles.json");
  // The dockets are built once for a run: the first worker builds them, and the
  // rest wait for what they serve.
  let first = true;
  try {
    mkdirSync(join(out, "styles.lock"));
  } catch {
    first = false;
  }
  if (first) {
    const scratch = mkdtempSync(join(tmpdir(), "docket-style-diff-"));
    try {
      const sides = [];
      for (const commit of [BASE, ...commits]) {
        const css = commit.endsWith(".css") ? readFileSync(commit, "utf8") : await servedBy(commit, scratch);
        expect(css.length, `the stylesheet of ${commit}`).toBeGreaterThan(10_000);
        sides.push({ commit: commit.endsWith(".css") ? basename(commit) : commit, css });
      }
      writeFileSync(`${all}.part`, JSON.stringify(sides));
      renameSync(`${all}.part`, all);
    } finally {
      rmSync(scratch, { recursive: true, force: true });
    }
  } else {
    await expect.poll(() => existsSync(all), { message: "the stylesheets", timeout: 900_000 }).toBe(true);
  }
  const [base, ...rest] = JSON.parse(readFileSync(all, "utf8"));
  before = base.css;
  after = rest;
});

// ---- the generated board and what stands around it ----

// The stand-in bd knows prefix dk, lists and shows the beads in <cwd>/.fixture.
const bd = `#!/bin/sh
if [ "$*" = "config get issue_prefix" ]; then echo dk; exit 0; fi
if [ "$*" = "list --json --limit 0" ]; then cat .fixture/list.json; exit 0; fi
if [ "$*" = "ready --json --limit 0" ]; then cat .fixture/ready.json; exit 0; fi
if [ "$1 $2 $3" = "show --json --" ] && [ -f ".fixture/$4.json" ]; then cat ".fixture/$4.json"; exit 0; fi
echo "Error: no issue found matching $4 (not found)" >&2
exit 1
`;

const markdown = [
  "# One\n\n## Two\n\n### Three\n\nText with `code`, **bold**, a [link](https://example.com), dk-1, web/src/Main.elm:2.",
  "- item\n- [ ] box\n- [x] done\n\n1. first\n\n   again\n\n2. second\n\n> quoted\n\n---",
  "| a | b | c |\n|:--|:-:|--:|\n| 1 | 2 | 3 |",
  "```go\npackage main\n\n// A comment.\nimport \"fmt\"\n\ntype T struct{ n int }\n\nfunc main() {\n\tconst x = 0x1f\n\tvar y = 1.5 + 2\n\tfmt.Println(\"a\\n\", x, y, true, nil, len(\"s\"), 'c')\n}\n```",
  "```diff\n@@ -1 +1 @@\n-old\n+new\n```",
  "```python\n#!/usr/bin/env python\n@decorator\nclass A(Exception):\n    \"\"\"Doc.\"\"\"\n    def __init__(self): raise ValueError(f\"{self!r}\" or None)\n```",
].join("\n\n");

type World = {
  server: Server;
  tmp: string;
  project: string;
  stop: () => void;
};

async function seed(request: APIRequestContext): Promise<World> {
  const tmp = mkdtempSync(join(tmpdir(), "docket-style-world-"));
  const workspace = join(tmp, "workspace");
  const project = join(workspace, "docket");
  const bin = join(tmp, "bin");
  const fixture = join(project, ".fixture");
  for (const dir of [bin, fixture, join(project, "web", "src"), join(project, "e2e"), join(tmp, "rex")]) {
    mkdirSync(dir, { recursive: true });
  }
  writeFileSync(join(bin, "bd"), bd);
  chmodSync(join(bin, "bd"), 0o755);
  symlinkSync(join(root, "internal/server/testdata/rex"), join(tmp, "rex", "rex"));
  const lines = Array.from({ length: 80 }, (_, i) => `module line ${i + 1} = "text" -- comment`).join("\n");
  writeFileSync(join(project, "web", "src", "Main.elm"), lines);
  writeFileSync(join(project, "e2e", "server.ts"), lines);
  writeFileSync(join(project, "web", "notes.txt"), lines);
  spawnSync("git", ["init", "-q"], { cwd: project });
  spawnSync("git", ["add", "web", "e2e"], { cwd: project });
  spawnSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "files"], { cwd: project });

  const bead = (id: string, more: object) => ({ id, title: `Bead ${id} with a title`, status: "open", priority: 2, issue_type: "task", labels: [], ...more });
  const beads = [
    bead("dk-1", { issue_type: "epic", priority: 0, labels: ["area:docket", "triage"] }),
    bead("dk-2", { parent: "dk-1", status: "in_progress", priority: 1, issue_type: "bug", labels: ["area:mail"] }),
    bead("dk-3", { parent: "dk-1", issue_type: "feature", title: "A very long title ".repeat(12) }),
    bead("dk-4", { issue_type: "chore", status: "blocked", priority: 3 }),
    bead("dk-5", { issue_type: "spike", priority: 4 }),
    bead("dk-6", { issue_type: "decision", status: "deferred" }),
  ];
  writeFileSync(join(fixture, "list.json"), JSON.stringify(beads));
  writeFileSync(join(fixture, "ready.json"), JSON.stringify([beads[4], beads[2]]));
  for (const id of ["dk-1", "dk-5lb"]) {
    writeFileSync(
      join(fixture, `${id}.json`),
      JSON.stringify([{ ...bead(id, { labels: ["area:docket"] }), description: markdown, design: "A design.", acceptance_criteria: "- one", notes: "A note." }]),
    );
  }

  const server = await startServer(["-rex", join(tmp, "rex", "rex"), "-workspace", workspace], join(tmp, "log.jsonl"), {
    PATH: `${bin}:${process.env.PATH}`,
  });
  const post = async (path: string, data: object, headers: Record<string, string> = {}) => {
    const reply = await request.post(`${server.url}${path}`, { headers, data });
    expect(reply.status(), `POST ${path}: ${await reply.text()}`).toBe(200);
    return reply.json().catch(() => ({}));
  };
  const setup = (change: string) => ({ "Docket-Page": "setup", "Docket-Change": `setup:${change}` });

  // A session docket started, told to land, replaced by a successor; and one
  // landed with nothing to hand over, whose tab can be closed.
  const start = async (session: string, change: string) => {
    const { token } = await post("/api/sessions/start", { project: "docket", mode: "auto", prompt: "Fix the flaky test\nand say why" }, setup(change));
    await post(`/api/sessions/${session}/started`, { tab: token });
  };
  const ask = (session: string, asks: object[], more: object = {}) =>
    post("/api/asks", {
      session,
      project,
      source: "story-1",
      kind: "story",
      briefing: "the next step, dk-1\n\n" + markdown,
      asks: asks.map((a) => ({ question: "Which port?", options: ["8080", "9090"], recommendation: "8080", why: "It is the simplest.", details: [], ...a })),
      ...more,
    });
  const handOvers = join(tmp, "handovers");
  mkdirSync(handOvers, { recursive: true });
  await start("s-replaced", "a");
  await post("/api/sessions/s-replaced/land", {});
  writeFileSync(join(handOvers, "s-replaced.md"), "Carry on.\nEND OF HANDOVER\n");
  await start("s-closable", "b");
  await post("/api/sessions/s-closable/land", {});
  writeFileSync(join(handOvers, "s-closable.md"), "NOTHING TO HAND OVER\nEND OF HANDOVER\n");
  await start("s-started", "c");

  await buildBoardF(request, server.url, project);

  // Cards of every look, in a session of their own.
  await ask(
    "x1",
    [
      {
        question: "Which of dk-1's ports, as in web/src/Main.elm:3?",
        why: markdown,
        details: [{ title: "Why 8080", body: markdown }, { title: "Why not", body: "web/notes.txt:4 says so." }],
      },
      { question: "A parked one?" },
      { question: "A typed one?" },
      { question: "A picked one?" },
      { question: "A sent one?" },
      { question: "A long option?", options: ["A very long option ".repeat(8), "No"], recommendation: "No", why: "See dk-99." },
    ],
  );
  const board = await (await request.get(`${server.url}/api/board`)).text();
  const idOf = (question: string) => {
    const found = [...board.matchAll(/"id":"(c\d+)"/g)].map((m) => m[1]);
    expect(found.length, "cards on the board").toBeGreaterThan(5);
    const at = board.indexOf(question);
    expect(at, `the card "${question}"`).toBeGreaterThan(0);
    return [...board.slice(0, at).matchAll(/"id":"(c\d+)"/g)].at(-1)![1];
  };
  const answer = (question: string, value: string) => post(`/api/cards/${idOf(question)}/answer`, { answer: value }, { "Docket-Page": "setup" });
  await post(`/api/cards/${idOf("A parked one?")}/later`, {}, { "Docket-Page": "setup" });
  await answer("A typed one?", "something else\nentirely");
  await answer("A sent one?", "8080");
  await post("/api/sessions/x1/send", {}, { "Docket-Page": "setup" });
  await answer("A picked one?", "9090");
  await ask("x1", [{ question: "And what follows it?", follows: idOf("A sent one?") }, { question: "And the typed?", follows: idOf("A typed one?"), kind: "bug" }], { kind: "bug", source: "story-2" });

  // The successor's and the started sessions' cards.
  await expect
    .poll(() => readFileSync(join(tmp, "log.jsonl"), "utf8").includes('"session.replaced"'), { message: "the session should be replaced", timeout: 15_000 })
    .toBe(true);
  const replaced = readFileSync(join(tmp, "log.jsonl"), "utf8").split("\n").filter(Boolean).map((l) => JSON.parse(l)).find((l) => l.action === "session.replaced");
  await post("/api/sessions/s-successor/started", { tab: replaced.data.tab });
  await ask("s-successor", [{ question: "Keep the flag?" }]);
  await ask("s-replaced", [{ question: "Keep it?" }]);
  await ask("s-started", [{ question: "Keep the name?" }]);

  // Running sessions: idle with its messages, waiting, busy, and units under
  // one of them.
  const running = (pid: number, sessionId: string, name: string, status: string) =>
    writeFileSync(join(server.sessions, `${pid}.json`), JSON.stringify({ pid, sessionId, name, cwd: project, status }));
  running(process.pid, "s-idle", "Fix fonts", "idle");
  running(process.ppid, "x1", "Plan the backlog, a session with a rather long name that wraps on a phone", "waiting");
  running(1, "f0", "Docket dispatch", "busy");
  const state = async (session: string, data: object) => {
    await post(`/api/sessions/${session}/claim`, { on: true }).catch(() => ({}));
    await post(`/api/sessions/${session}/state`, { project, ...data });
  };
  await state("s-idle", { status: "idle", lastPrompt: `Make the headings smaller\n\n${markdown}`, lastMessage: `Done: **20 px** now, dk-1.\n\n${markdown}` });
  await state("x1", { status: "waiting", waitingFor: "permission: Bash", lastMessage: "May I?\nIt is long." });
  await state("f0", { status: "busy" });
  await state("f1", { status: "idle", lastPrompt: "Short\nprompt", lastMessage: "Short\nreply" });
  const records = join(project, ".dispatch", "tree", "work-status");
  mkdirSync(records, { recursive: true });
  const soon = new Date(Date.now() + 3_600_000).toISOString();
  const dead = spawnSync(process.execPath, ["-e", ""]).pid;
  const record = (unit: string, lines: string[], session = "f0", pid = 1) =>
    writeFileSync(join(records, unit), ["version: 1", `project: ${project}`, `title: Unit ${unit} with a title`, ...lines, `session: ${session}`, `session pid: ${pid}`, ""].join("\n"));
  record("dk-1", ["standing: working", "step: writing the view"]);
  record("dk-2", ["standing: done", "step: reviewed", "branch: worktree-dk-2", "land: Land dk-2 on main?"]);
  record("dk-3", ["standing: blocked", "step: waiting", "waiting on: human", "why: a choice of port"]);
  record("dk-4", ["standing: blocked", "step: waiting", `waiting on: ${soon}`, "why: the window"]);
  record("dk-5", ["standing: working", "step: building"], "gone", dead);
  record("dk-6", ["standing: landed", "step: landed", "leftover: worktree-dk-6 not on main"]);

  for (const [change, title, text] of [["f1", "Landed dk-1 on main", markdown], ["f2", `Landed ${"M".repeat(80)}`, "See web/notes.txt:2."]]) {
    await post("/api/feed", { session: "x1", project, title, text }, { "Docket-Change": change });
  }
  const report = async (text: string) => {
    const reply = await request.post(`${server.url}/api/reports`, { headers: { "Docket-Page": "setup" }, multipart: { id: crypto.randomUUID(), text, project, page: `{"model":{},"scroll":{},"messages":[]}` } });
    expect(reply.status(), `POST /api/reports: ${await reply.text()}`).toBe(200);
  };
  await report("The bar is too high");
  await report("A second report, " + "long ".repeat(40));

  return {
    server,
    tmp,
    project,
    stop: () => {
      server.stop();
      rmSync(tmp, { recursive: true, force: true });
    },
  };
}

// ---- the states ----

type State = {
  // Where the state is opened; the board when unset.
  path?: string;
  // Brings the state up, after the page is loaded.
  open?: (page: Page, world: World) => Promise<void>;
  // What must be on screen at every setting for the state to count as up.
  up: string[];
};

const stackOf = (page: Page, session: string) =>
  page.locator('[data-piece="stack"]').filter({ has: page.locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }) });
const workLine = (page: Page, name: RegExp) =>
  page.locator('[data-piece="work-session"]').filter({ has: page.locator('[data-part="label"]', { hasText: name }) });
const cardOf = (page: Page, question: string) => page.locator('[data-piece="card"]').filter({ hasText: question });

// Every fold of the page's opened.
const unfold = (page: Page) =>
  page.evaluate(() => {
    for (const d of document.querySelectorAll("details:not([open]) > summary")) (d as HTMLElement).click();
  });

const states: Record<string, State> = {
  guide: { path: "/_internal/style-guide/", up: ['.guide [data-piece="stack"]', ".reload-bar", ".lost-thread"] },
  cards: {
    up: ['[data-piece="card"]', '[data-part="follows"]', '[data-part="session-mark"]', '[data-part="started"]', '[data-part="waiting"]'],
    open: async (page) => {
      await unfold(page);
      for (const quote of await page.locator("button.follows-press").all()) await quote.click();
      for (const toggle of await page.locator('[data-piece="card"] [data-part="details-toggle"]').all()) await toggle.click();
    },
  },
  typing: {
    up: ['[data-piece="card"][data-place="typing"]'],
    open: async (page) => {
      await cardOf(page, "A long option?").locator("textarea").fill("some typed words");
      await cardOf(page, "A long option?").locator("textarea").focus();
    },
  },
  focused: {
    up: ['[data-piece="card"][data-place="focused"]'],
    open: async (page) => {
      await cardOf(page, "A parked one?").locator('[data-part="question"]').click();
    },
  },
  sending: {
    up: [".spinner"],
    open: async (page) => {
      await page.context().route("**/api/sessions/x1/send", () => {});
      await stackOf(page, "Plan the backlog.*").count();
      await page.locator('[data-piece="stack"]').filter({ hasText: "A picked one?" }).locator('[data-piece="send"] button').click();
    },
  },
  unsent: {
    up: ['[data-piece="card"] .unsent', ".sync-line"],
    open: async (page) => {
      await page.context().route("**/api/cards/*/answer", (route) => route.abort());
      await page.context().route("**/api/board*", (route) => route.abort());
      await cardOf(page, "A long option?").getByRole("button", { name: /^No/ }).click();
    },
  },
  refused: {
    up: ['[data-piece="card"] .refused'],
    open: async (page) => {
      await page.context().route("**/api/cards/*/answer", (route) => route.fulfill({ status: 409, json: { error: "the card is gone " + "x".repeat(120) } }));
      await cardOf(page, "A long option?").getByRole("button", { name: /^No/ }).click();
    },
  },
  newer: {
    up: [".reload-bar"],
    open: async (page) => {
      await page.context().route("**/api/board*", async (route) => {
        const reply = await route.fetch({ headers: { ...route.request().headers(), "if-none-match": "" } });
        await route.fulfill({ response: reply, headers: { ...reply.headers(), "docket-page-build": "newer" } });
      });
      await expect(page.locator(".reload-bar")).toBeVisible({ timeout: 30_000 });
    },
  },
  work: {
    path: "/work",
    up: ['[data-piece="unit"]', '[data-part="last-prompt"]', '[data-piece="work-session"] [data-part="about"] > [data-part="remove"]'],
    open: async (page) => {
      await unfold(page);
      for (const line of await page.locator('[data-piece="unit"] [data-part="line"]').all()) await line.click();
    },
  },
  backlog: {
    path: "/backlog",
    up: ['[data-piece="backlog-project"] [data-part="bead"]', ".scheduler", "#selection-bar"],
    open: async (page) => {
      await page.locator('[data-piece="backlog-project"] [data-part="bead"] input[type="checkbox"]').first().check();
    },
  },
  "backlog focus and find": {
    path: "/backlog",
    up: ['[data-part="find"]', '[data-place="focused"]'],
    open: async (page) => {
      await page.locator('input[data-part="find"]').fill("area");
      await page.locator('input[data-part="find"]').blur();
      await page.locator('[data-piece="backlog-project"] [data-part="bead"] [data-part="title"]').first().click();
      await page.keyboard.press("j");
    },
  },
  feed: { path: "/feed", up: ['[data-piece="feed-entry"]'] },
  "report box": {
    up: ["#report-box"],
    open: async (page) => {
      await page.locator("#report-button").click();
      await page.locator('#report-box textarea[data-part="text"]').fill("words");
    },
  },
  "report waiting": {
    up: [".unsent-reports"],
    open: async (page) => {
      await page.context().route("**/api/reports", (route) => route.fulfill({ status: 400, json: { error: "too long " + "y".repeat(100) } }));
      await page.locator("#report-button").click();
      await page.locator('#report-box textarea[data-part="text"]').fill("words");
      await page.locator('#report-box [data-part="file"]').click();
      await expect(page.locator(".unsent-reports")).toBeVisible();
    },
  },
  "reports list": {
    up: ['[data-piece="reports-list"] [data-part="report"]'],
    open: async (page) => {
      await page.locator('[data-piece="reports-button"]').click();
    },
  },
  "start form": {
    up: [".start-box"],
    open: async (page) => {
      await page.locator("#start-button").click();
    },
  },
  "start refused": {
    up: [".start-box .refused"],
    open: async (page, world) => {
      writeFileSync(join(world.tmp, "rex", "fail-window"), "Error: no server is running\n");
      await page.locator("#start-button").click();
      await page.getByRole("radio", { name: "docket", exact: true }).check();
      await page.getByRole("radio", { name: "auto", exact: true }).check();
      await page.getByRole("textbox", { name: "First prompt" }).fill("do it");
      await page.locator('.start-box [data-part="submit"]').click();
    },
  },
  "start waiting": {
    up: ['.start-box [data-part="unsent"]'],
    open: async (page) => {
      await page.context().route("**/api/sessions/start", (route) => route.abort());
      await page.locator("#start-button").click();
      await page.getByRole("radio", { name: "docket", exact: true }).check();
      await page.getByRole("radio", { name: "auto", exact: true }).check();
      await page.getByRole("textbox", { name: "First prompt" }).fill("do it");
      await page.locator('.start-box [data-part="submit"]').click();
    },
  },
  "key list": {
    up: ['[data-piece="key-list"]'],
    open: async (page) => {
      await page.keyboard.press("?");
    },
  },
  "lost thread": {
    up: [".lost-thread"],
    open: async (page, world) => {
      const card = cardOf(page, "A long option?");
      await card.locator("textarea").click();
      await page.keyboard.type("typed words ".repeat(20));
      const id = (await card.getAttribute("id"))!.replace("card-", "");
      const reply = await page.request.post(`${world.server.url}/api/sessions/x1/withdraw`, { data: { cards: [id] } });
      expect(reply.status(), "withdraw").toBe(200);
    },
  },
  "bead title": {
    up: ['[data-piece="bead-title"][data-state="title"]'],
    open: async (page) => {
      await page.locator('[data-part="bead-link"]', { hasText: /^dk-1$/ }).first().hover();
    },
  },
  "bead title error": {
    up: ['[data-piece="bead-title"][data-state="error"]'],
    open: async (page) => {
      await page.locator('[data-part="bead-link"]', { hasText: /^dk-99$/ }).first().hover();
    },
  },
  "rename on a stack": {
    up: ['[data-piece="stack"] [data-part="rename-box"]'],
    open: async (page) => {
      await page.locator('[data-piece="stack"] [data-part="rename-button"]').first().click();
      await page.locator('[data-part="rename-box"] input').fill("n".repeat(200));
    },
  },
  "rename waiting": {
    up: ['[data-piece="stack"] .shead-name [data-part="unsent"]'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/name", (route) => route.abort());
      await page.locator('[data-piece="stack"] [data-part="rename-button"]').first().click();
      await page.locator('[data-part="rename-box"] input').fill("A new name");
      await page.keyboard.press("Enter");
    },
  },
  "rename refused": {
    path: "/work",
    up: ['.session-line [data-part="rename-refused"]'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/name", (route) => route.fulfill({ status: 409, json: { error: "no such session" } }));
      await page.locator('.session-line [data-part="rename-button"]').first().click();
      await page.locator('[data-part="rename-box"] input').fill("A new name");
      await page.keyboard.press("Enter");
    },
  },
  "rename on a Work line": {
    path: "/work",
    up: ['.session-line [data-part="rename-box"]'],
    open: async (page) => {
      await page.locator('.session-line [data-part="rename-button"]').first().click();
    },
  },
  "remove question on a stack": {
    up: ['[data-piece="stack"] > [data-part="remove-question"]'],
    open: async (page) => {
      await page.locator('[data-piece="stack"] > [data-part="remove"]').first().click();
    },
  },
  "removed stack": {
    up: ['[data-part="removed"] > .unsent'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/remove", (route) => route.abort());
      await page.locator('[data-piece="stack"] > [data-part="remove"]').first().click();
      await page.locator('[data-piece="stack"] > [data-part="remove-question"]').getByRole("button", { name: "Yes" }).click();
    },
  },
  "remove refused": {
    up: ['[data-piece="stack"] .refused, [data-part="removed"] > .refused'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/remove", (route) => route.fulfill({ status: 409, json: { error: "it moved on" } }));
      await page.locator('[data-piece="stack"] > [data-part="remove"]').first().click();
      await page.locator('[data-piece="stack"] > [data-part="remove-question"]').getByRole("button", { name: "Yes" }).click();
    },
  },
  "remove question on a Work line": {
    path: "/work",
    up: ['[data-piece="work-session"] [data-part="remove-question"]', '[data-piece="work-session"] [data-part="close"]'],
    open: async (page) => {
      await page.locator('[data-piece="work-session"] [data-part="about"] > [data-part="remove"]').first().click();
    },
  },
  "removed Work line": {
    path: "/work",
    up: ['[data-piece="work-session"] [data-part="removed"]'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/remove", (route) => route.abort());
      await page.locator('[data-piece="work-session"] [data-part="about"] > [data-part="remove"]').first().click();
      await page.locator('[data-piece="work-session"] [data-part="remove-question"]').getByRole("button", { name: "Yes" }).click();
    },
  },
  "remove refused on a Work line": {
    path: "/work",
    up: ['[data-piece="work-session"] .refused'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/remove", (route) => route.fulfill({ status: 409, json: { error: "it moved on" } }));
      await page.locator('[data-piece="work-session"] [data-part="about"] > [data-part="remove"]').first().click();
      await page.locator('[data-piece="work-session"] [data-part="remove-question"]').getByRole("button", { name: "Yes" }).click();
    },
  },
  "message box": {
    path: "/work",
    up: ['[data-part="message-box"] textarea'],
    open: async (page) => {
      await unfold(page);
      await workLine(page, /^Fix fonts$/).locator('[data-part="message-button"]').click();
    },
  },
  "message waiting": {
    path: "/work",
    up: ['[data-part="message"] [data-part="message-text"]', '[data-part="message"] [data-part="unsent"]'],
    open: async (page) => {
      await page.context().route("**/api/sessions/*/message", (route) => route.abort());
      await workLine(page, /^Fix fonts$/).locator('[data-part="message-button"]').click();
      await page.locator('[data-part="message-box"] textarea').fill("A message\nof two lines");
      await page.locator('[data-part="message-box"] button').first().click();
    },
  },
  "bead panel": {
    up: ['[data-piece="bead-panel"] .bead-title'],
    open: async (page) => {
      await page.locator('[data-part="bead-link"]', { hasText: /^dk-1$/ }).first().click();
    },
  },
  "file panel": {
    up: ['[data-piece="file-panel"] .file-text'],
    open: async (page) => {
      await page.locator('[data-part="file-link"]', { hasText: "web/src/Main.elm:3" }).first().click();
    },
  },
  "file panel plain": {
    up: ['[data-piece="file-panel"] .file-text'],
    open: async (page) => {
      await page.locator('[data-piece="card"] summary', { hasText: "Why not" }).click();
      await page.locator('[data-part="file-link"]', { hasText: "web/notes.txt:4" }).first().click();
    },
  },
};

// ---- the comparison ----

// What is pictured: what the window shows, with what the state brought up in
// it; the whole page, for the guide and the pages of their own; or the whole
// length of the board.
type Taken = "window" | "whole page";

const take = (page: Page, fullPage = false) => page.screenshot({ fullPage, caret: "hide", timeout: 0 });

// A window just scrolled to is now and then caught half drawn, so it is taken
// until two pictures in a row are the same.
async function drawn(page: Page): Promise<Buffer> {
  let last = await take(page);
  for (let tries = 0; tries < 5; tries++) {
    const next = await take(page);
    if (next.equals(last)) return next;
    last = next;
  }
  return last;
}

// The browser can take a minute to draw the board's whole length in one, so a
// long page is pictured in tall windows, which change no media query.
const tall = 4_000;

async function pictures(page: Page, taken: Taken, width: number): Promise<Buffer[]> {
  if (taken === "window") return [await take(page)];
  const { height, at } = await page.evaluate(() => ({ height: document.documentElement.scrollHeight, at: scrollY }));
  if (height <= 12_000) return [await take(page, true)];
  await page.setViewportSize({ width, height: tall });
  const shots: Buffer[] = [];
  for (let y = 0; y < height; y += tall) {
    await page.evaluate((y) => scrollTo(0, y), y);
    shots.push(await drawn(page));
  }
  await page.setViewportSize({ width, height: 720 });
  await page.evaluate((y) => scrollTo(0, y), at);
  return shots;
}

const same = (a: Buffer[], b: Buffer[]) => a.length === b.length && a.every((shot, i) => shot.equals(b[i]));

// Puts css in place of the page's stylesheet and holds what moves.
const wear = (page: Page, css: string) =>
  page.evaluate((css) => {
    let own = document.querySelector("style[data-diff]");
    if (!own) {
      const link = document.querySelector('link[href="/style.css"]');
      if (!link) throw new Error("the page has no link to /style.css");
      own = document.createElement("style");
      own.setAttribute("data-diff", "");
      link.replaceWith(own);
    }
    // Emptied first, so that every side is styled from the start: a forced state
    // is otherwise drawn late on a disabled box.
    own.textContent = "";
    void getComputedStyle(document.body).color;
    own.textContent = css;
    if (!document.styleSheets.length || !document.styleSheets[0].cssRules.length) throw new Error("the stylesheet has no rules");
    for (const a of document.getAnimations()) {
      a.pause();
      a.currentTime = 0;
    }
  }, css);

const markup = (page: Page) => page.evaluate(() => document.body.outerHTML);

// Every element's computed styles: the browser's own snapshot gives those with
// a box, pseudo-elements among them, with where each box is, and
// getComputedStyle those without one, and the custom properties.
const styled = async (page: Page, cdp: CDPSession) => {
  const names = await page.evaluate(() => Array.from(getComputedStyle(document.body)).filter((n) => !n.startsWith("--")));
  const snapshot = await cdp.send("DOMSnapshot.captureSnapshot", { computedStyles: names });
  const rest = await page.evaluate(() => {
    const all = [...document.querySelectorAll("*")].filter((el) => !el.closest("head"));
    const found: string[] = [];
    all.forEach((el, i) => {
      const own = el === document.documentElement || el === document.body || el.matches('[data-piece="lanes"]');
      const boxless = el.getClientRects().length === 0;
      if (!boxless && !own) return;
      const style = getComputedStyle(el);
      let text = `element ${i} ${el.tagName} ${el.getAttribute("class") ?? ""}\n`;
      for (let k = 0; k < style.length; k++) if (boxless || style[k].startsWith("--")) text += `${style[k]}:${style.getPropertyValue(style[k])}\n`;
      found.push(text);
    });
    return { elements: all.length, found };
  });
  const { nodes, layout } = snapshot.documents[0];
  return { names, strings: snapshot.strings, nodes, layout, elements: rest.elements, rest: rest.found };
};

// How two sides' styles differ.
const differences = (was: Awaited<ReturnType<typeof styled>>, now: Awaited<ReturnType<typeof styled>>) => {
  if (was.layout.nodeIndex.length !== now.layout.nodeIndex.length) return [`${now.layout.nodeIndex.length} boxes, not ${was.layout.nodeIndex.length}`];
  if (was.rest.length !== now.rest.length) return [`${now.rest.length} elements without a box, not ${was.rest.length}`];
  const found: string[] = [];
  let count = 0;
  const report = (line: string) => {
    count++;
    if (found.length < 20) found.push(line);
  };
  now.layout.nodeIndex.forEach((node, i) => {
    const changed: string[] = [];
    if (node !== was.layout.nodeIndex[i]) changed.push("another node");
    const box = now.layout.bounds[i].join(",");
    if (box !== was.layout.bounds[i].join(",")) changed.push(`box ${box}, not ${was.layout.bounds[i].join(",")}`);
    const styles = now.layout.styles[i];
    for (let j = 0; j < Math.max(styles.length, was.layout.styles[i].length); j++) {
      const value = now.strings[styles[j]];
      const before = was.strings[was.layout.styles[i][j]];
      if (value !== before) changed.push(`${now.names[j]}: ${value}, not ${before}`);
    }
    if (changed.length) report(`${now.strings[now.nodes.nodeName![node]]} ${(now.nodes.attributes![node] ?? []).map((a) => now.strings[a]).join(" ")}: ${changed.slice(0, 4).join("; ")}`);
  });
  now.rest.forEach((styles, i) => {
    if (styles === was.rest[i]) return;
    const before = new Set(was.rest[i].split("\n"));
    report(`${styles.split("\n")[0]}: ${styles.split("\n").filter((line) => !before.has(line)).slice(0, 4).join("; ")}`);
  });
  return count ? [`${count} differ`, ...found] : [];
};

// The selectors of the stylesheet that some element of the page matches.
const matched = (page: Page) =>
  page.evaluate(() => {
    const found: string[] = [];
    const seen: string[] = [];
    const walk = (rules: CSSRuleList) => {
      for (const rule of rules) {
        if (rule instanceof CSSStyleRule) {
          let depth = 0;
          let from = 0;
          const text = rule.selectorText + ",";
          for (let i = 0; i < text.length; i++) {
            if (text[i] === "(") depth++;
            if (text[i] === ")") depth--;
            if (text[i] !== "," || depth) continue;
            const selector = text.slice(from, i).trim();
            from = i + 1;
            seen.push(selector);
            const loose = selector.replace(/:focus-visible|:focus-within/g, "").replace(/(^| )$/g, "$1*");
            if (document.querySelector(loose)) found.push(selector);
          }
        } else if ("cssRules" in rule) walk((rule as CSSGroupingRule).cssRules);
      }
    };
    walk(document.styleSheets[0].cssRules);
    return { found, seen };
  });

async function force(cdp: CDPSession, classes: string[]) {
  const { root: doc } = await cdp.send("DOM.getDocument", { depth: -1 });
  const { nodeIds } = await cdp.send("DOM.querySelectorAll", { nodeId: doc.nodeId, selector: "button, input, textarea, summary, label, [data-piece=tabs] a" });
  expect(nodeIds.length, "controls to force").toBeGreaterThan(0);
  for (const nodeId of nodeIds) await cdp.send("CSS.forcePseudoState", { nodeId, forcedPseudoClasses: classes });
  return nodeIds.length;
}

const settle = (page: Page) => page.waitForTimeout(80);

const inputs = {
  mouse: {},
  touch: { hasTouch: true, isMobile: true },
};

// The states whose whole page is pictured; "cards" pictures board F's length.
const wholePages = ["guide", "work", "backlog", "feed", "cards"];

const disable = (page: Page) =>
  page.evaluate(() => {
    for (const el of document.querySelectorAll("button, input, textarea")) {
      if (el.hasAttribute("disabled")) continue;
      el.setAttribute("disabled", "");
      el.setAttribute("data-diff-disabled", "");
    }
  });
const enable = (page: Page) =>
  page.evaluate(() => {
    for (const el of document.querySelectorAll("[data-diff-disabled]")) {
      el.removeAttribute("disabled");
      el.removeAttribute("data-diff-disabled");
    }
  });

for (const [input, options] of Object.entries(inputs)) {
  for (const [name, state] of Object.entries(states)) {
    test(`${name}, ${input}`, async ({ browser, request }) => {
      const world = await seed(request);
      let context: BrowserContext | undefined;
      try {
        context = await browser.newContext({ viewport: { width: 1280, height: 720 }, serviceWorkers: "block", reducedMotion: "no-preference", ...options });
        context.setDefaultTimeout(120_000);
        const page = await context.newPage();
        await page.clock.install();
        await page.goto(`${world.server.url}${state.path ?? "/"}`);
        expect(await page.evaluate(() => matchMedia("(hover: hover) and (pointer: fine)").matches), "the input device").toBe(input === "mouse");
        await page.waitForLoadState("networkidle").catch(() => {});
        await state.open?.(page, world);
        for (const selector of state.up) await expect(page.locator(selector).first(), `${name}: ${selector} should come up`).toBeVisible({ timeout: 20_000 });
        await page.waitForTimeout(700);
        // No more polls, and the page's clock stands still, so that nothing
        // redraws the page under the check.
        await page.context().route("**/api/**", () => {});
        await page.clock.pauseAt((await page.evaluate(() => Date.now())) + 500);
        await page.waitForTimeout(300);
        const cdp = await context.newCDPSession(page);
        await cdp.send("DOM.enable");
        await cdp.send("CSS.enable");
        await cdp.send("DOMSnapshot.enable");

        const sides = after.map((side) => ({ commit: side.commit, css: side.css, comparisons: 0, pictures: 0, failures: [] as string[] }));
        const count = { state: name, input, elements: 0, settings: 0, forced: 0, matched: new Set<string>(), seen: new Set<string>() };

        const began = Date.now();
        const compare = async (setting: string, taken: Taken, width: number) => {
          for (let tries = 1; ; tries++) {
            await wear(page, before);
            await settle(page);
            const was = await markup(page);
            const reference = await styled(page, cdp);
            const wanted = await pictures(page, taken, width);
            const results: { side: (typeof sides)[number]; failure: string; pictures: number }[] = [];
            // A side that has failed three settings is not taken further.
            for (const side of sides.filter((s) => s.failures.length < 3)) {
              await wear(page, side.css);
              await settle(page);
              const found = differences(reference, await styled(page, cdp));
              let got = await pictures(page, taken, width);
              let differ = !same(wanted, got);
              if (differ) {
                // Taken again on both sides: a difference between the stylesheets is still there.
                await page.waitForTimeout(500);
                await wear(page, before);
                await settle(page);
                const first = await pictures(page, taken, width);
                await wear(page, side.css);
                await settle(page);
                got = await pictures(page, taken, width);
                differ = !same(first, got);
                if (differ) {
                  const file = `${name}-${input}-${side.commit}-${setting}`.replace(/[^\w-]+/g, "_");
                  const off = Math.max(0, first.findIndex((shot, i) => !got[i]?.equals(shot)));
                  writeFileSync(join(out, `${file}-before.png`), first[off]);
                  writeFileSync(join(out, `${file}-after.png`), got[off] ?? got[0]);
                }
              }
              const failure = found.length || differ ? `${setting}: ${differ ? "pictures differ; " : ""}${found.join("\n  ")}` : "";
              results.push({ side, failure, pictures: got.length });
            }
            if ((await markup(page)) !== was) {
              expect(tries, `${name} at ${setting}: the page keeps changing under the check`).toBeLessThan(3);
              await page.waitForTimeout(500);
              continue;
            }
            console.log(`${name}, ${input}: ${setting}, at ${Math.round((Date.now() - began) / 1000)} s`);
            count.elements += reference.elements;
            for (const { side, failure, pictures } of results) {
              side.comparisons += 1;
              side.pictures += pictures;
              if (failure) side.failures.push(failure);
            }
            return;
          }
        };

        for (const [width, scheme] of widths.flatMap((w) => schemes.map((s) => [w, s] as const))) {
          // Nothing is left to compare once every side has failed three settings.
          if (sides.every((side) => side.failures.length >= 3)) break;
          await page.emulateMedia({ colorScheme: scheme });
          await page.setViewportSize({ width, height: 720 });
          await settle(page);
          for (const selector of state.up) await expect(page.locator(selector).first(), `${name} at ${width}: ${selector} should still be up`).toBeVisible();
          if (!wholePages.includes(name)) await page.locator(state.up[0]).first().evaluate((el) => (el as any).scrollIntoViewIfNeeded());
          for (const variant of variants) {
            if (variant !== "plain" && pressedWidths.length && !pressedWidths.includes(width)) continue;
            if (variant === "forced") count.forced = await force(cdp, ["focus", "focus-visible", "focus-within", "hover"]);
            if (variant === "disabled") await disable(page);
            // The board's whole length is taken once for each width and scheme.
            const taken = wholePages.includes(name) && (name !== "cards" || variant === "plain") ? "whole page" : "window";
            await compare(`${width} ${scheme} ${variant}`, taken, width);
            if (variant === "plain") {
              const { found, seen } = await matched(page);
              found.forEach((s) => count.matched.add(s));
              seen.forEach((s) => count.seen.add(s));
            }
            if (variant === "forced") await force(cdp, []);
            if (variant === "disabled") await enable(page);
            count.settings += 1;
          }
        }
        writeFileSync(
          join(out, `${name}-${input}.json`.replace(/ /g, "_")),
          JSON.stringify({
            ...count,
            matched: [...count.matched],
            seen: [...count.seen],
            sides: sides.map(({ css, ...side }) => side),
          }),
        );
        const failed = sides.filter((side) => side.failures.length).map((side) => `${side.commit}:\n  ${side.failures.join("\n  ")}`);
        expect(failed, "the commits whose stylesheet differs from the base's").toEqual([]);
      } finally {
        await context?.close();
        world.stop();
      }
    });
  }
}
