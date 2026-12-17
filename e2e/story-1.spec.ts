// The one browser test of story 1: an ask from a session reaches the page,
// the owner answers and sends it, and the session claims its answers as text.
// Edge cases live in the Go and Elm unit tests, so this stays one path.

import { test, expect } from "@playwright/test";
import { ChildProcess, execFileSync, spawn } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const root = resolve(__dirname, "..");

function freePort(): Promise<number> {
  return new Promise((done, fail) => {
    const probe = createServer();
    probe.once("error", fail);
    probe.listen(0, "127.0.0.1", () => {
      const { port } = probe.address() as { port: number };
      probe.close(() => done(port));
    });
  });
}

let dir: string;
let server: ChildProcess;
let base: string;

test.beforeAll(async () => {
  expect(
    existsSync(join(root, "web", "app.js")),
    "web/app.js is missing: build the page first (script/test does)",
  ).toBe(true);

  dir = mkdtempSync(join(tmpdir(), "docket-e2e-"));
  execFileSync("go", ["build", "-o", join(dir, "docket"), "./cmd/docket"], {
    cwd: root,
  });

  const port = await freePort();
  base = `http://127.0.0.1:${port}`;
  server = spawn(
    join(dir, "docket"),
    ["-port", String(port), "-log", join(dir, "log.jsonl")],
    { stdio: "inherit" },
  );

  await expect
    .poll(
      async () => {
        try {
          return (await fetch(`${base}/api/board`)).status;
        } catch {
          return 0;
        }
      },
      { message: "the docket server should answer on its port" },
    )
    .toBe(200);
});

test.afterAll(() => {
  server?.kill();
  if (dir) rmSync(dir, { recursive: true, force: true });
});

test("an ask is answered on the page, sent, and claimed by its session", async ({
  page,
  request,
}) => {
  const posted = await request.post(`${base}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      asks: [{ question: "Which port?", options: ["8080", "9090"] }],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);

  await page.goto(`${base}/`);
  await expect(page.getByText("Which port?")).toBeVisible();
  await expect(page.getByRole("button", { name: "8080" })).toBeVisible();
  await expect(page.getByRole("button", { name: "9090" })).toBeVisible();

  await page.getByRole("button", { name: "8080" }).click();
  await expect(page.getByText("answered: 8080")).toBeVisible();

  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByText("sent: 8080")).toBeVisible();

  const claimed = await request.post(`${base}/api/sessions/s1/claim`);
  expect(claimed.status(), "first claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe(
    "My answers to your asks, by card id:\n\nFrom story-1:\n- c1 (Which port?): 8080\n",
  );

  const again = await request.post(`${base}/api/sessions/s1/claim`);
  expect(again.status(), "second claim should find nothing").toBe(204);
});
