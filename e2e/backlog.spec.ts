// Browser test of the backlog page through a real page, server and a stand-in
// bd on PATH. It alone proves the wiring from what bd lists in a known project,
// through GET /api/backlog, to the rows of GET /backlog.
// Which beads and projects are listed, their order, shape and failures are go
// test (internal/server). A project with no beads, reading the backlog again and
// opening a row's bead are elm-test (web/tests). The bead panel's own cases are
// tested as e2e/bead-links.spec.ts says.

import { test, expect } from "@playwright/test";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "./server";

// The stand-in answers `bd config get issue_prefix` and
// `bd list --json --limit 0` from the files in <cwd>/.fixture, and
// `bd ready --json --limit 0` with no beads.
const standIn = `#!/bin/sh
if [ "$*" = "config get issue_prefix" ]; then
  cat .fixture/prefix
  exit 0
fi
if [ "$*" = "list --json --limit 0" ]; then
  cat .fixture/list.json
  exit 0
fi
if [ "$*" = "ready --json --limit 0" ]; then
  echo '[]'
  exit 0
fi
echo "unexpected bd call: $*" >&2
exit 2
`;

const login = {
  id: "al-1",
  title: "Fix the login",
  status: "open",
  priority: 1,
  issue_type: "task",
};
const font = {
  id: "al-2",
  title: "Pick a font",
  status: "in_progress",
  priority: 2,
  issue_type: "task",
};

test.describe("backlog", () => {
  let server: Server;
  let tmp: string;
  let base: string;

  test.beforeAll(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
    const bin = join(tmp, "bin");
    mkdirSync(bin);
    writeFileSync(join(bin, "bd"), standIn);
    chmodSync(join(bin, "bd"), 0o755);

    const alpha = join(tmp, "alpha");
    const fixture = join(alpha, ".fixture");
    mkdirSync(fixture, { recursive: true });
    writeFileSync(join(fixture, "prefix"), "al\n");
    // Listed against priority order, so the page's order is not bd's.
    writeFileSync(join(fixture, "list.json"), JSON.stringify([font, login]));

    server = await startServer([], undefined, {
      PATH: `${bin}:${process.env.PATH}`,
    });
    base = server.url;

    const posted = await fetch(`${base}/api/asks`, {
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

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  test("an unclosed bead is listed with its status and priority", async ({
    page,
    request,
  }) => {
    // The prefix lookup runs in the background and the page reads only every
    // 15 s, so the project is waited for before the page opens.
    await expect
      .poll(
        async () => {
          const reply = await request.get(`${base}/api/backlog`);
          if (!reply.ok()) return `status ${reply.status()}`;
          const body: { projects: { name: string }[] } = await reply.json();
          return body.projects.map((project) => project.name);
        },
        { message: "GET /api/backlog should list alpha" },
      )
      .toEqual(["alpha"]);

    await page.goto(`${base}/backlog`);
    const section = page.locator('section[data-piece="backlog-project"]');
    await expect(section.locator('[data-part="name"]')).toHaveText(["alpha"]);
    await expect
      .poll(() =>
        section.locator('[data-part="bead"]').evaluateAll((rows) =>
          rows.map((row) => {
            const text = (part: string) =>
              row.querySelector(`[data-part="${part}"]`)?.textContent;
            return {
              id: text("id"),
              title: text("title"),
              status: text("status"),
              priority: text("priority"),
            };
          }),
        ),
      )
      .toEqual([
        { id: "al-1", title: "Fix the login", status: "open", priority: "P1" },
        {
          id: "al-2",
          title: "Pick a font",
          status: "in_progress",
          priority: "P2",
        },
      ]);
  });
});
